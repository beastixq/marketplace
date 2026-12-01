# ЛР3: план реализации и прогресс

## Цель и источник истины

Реализовать api/openapi.yaml, Swagger UI, общий HTTP-клиент и перевод TUI/MPA
на /api/v2. Сохранить /api/v1 с известными ошибками и общую PostgreSQL БД.
Пользователь утвердил план в чате и поручил его реализацию. Координатор
распределяет работу специалистам; QA и итоговый reviewer независимы от авторов.
Задание: WEB_labs/WebLabs_2026_AI_transformation.docx.pdf, WebLab#3.
Контекст контракта: docs/openapi-spec.md; окончательная приёмка ЛР2 — 2026-11-10.

## Согласованные границы

- Исходный YAML содержит 50 операций. Добавление getProductReviewEligibility
  увеличивает число до 51. Генератор не используется: handler, DTO и клиент
  пишутся вручную и проверяются по YAML.
- V1 сохраняет маршруты, DTO, ошибки, snapshot role JWT, logout без blocklist,
  TTL от draft.created_at и прежний кэш. Новое поведение — отдельные usecases
  v2 и отдельные адаптеры; общий код допустим только без изменения legacy.
- Обе версии используют общую БД и один JWT/signing key. Отзыв токена и
  актуальная роль проверяются только v2. Отозванный через v2 JWT остаётся
  пригодным для v1 — это осознанное следствие сохранения ошибки v1.
- Сложный перенос старых данных исключён. Создать новую мигрированную БД;
  seeder актуализировать последним этапом. Старые Goose-файлы не менять.
- Правила оплаты принадлежат оформленному заказу: legacy сохраняет старый
  алгоритм, v2 использует persisted deadline при любом callback URL. Worker
  выбирает соответствующую policy, не отменяет чужие заказы.
- Read-union OrderRead: строгий Order с immutable snapshot/checked_out_at
  для v2; LegacyOrder с checked_out_at=null, живым адресом и вычисленным
  created_at+legacy TTL deadline. CheckoutResult содержит только строгий Order.
- Чтение допускает legacy пустые/невалидные значения профиля, компании и
  house. Входные команды v2 строги; checkout v2 отклоняет неполный адрес.
- Новый пароль: bcrypt, печатный ASCII U+0020…U+007E, длина 8–72. Login и
  current_password сохраняют совместимость с прежними bcrypt-паролями.
- Money — decimal без float64; totals NUMERIC без precision, цены NUMERIC(12,2).
  Legacy writes сохраняют cast NUMERIC(12,2). Средние округляются до двух знаков,
  половина вверх. Quantity 1…2147483647, Stock 0…2147483647, Id 1…MaxInt64.
- Product revision поддерживается DB-триггерами для product writes,
  stock/reserve/rating и category links, включая v1 и cascade. If-Match
  сравнивается атомарно с записью. Public/managed имеют разные strong tags.
- PG receipt фиксируется атомарно с checkout; неблокирующий PG guard ключа;
  replay до проверки draft, 24 часа от completion, неизменяемый результат.
  Redis — кэш receipt и revoked JWT, PostgreSQL — источник истины. Дополнительная
  Redis lease не нужна. Ошибка публикации кэша после commit не отменяет успех.
- Redis auth fail-closed: при ошибке проверки blocklist v2 не выполняет
  защищённый запрос. Volume, AOF appendfsync always, noeviction, TTL до JWT expiry.
- V2-карточки сначала читаются из PG. Поздний кэш хранит domain aggregate
  по ID+revision; перед hit проверяются актуальные revision/deleted в PG.
  При ошибке кэша читается PG; service выбирает разрешённое представление.
- TUI и MPA используют общий typed HTTP client с bearer на запрос, без
  изменяемого глобального токена. MPA остаётся в cmd/api, fixed loopback URL,
  html/template и POST/redirect. TUI не открывает БД, не знает JWT secret,
  не запускает worker. SPA и /legacy относятся к другим лабораторным.
- Seed: demo по умолчанию, bulk отдельным флагом, известные demo credentials,
  короткие имена сущностей, пустые descriptions/comments; корректные ownership,
  lifecycle, snapshots, totals, reserve, delivered-only reviews. Повтор на
  наполненной БД отклоняется с ненулевым кодом, без автоматического TRUNCATE.
- С 11.11.2026 агент самостоятельно фиксирует завершённые, проверенные этапы
  порученной задачи. Согласование точного набора файлов отменено; посторонние
  пользовательские изменения сохраняются. Push не входит в поручение.

## Изменения исходного контракта до реализации

1. Category parent_id/description в read/create, отдельный CategoryPatch;
   listCategories search (name или description) и parent=root|Id, фильтры AND,
   непосредственные дети без новой гарантии ацикличного дерева.
2. listProducts sorting_order=asc|desc сортирует price и затем id; default id ASC.
3. listUsers search (email или full_name) и role, фильтры AND, admin only.
4. Review.author_name — текущее публичное имя без контактов; понятный fallback
   для пустого имени; soft-delete не анонимизирует уже опубликованный отзыв.
5. CartItem.deleted_at required nullable, shortage create/patch → 409
   insufficient_stock. Draft не резервирует stock; checkout проверяет снова.
6. GET /products/{product_id}/review-eligibility, getProductReviewEligibility,
   buyer only, {can_review:boolean}; POST повторяет все проверки.
7. Id.maximum=9223372036854775807; новые пароли ASCII; совместимые read-схемы
   User/Seller/Address и OrderRead/LegacyOrder, строгие входные схемы.
8. Swagger /swagger/, canonical YAML embedded без второй спецификации,
   swagger-ui-dist 5.34.1 с локальными закреплёнными assets; первый servers URL /.
9. Обновить examples, проверки и сценарную матрицу; сохранить историю ЛР2.
10. Сохранить UI-фильтры истории цены: optional date_from/date_to в RFC3339,
    независимые границы [from,to); если заданы обе, from < to.
11. Использовать стандартный диалект OAS 3.1 без явного jsonSchemaDialect,
    чтобы Swagger работал с исходным YAML без предупреждения и отдельной копии.

## Сопоставление операций с текущими usecases

| Операции | Основа | Новое поведение |
| --- | --- | --- |
| registerUser | UserService.CreateUser, AuthHandler.Register | User + Location вместо token |
| issueToken, revokeCurrentToken | AuthService.Login/Logout | Token DTO, Redis blocklist v2 |
| listUsers, getUser, getCurrentUser, patchUser, deleteUser, changeCurrentPassword | UserService | Рабочий list, canonical URI, nullable phone, строгие команды |
| listCategories, getCategory, createCategory, patchCategory, deleteCategory | CategoryService | Detail handler, parent/description/filter/page |
| createSellerProfile, getCurrentSeller, getSeller, patchSeller, deleteSeller | SellerService | Current seller handler, owner/admin, nullable description |
| listProducts, getProduct, createProduct, patchProduct, deleteProduct | ProductService | Public/managed, категории, ETag/CAS |
| listProductPriceHistory | ProductService.GetProductPriceHistory | Page и сортировка, даты необязательны |
| listProductReviews, createProductReview | ProductService.GetReviewsByProductID, ReviewService.CreateReview | Author name, path product ID, ошибки |
| getProductReviewEligibility | ReviewService.CanReviewProduct + duplicate lookup | Новая buyer-only UI проекция |
| listCurrentAddresses, getCurrentAddress, createCurrentAddress, patchCurrentAddress, deleteCurrentAddress | AddressService | Owned detail, page, полный DTO, Location |
| getCurrentCart, createCartItem, patchCartItem, deleteCartItem | OrderService cart methods | Составная проекция, product ID вместо item ID |
| checkoutCart | OrderService.Checkout | Сохранить locks/split, добавить receipt/snapshot/times |
| listOrders, getOrder | OrderService + BackofficeService.GetAdminOrders | Общая role scope, полный OrderRead |
| patchOrderStatus | CancelOrder/ShipOrder/DeliverOrder | Результат перехода из той же транзакции |
| getOrderPaymentLink, processMockBankCallback | PaymentService | GET link, 204 callback, order policy |
| listReviews, getReview, patchReview, deleteReview | ReviewService | Owned/all list, actor-aware detail, nullable comment |
| getSellerStatistics | SellerService.GetSellerStats | RBAC, [from,to), empty aggregates |
| getPlatformReport, getOrderDynamicsReport, getCategorySalesReport | BackofficeService | HTTP adapters, UTC/границы/сортировка/page |

## Порядок и ответственность

### Task 1: Контракт

API analyst изменяет api/openapi.yaml и tools/openapi с согласованными поправками.
Критерий: 51 unique operationId, lint/examples/checker/scenario checks проходят.

### Task 2: Домен и порты v2

Backend владеет internal/service/v2 и необходимыми domain types. Сначала
публикует команды, результаты, service API и repository interfaces для других
исполнителей; затем реализует все usecases и checkout/payment/expiry semantics.
SQL/HTTP DTO/Redis libraries в service не импортируются. Service API отражает
operationId; детали точных Go-сигнатур фиксируются в исходниках и сообщениях.

### Task 3: Repository, схема и Redis adapters

Backend владеет новыми v2-файлами internal/repository, migrations с номера 013,
v2 cache/adapters. Порты берутся из Task 2. Существующие legacy методы сохраняются,
кроме технической совместимости, необходимой для сохранения их старой семантики.
Критерий: real PG/Redis atomicity, revision и receipt recovery.

### Task 4: HTTP/DTO, Swagger и wiring

Backend владеет internal/api/v2 (общие transport types), internal/handler/v2,
Swagger assets/embed, cmd/api wiring и server/client configuration additions.
Сначала публичный каталог → карточка через PG, затем остальные операции.
Service выбирает policy; handler сериализует разрешённый DTO. Старый router
v1 остаётся отдельным. Согласует сигнатуры с Task 2 и DTO с Task 5/6.

### Task 5: Общий клиент и TUI

Исполнитель владеет internal/apiclient/v2, internal/techui, cmd/techui и
internal/component/techui. Все обращения идут по HTTP к v2. Полный набор
действующих функций сохранён; прямой PayOrder превращается в link + callback.

### Task 6: MPA

Frontend владеет internal/web. Использует DTO Task 4 и клиент Task 5. Нет
скрытых service/repository calls. Передаёт ETag и checkout key из форм,
не повторяет stale mutation автоматически; после callback читает статус.

### Task 7: Независимая QA и review

QA владеет новыми тестами, runtime contract runner и тестовыми командами.
Проверяет контракт до реализации, затем success/error/role/PATCH/concurrency
на реальных PG/Redis/HTTP. Все 51 operationId должны иметь runtime coverage.
Приоритет — первый публичный каталог slice, затем доменные критические пути.
Итоговый reviewer не является автором реализации. Findings → исполнитель →
повтор затронутых проверок. Запрещено ослаблять ожидания ради зелёного прогона.

### Task 8: Поздний кэш карточки v2

После готовности основного API и обоих UI реализовать согласованный versioned
product cache; legacy cache не исправлять. Проверить fresh revision, cache
failure fallback, отсутствие утечки managed полей и stale ETag.

### Task 9: Seeder, документация и окончательная проверка

Seeder выполняется последним после стабилизации схемы/сервисов/DTO. Обновить
demo/bulk, docs/setup и затронутую документацию; коротко записать AI_REVIEW.
Проверить fresh migration → seed → v2/TUI/MPA/Swagger и сохранение v1.

## Acceptance gates

- go test ./..., go vet ./..., appropriate race tests, git diff --check.
- make openapi-check; отдельный real-server runner без Prism Prefer/examples.
- Все 51 operationId: реальный success, schema/status/headers; invalid input,
  missing, forbidden, nullable PATCH, page/filter/order, Money boundaries.
- PG integration: split rollback, ETag concurrent updates и v1 mutation,
  reserve/rating/category changes, receipt replay/recovery/in-progress/24h,
  payment/cancel/expiry/ship races, immutable address и maximal Price×Quantity.
- JWT: live role, revoke only one token, Redis outage и restart; v1 bugs unchanged.
- TUI + MPA + Swagger одновременно используют реальные данные; два web user
  не смешивают bearer, checkout key сохраняется при неопределённом результате.
- Локально нарушить required field реального HTTP response, получить RED,
  восстановить код и получить GREEN без изменения YAML/ожиданий.
- Seed demo и bulk согласованы, повтор отклонён, SQL invariants проверены.
- Проверки не должны молча skip integration при отсутствии DATABASE_URL.

## Прогресс

- [x] План и решения согласованы пользователем.
- [x] Исследованы все 50 текущих operationId и UI gaps.
- [x] Task 1: контракт.
- [x] Task 2: домен/порты/usecases.
- [x] Task 3: repository/schema/Redis.
- [x] Task 4: HTTP/Swagger/wiring.
- [x] Task 5: client/TUI.
- [x] Task 6: MPA.
- [x] Task 7: QA/review.
- [x] Task 8: поздний кэш.
- [x] Task 9: seed/docs/final checks.

Исходный HEAD: 1bf51abf2206c06cd588aab41ef9db154ab8e992, ветка lab3.
До реализации рабочее дерево уже содержало изменения guidance/docs/config и
два untracked generated mock. Они принадлежат исходному состоянию пользователя.
Во время исследования tools tests перезаписали игнорируемые отчёты Prism
artifacts/weblab2; исходники и БД тогда не менялись.

## Выполнено — 10.11.2026

Реализованы все 51 операция, Swagger UI, общий клиент и HTTP-интерфейсы TUI/MPA,
отдельные usecases/SQL-адаптеры, миграции 013/014, Redis adapters, поздний
revision-aware кэш карточки и seeder demo/bulk. Три модели разделены; старые
сервисы и ошибки v1 сохраняются. Проверки не являются приёмкой студентом.

| Проверка | Результат |
| --- | --- |
| Исходный `go test ./...` до реализации | PASS |
| `make openapi-check` | PASS: 28 tests, 1098 examples, 51 операция, 54 Prism requests |
| Полные `go test ./...`, `go vet ./...` после реализации | PASS |
| Real HTTP runner | PASS: 51/51 операция, 245 checks; отдельные v1/MPA probes |
| PostgreSQL/Redis integration с `-race` | PASS: 14 сценариев, настоящие locks/barriers/rollback |
| Redis stop/start и outage | PASS: 13 HTTP checks, volume retained, fail-closed и PG fallback |
| Mutant без required currency | RED на реальной сборке с overlay → GREEN обычного API; source hash неизменён |
| Seed demo/bulk | Оба сгенерированы; независимые SQL invariants и повтор/unknown CLI guards PASS |
| Chrome + одновременный live TUI | Swagger Authorize/Try it out/Merge Patch, MPA login/catalog/history; TUI запись видна в GUI/API |
| Исправление истёкшей/отозванной MPA-сессии | Независимый RED → focused tests/build/vet GREEN, narrow reviewer PASS |
| Whitespace/TOML и сохранность отдельных чужих файлов | PASS |
| Независимое итоговое review | PASS, открытых подтверждённых P1/P2 нет |

При ревью исправлены UUID header/генератор TUI, ошибки 410/callback, конкурентное
возвращение старого пароля/роли, varchar phone, body-reference 422 и parsing ID.
Браузер выявил несовместимое metadata-предупреждение Swagger; стандартный OAS
диалект устранил его без изменения paths/components. Последний GUI regression
закрыт: API 401 очищает истёкшую cookie в MPA, публичный каталог доступен гостю;
при auth 5xx/сетевой ошибке cookie сохраняется и доступ не подменяется гостевым.
В самом API недействительный bearer по-прежнему получает 401.

SHA-256 итогового YAML:
`75c1d4aa951c13c47f0acb1abb29be423a20397d902f10f9a31f699ed5ed0e88`.

Артефакты: `artifacts/weblab3/runtime/`, `qa/`, `mutant/`, `ui/`, `demo/`.
Подробные отчёты исполнителей и независимое review сохранены локально в
`.superpowers/sdd/weblab3plan/`; воспроизводимые инструменты и тесты находятся
в исходниках, команды описаны в docs/testing.md и docs/setup.md.

Для просмотра поднят отдельный demo-стенд: `http://127.0.0.1:18085/`,
Swagger `http://127.0.0.1:18085/swagger/`. Конфиг и лог —
`artifacts/weblab3/demo/config.yaml` и `server.log`. Новый demo-набор проверен
54 дополнительными read/login schema requests; original runtime/integration
БД сохранены отдельно. Учётные записи b1/b2/s1/s2/a1/n1@example.test, общий
учебный пароль Seed123!. TUI:

```bash
MARKETPLACE_API_URL=http://127.0.0.1:18085 go run ./cmd/techui -config config/client.yaml
```

NF-нагрузка, потеря Redis volume/power-loss и исчерпывающее визуальное ревью
всех экранов не проверялись. Старые known issues/диаграммный долг не закрыты
как побочный эффект. Пользовательские изменения и исходные untracked mocks
сохранены; коммиты и push не выполнялись.

## Коррекции после ревью студента — 11.11.2026

- Swagger сгруппирован по ресурсам; описания адресованы потребителю API, без
  истории лабораторных и внутренних процедур. Пример 500 больше не просит
  отсутствующий идентификатор обращения; request/trace ID не добавлялся.
- Idempotency-Key — UUID без окружающих кавычек. Сначала обновлён YAML, затем
  независимая QA воспроизвела RED, после этого исправлены HTTP/TUI/MPA и runners.
  Повтор использует прежние ключ и payload; receipt не создаёт второй заказ.
- Документация согласована с реализованным v2, OrderRead и сохранёнными
  дефектами v1. Search/name объяснены без переименования query-параметров.
- TD-003: упрощение адресных URI отложено после ЛР3. has_more, cookie-авторизация
  MPA и Swagger только v2 сохранены по решению студента.
- В AGENTS.md и настройках специалистов уточнены правила интерфейсных текстов
  и самостоятельных checkpoint-коммитов. Новый дублирующий абзац о workflow
  удалён по просьбе студента. Требуемые источники и входные данные должны быть
  определены и стабильны до запуска задачи; незавершённые зависимости ждут.
- Первый checkpoint: aa3672a. Недостающая история реализации от 10.11 не
  воссоздаётся задним числом: оставшаяся работа фиксируется текущими этапами.

Актуальный SHA-256 YAML: 233e72f4f69d936153fdb6fcc28194d2d46c30fe0220ea8799939a34e9d6fdff.
Исходный и реально отданный сервером YAML совпадают. Проверки коррекций прошли:
полные Go test/vet, openapi-check, 14 PG/Redis integration cases с -race,
seed demo/bulk SQL/CLI checks, runtime 51/51 операция и 251 HTTP-проверка.
Повтор checkout не создаёт второй заказ и не увеличивает резерв повторно.
Chrome показал 11 ресурсных групп, 51 операцию и пять адресных операций
в Addresses, без ошибок схемы; favicon.ico возвращает 404. Независимый reviewer
gpt-6-astra не нашёл подтверждённых P1/P2/P3 в коррекциях. Полное прежнее
изменение повторно целиком не ревьюилось; использован предыдущий отчёт.

Первоначальные коммиты до разбиения истории: aa3672a — инструкции и правила Git;
1bb2eb6 — полный API v2,
Swagger и HTTP-клиенты TUI/MPA с исправлениями. Seeder и согласованная
документация фиксируются отдельным завершающим checkpoint. Точный индекс
API-коммита экспортирован отдельно: go test ./... прошёл без чужих mock/config
файлов. Проверены локальные Markdown-ссылки в 23 документах и сохранность
шести исходных пользовательских файлов по SHA-256. Push не выполнялся.

## Разбиение истории для ревью — 11.11.2026

По запросу студента большой локальный коммит разделён по ответственности.
Прежняя история сохранена веткой backup/lab3-before-split-20261111, поэтому
старые SHA в датированных проверках остаются историческими ссылками. Итоговое
содержимое приложения совпадает с e249071; дополнены только записи этого
разбиения и аудита настроек моделей в документации.

- 3cd9f8ba — Уточнены контракт API v2 и транспортные DTO.
- 9c367842 — Реализованы usecases v2 и хранение с сохранением поведения v1.
- beae7b39 — Добавлены HTTP-адаптеры v2, Swagger и общий API-клиент.
- e1a26073 — Переведены TUI и MPA на HTTP API v2.
- 711f1e12 — Актуализированы профили seeder demo и bulk.
- 4bfeae3c — Добавлены независимые проверки API, клиентов и хранения.

Документация фиксируется заключительным коммитом этой последовательности.
Новые тесты выделены отдельно; обновления существующих тестов остаются с
соответствующим кодом, чтобы промежуточные состояния проходили проверки.
Независимая QA экспортировала каждый из семи кандидатов через git archive:
все go test ./... прошли без пользовательских config tests/mocks. Финальное
дерево также прошло 33 Node-теста, lint, 1098 примеров и сценарную матрицу.
Повторных PG/Redis/browser/NF проверок при разбиении не выполнялось: код
приложения и YAML не менялись. Отчёт — локальный commit-split-qa-report.md.

Аудит журналов turn_context уточнил фактические настройки: первоначальные
исполнители ЛР3 — gpt-6.1-sol/high, исследование — xhigh, первоначальный reviewer
— gpt-6-astra/high. В волне коррекций 11.11 исполнители и QA использовали
gpt-6.1-sol/low из-за отсутствия явного effort; reviewer — gpt-6-astra/high.
Последующая QA разбиения запущена явно на gpt-6.1-sol/high. По новому требованию
студента все дальнейшие задачи используют gpt-6.1-sol/high, ревью — xhigh.
Правило и настройки фиксируются отдельным checkpoint.

## Дополнительные исправления — 11.11.2026

- 3b7add3: новые repository v2 возвращают нулевой результат при ошибках Scan,
  завершающего Rows.Err, гидратации агрегатов и commit. Два независимых набора
  регрессий воспроизводят RED через overlay исходных файлов, затем GREEN.
- 14cdefa: MPA переводит cart_item_exists в существующее понятное уведомление
  со ссылкой на корзину. Неизвестные ошибки не раскрывают текст HTTP-клиента;
  повторное добавление не увеличивает количество автоматически.
- 88a8974: новые миграции разделены на 013 revision, 014 totals, 015 snapshot/policy,
  016 receipts/grants, 017 phone. Миграции 001–012 не менялись. Для прежней локальной
  нумерации нужна свежая БД, без правки записей Goose вручную.
- TD-004: неоднозначность search зафиксирована как техдолг; параметры не менялись.
  Default и example в исходном YAML также сохранены по указанию студента.

Проверки: полные go test ./... -count=1 и go vet ./... прошли после обоих
исправлений. Независимый reviewer gpt-6.1-sol/xhigh подтвердил коррекции,
без открытых P1/P2/P3. SQL QA на отдельном PostgreSQL 15484: fresh 001–017 Up,
26 промежуточных состояний Down/Up, 102 проверки на старой и новой схемах,
побайтное совпадение нормализованных schema-only dumps. Известные ограничения
Down для большого total и phone30 сохранены, транзакционный откат подтверждён.

Новая fresh17 заполнена актуальным seeder demo; исправленная сборка API
запущена на 18085 с этой БД. Реальная проверка в Chrome: вход b1, открытие p6,
первое добавление и повторный клик. Показано дружелюбное сообщение и ссылка
в корзину, HTTP/code не видны; количество осталось 1. Добавленная проверкой
позиция удалена, исходные позиции корзины сохранены. Эти действия не являются
повтором всей runtime/NF-матрицы. Артефакты: artifacts/weblab3/repo-errors/,
cart-gui/ и migration-split/. Старые 5432 и 15483 не изменялись SQL QA.

В обсуждении сравнивались отказ после потребления draft, восстановление текущих
заказов по cart_id и сохранённый результат по UUID. После рассмотрения практики
студент подтвердил текущий Idempotency-Key и checkout_receipts; см. решение ниже.
Адресация конкретной корзины и её предусловия пока обсуждаются. Контракт checkout,
receipt и TUI-state не менялись. Полное разделение service/v2 на предметные
сервисы ожидает стабилизации требуемых API-входов; это ещё не выполненный результат.
Read-only REST audit просмотрел все 51 операции: POST/orders и локальный
product_id позиции допустимы; generation-identity текущей корзины и адресуемость
checkout-result требуют отдельного решения. Изменения URI не следуют из одного
предпочтения существительных, полный Fielding REST требует больше соглашений.

Продолжение обсуждения: студент предложил убрать /users/me и адресовать
черновик как заказ, затем применять эту модель последовательно. Пока это
обсуждение, не разрешение менять контракт. Следующее решение — идентичность
одного multi-seller draft при превращении в несколько seller orders. Правило
«оформленные заказы разделяются по продавцам» подтверждено; конкретная схема
URI и полный сервисный рефакторинг пока не согласованы.

### Подтверждение идемпотентности checkout — 11.11.2026

После обсуждения отраслевой практики студент оставил текущую гарантию ЛР2:
Idempotency-Key только у checkout, сохранённый успешный результат на 24 часа
и checkout_receipts. Удаление механизма не начиналось; YAML и код не менялись.

Отдельная строка соответствует операции оформления, которая может создать
несколько заказов. Она связывает покупателя, ключ, исходный запрос и результат;
заказы, резерв и receipt фиксируются в одной PostgreSQL-транзакции. Это позволяет
повторить запрос после потери ответа и вернуть первоначальный результат даже
после потребления draft или изменения состояний заказов. Поле source_draft_id
на заказах позволило бы найти созданную группу, но само по себе не сохраняет
первоначальный ответ и условия повторного запроса. Поэтому таблица соответствует
принятой гарантии, а не дублирует отдельный заказ без самостоятельной цели.

### Аудит полноты ЛР3 и ИИ-трека — 11.11.2026

Проверен HEAD bafb8b3 по основному заданию и шести пунктам ИИ-трека
(стр. 7–8 WebLabs 2026). API/Swagger, оба префикса, Repository, отдельные
DB/domain/DTO и общий HTTP-клиент TUI/MPA присутствуют. Реальная одновременная
работа Swagger, TUI и MPA ранее показана в artifacts/weblab3/ui/browser-and-tui.md;
это датированный показ, а не новый браузерный прогон текущего аудита.
Бонусы JWT/RBAC и GUI через новый API реализованы. GraphQL отсутствует;
это необязательный бонус, а не оставшаяся обязательная функция.

Независимые api-analyst и qa-engineer работали на gpt-6.1-sol/high,
code-reviewer — на gpt-6.1-sol/xhigh. Свежие результаты:

- go test ./... -count=1, go vet ./..., git diff --check — PASS;
  go test также прошёл на чистом git archive HEAD без локальных файлов.
- make openapi-check — PASS: 28 validator tests, 1098 schema/example checks,
  51 операция, 54 запроса Prism; make openapi-runtime-test — 5/5 PASS.
- Отдельные PostgreSQL/Redis: 14 v2 integration cases с -race — PASS.
  Созданы две новые QA БД на 15484, применены 013–017 поверх template12;
  исходная bulk-БД 5432 не изменялась. Миграции 001–012 заново не прогонялись.
- Текущая обычная сборка: 51/51 операция, 251 HTTP-проверка, дополнительно
  7 legacy и 3 MPA probes. SHA исходного и выданного Swagger YAML совпал:
  233e72f4f69d936153fdb6fcc28194d2d46c30fe0220ea8799939a34e9d6fdff.
- Настоящий Go overlay mutant без required currency дал RED на том же runner;
  обычная сборка затем дала GREEN. Исходные DTO/YAML и assertions не менялись.

Команды и границы проверки: docs/testing.md; подробный локальный отчёт —
.superpowers/sdd/weblab3plan/lab3-proof-qa-report.md, новые логи/JSON —
artifacts/weblab3/audit/. Эти raw-артефакты ignored и отсутствуют в fresh clone;
исходники тестов, runner и команды версионированы. Полный legacy repository
integration suite, NF-нагрузка, Redis outage/restart и браузерный показ этим
аудитом не повторялись. Новых функциональных дефектов в проверенном объёме нет.

Полная приёмка ЛР3 с ИИ-треком не заявляется. Ниже отдельно зафиксированы
ограничения доказательств, неблокирующий архитектурный долг, историческое
отклонение процесса и личная приёмка:

1. Минимальные классы success/invalid/missing/PATCH/access покрыты, но прямого
   v2-покрытия всех критериев четырёх сценариев ЛР1 нет. Не найдены проверки:
   checkout с чужим/несуществующим адресом, пустой корзиной и нехваткой stock
   с полным сравнением состояния; точные statistics и границы [from,to);
   запреты второму seller для чужих product/statistics и stock ниже reserve
   с неизменностью history; чужой review, rating вне 1–5 и запрет отзывов
   на paid/shipped с неизменностью PG; отмена paid с проверкой stock/reserve;
   rollback при ошибке сохранения shipping. Близкие тесты других ветвей или v1
   эти критерии v2 не доказывают. Это пробелы доказательств, не найденные баги.
2. Неблокирующий архитектурный долг: readV2Order в
   internal/repository/v2_orders.go:43 вычисляет CreatedAt + legacyPaymentTTL
   при чтении legacy-заказа. По правилам проекта расчёт относится к service;
   при последующей правке границ стоит перенести его в usecase, сохраняя
   прежнее поведение. Наблюдаемой функциональной ошибки нет; полное предметное
   разделение service/v2 для такой локальной правки не требуется.
3. Исторический процесс не выполнил строгое «сначала один законченный
   вертикальный сценарий, затем остальные»: широкая параллельная реализация
   началась раньше первого зафиксированного полного сценария. Позднее разбиение
   Git не исправляет прошлую последовательность. Это отклонение нужно честно
   раскрыть; повторный показ сценария не докажет первоначальный порядок.
4. Самостоятельная проверка ожидаемых результатов студентом, итоговая приёмка
   и защита с объяснением кода/небольшим изменением с ИИ остаются личными
   действиями студента. Агентские прогоны их не заменяют.

Переработка URI, полное дробление сервисов и TD-004 не добавлены в обязательный
остаток ЛР3. Подтверждённые Idempotency-Key и checkout_receipts сохранены.

### Явные маршруты и ресурсные обработчики — 11.11.2026

Студент поручил убрать динамическую регистрацию из YAML и диспетчеризацию
commerce/catalog/identity. Согласованный объём: явные chi routes, именованные
HTTP-методы и файлы по ресурсам; отсутствие глобальных document/operations/init.
Проверка полей по OpenAPI сохраняется отдельной зависимостью валидатора;
маршруты, обработчики и authentication policy задаются явно. Контракт v2,
legacy v1, бизнес-логика и исходная bulk-БД не меняются.

Рабочий план: .superpowers/sdd/weblab3plan/explicit-routes-plan.md;
ledger и отчёты — .superpowers/sdd/explicit-routes-plan/. Порядок: независимый
QA baseline → backend → адаптация внутренних тестов и полный QA → независимый
review → проверенные тематические коммиты. Исполнители/QA gpt-6.1-sol/high,
reviewer gpt-6.1-sol/xhigh.

Во время работы независимо обновлены AGENTS.md/.codex и правила startup.
Они сохранены как чужие изменения. NewRouter теперь может возвращать error;
минимальная правка cmd/api передаёт startup errors в main, освобождает ресурсы
и задаёт владение уже существующим expiration worker. QA адаптирует только
необходимые test callers, сохраняя прежние HTTP-ожидания.

Результат: 51 явный typed binding в router.go, общие middleware в трёх chi.Group
(public, protected, optional-auth product reads). Именованные HTTP-методы лежат
в десяти ресурсных файлах; handler.go содержит только зависимости Handler.
Общие request/response/middleware helpers отделены, commerce.go удалён;
нет operationId switch, global registry, init или второго path matcher.
31 явный fallback сохраняет точные Allow и приоритет literal resources.
Checkout проверяет один заголовок canonical длины 36 через google/uuid.Validate;
регулярка на каждом запросе удалена, lowercase/uppercase и прежние 400 сохранены.
NewRouter возвращает error caller; run освобождает ресурсы и cancel/wait worker,
сохраняя прежние startup exit codes 1/2/3.

QA сначала получила PASS на исходной реализации с новыми независимыми route
tests. После рефакторинга прошли полный Go test/vet и 14 PG/Redis integration
cases с -race. Затем после уточнений группировки и UUID повторно прошли handler
suite/race, 13 UUID cases, текущая сборка API: 51/51 операция, 251 HTTP-проверка,
7 v1 и 3 MPA probes, дополнительно 49 реальных routing probes. CLI codes 1/2/3
проверены до группировки/UUID, main с тех пор не менялся. 14 integration cases
не выдаются за повтор после этих последних локальных правок.

YAML не менялся; source/Swagger SHA 233e72f4…dff совпал. Бинарник final QA имеет
SHA 98a71bce…be32. После его сборки в router.go изменена только пунктуация
комментариев: reviewer проверил совпадение всех non-comment строк; остальные
18 production hashes совпали. Это ограничение provenance, не новый runtime.
Независимые functional/spec и architecture/code-quality verdict — APPROVE,
подтверждённых замечаний нет. Локальные reports в указанном workspace,
raw evidence — artifacts/weblab3/explicit-routes/. БД тестов изолированы на 15484;
исходная bulk-БД 5432, API YAML и бизнес-логика не менялись. Пробелы приёмочного
покрытия четырёх сценариев из предыдущего аудита этим рефакторингом не закрыты.

Фиксация: a00133f — production refactor и необходимые адаптации существующих
test callers; 16e1142 — независимые route regression tests. Чистый staged export
первого коммита отдельно прошёл go test ./..., затем чистый git archive 16e1142
прошёл go test ./... -count=1 и go vet ./.... Поэтому окончательное committed
application tree проверено без чужих локальных файлов. Документация вынесена
в отдельный завершающий коммит.


### Переход к v2-only и общему main — 01.12.2026

Студент согласовал завершение ЛР3, устранение частичного результата checkout
при rollback, современную сортировку, затем удаление v1 и старых сервисов.
Сохранён исторический результат ЛР3 в 3546ef1; 5dcd986 исправляет checkout
(реальный RED → GREEN), 11e18d0 обновляет сортировку, 2e26836 удаляет v1 и
переносит тесты. 2f8f38b сокращает агентские инструкции и обновляет текущую
документацию. Исторические строки заказов читаются через v2, их effective
payment deadline сохраняется; таблицы и миграции не удалены.

Решение студента: сохранить максимально осмысленное покрытие при переходе;
сервисный и репозиторный перенос и TAD E2E/runner выполнены агентами
gpt-6.2-sol/high. Карта и ограничения: [test-port-v2](docs/test-port-v2.md).
Ветки TAD до benchmark включительно объединены из 37c5a9b, незакоммиченный
loadtest и прочие пользовательские правки не входят в эту фиксацию.
