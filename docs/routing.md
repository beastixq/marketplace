# Маршрутизация

Согласованная схема стенда. Основание — [задание, стр. 9–10](../WEB_labs/WebLabs_2026_AI_transformation.docx.pdf#page=9), [OpenAPI v2](../api/openapi.yaml), [точка входа приложения](../cmd/api/main.go) и [текущий Compose](../docker-compose.yml).

Стенд запускается с отдельным Compose-файлом дополнений. NGINX по умолчанию опубликован на `127.0.0.1` хоста, порт pgAdmin доступен внутри сети Compose. «Без входа» означает, что маршрут не требует учётной записи на локальном стенде.

| Внешний путь | Целевой компонент | Префикс | Ограничения доступа |
| --- | --- | --- | --- |
| `/api/v2`, `/api/v2/`, `/api/v2/*` | Go REST API v2, для двух точных путей NGINX возвращает 404 на GET | Запросы к операциям проходят с сохранением `/api/v2` | По OpenAPI для каждой операции. Защищённые операции требуют Bearer JWT, приложение проверяет роль и владение ресурсом |
| `/api/v2/docs`, `/api/v2/docs/`, `/api/v2/docs/*` | Существующий Swagger UI в Go, его CSS, JS и канонический `api/openapi.yaml` | Основной адрес `/api/v2/docs/`. Вариант без слеша перенаправляется на него. Внутренний путь `/swagger/` | UI и YAML без входа. Try it out подчиняется правилам API |
| `/legacy`, `/legacy/`, `/legacy/*` | Go MPA, включая страницу оплаты и статику MPA | Основной адрес `/legacy/`. Вариант без слеша перенаправляется на него. NGINX снимает `/legacy` при передаче запроса в Go. MPA формирует ссылки, формы и редиректы с внешним префиксом из `WEB_BASE_PATH` | Каталог и формы входа доступны гостю. Закрытые страницы проверяют сессию и роль. Cookie сессии ограничена путём `/legacy/` |
| `/documentation` | NGINX, корневой `README.md` с материалами ЛР № 1 | Точный путь к одному файлу. Ответ `text/plain; charset=utf-8` содержит исходный Markdown | Без входа |
| `/` | NGINX, `static/index.html` | Точный путь к приветственной странице | Без входа |
| `/static/img/*` | NGINX, PNG с эскизами ЛР № 1 | Внешний `/static/img/` соответствует каталогу `static/img/` | Без входа, только файлы приветственной страницы |
| `/reserved`, `/reserved/` | NGINX, тот же `static/index.html` | Основной адрес `/reserved/`. Вариант без слеша перенаправляется на него. Изображения для обеих страниц загружаются из `/static/img/` | Без входа |
| `/admin`, `/admin/`, `/admin/*` | pgAdmin | `/admin` перенаправляет на `/admin/`. Внутри Compose NGINX снимает префикс и передаёт pgAdmin внешний путь в `X-Script-Name` | Через локальный адрес NGINX. Вход в pgAdmin обязателен. Прямой порт pgAdmin не публикуется |
| `/status` | NGINX `stub_status`, счётчики соединений и запросов | Точный путь, `200` при работающем NGINX | Без входа |
| `/health` | Go, проверка работоспособности HTTP-процесса приложения | Точный путь, `200` с `ok` при работающем Go | Без входа |
| `/ready` | Go, проверка подключения к PostgreSQL и Redis | Точный путь, `200` с `ready` или `503` с `not ready`, если Go отвечает, но проверка зависимости не прошла | Без входа |
| `/management` | NGINX, HTML со ссылками на API, Swagger UI, `/legacy/`, `/documentation`, `/`, `/reserved/`, `/admin/`, `/status` | Точный путь. Ссылка на API ведёт на GET `/api/v2/products` | Без входа. Каждая ссылка подчиняется ограничениям целевого маршрута |

Прежние внешние пути, включая `/swagger/`, не публикуются.

## Эскизы приветственной страницы

Четыре эскиза показываются по порядку действий покупателя. На широком экране
используется сетка 2 × 2, на узком — один столбец. Содержимое и подписи
берутся из [исходных эскизов ЛР № 1](../diagrams/src/screen-sketches.md).

1. [Каталог](../static/img/catalog.png)
2. [Карточка товара и отзыв](../static/img/product.png)
3. [Корзина и оформление](../static/img/cart-checkout.png)
4. [Заказы и оплата](../static/img/orders-payment.png)

## Пересечения для самостоятельной проверки

| Пути | Что сверить |
| --- | --- |
| `/api/v2/docs` и `/api/v2/*` | Правило Swagger обслуживает точный путь и потомков через `/`. `/api/v2/products` и `/api/v2/docs-extra` остаются в API. В текущем OpenAPI операций под `/api/v2/docs` нет. [OpenAPI](../api/openapi.yaml) |
| Swagger UI и его файлы | HTML и JS используют относительные ссылки. Через NGINX ресурсы загружаются под `/api/v2/docs/`, а при прямом запуске Go — под `/swagger/`. Try it out должен идти в `/api/v2/...` на адресе стенда. [HTML](../internal/handler/v2/swagger/index.html), [инициализация](../internal/handler/v2/swagger/init.js), [servers](../api/openapi.yaml#L13) |
| `/`, `/reserved/`, `/static/img/*` и служебные страницы | Обе приветственные страницы используют один файл и одни URL картинок. Неизвестный URL должен вернуть 404. Запросы к `/status`, `/health`, `/ready` и `/management` должны попасть к своим обработчикам. |
| `/legacy/*`, `/static/*` и `/admin/*` | Переходы, формы и редиректы MPA остаются под `/legacy`, CSS загружается с `/legacy/static/css/style.css`. `/legacy/admin/users` открывает раздел маркетплейса с ролью `admin`. Пути `/legacy/api/...` и `/legacy/swagger/...` возвращают 404. [Шаблон MPA](../internal/web/templates/layout.html), [NGINX](../config/nginx/marketplace.conf) |
| Оплата из `/legacy` и REST API | MPA перенаправляет браузер на URL из API. При запуске с NGINX параметр `PAYMENT_GATEWAY_URL` задаёт внешний базовый адрес. Ссылка ведёт на `/legacy/mock_bank/payment`. Платёжное уведомление остаётся операцией `POST /api/v2/payment-callbacks/mock-bank`. [Compose](../docker-compose.proxy.yml), [редирект MPA](../internal/web/orders.go#L55), [сборка URL](../internal/adapter/payment/mock_gateway.go#L27) |
| `/admin` и `/management` | Гость попадает на `/admin/login`. Страница входа, ресурсы и cookie pgAdmin остаются под `/admin/`. Ссылка с `/management` подчиняется тем же ограничениям. |
| `/status`, `/health` и `/ready` | При остановке Go `/status` продолжает отвечать. Для `/health` и `/ready` NGINX ограничивает подключение одной секундой, ожидание ответа тремя секундами и возвращает ошибку шлюза при недоступности Go. При отказе PostgreSQL или Redis на работающем Go `/health` сохраняет `200`, а `/ready` возвращает `503`. Проверки под `/legacy/` недоступны. |

Таблица сверена по PDF и исходникам ветки `lab4` (`2b0e0f2`) и согласована
студентом. На развёрнутом стенде проверены API, Swagger, MPA, маршруты статики,
диагностика и pgAdmin. Результаты записаны в [AI_REVIEW](../AI_REVIEW.md).
