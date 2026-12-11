# OpenAPI: внешний REST-контракт

OpenAPI 3.1.0, `info.version: 2.0.0`, пути `/api/v2/...`.
Единственный исходный контракт — [api/openapi.yaml](../api/openapi.yaml).
Студент окончательно принял контракт ЛР2 2026-11-10. ЛР3 реализовала обе версии;
после её завершения по решению студента v1 удалена. Сервер обслуживает только
`/api/v2` и Swagger UI по `/swagger/`. TUI и MPA используют общий типизированный HTTP-клиент v2.
Фактические проверки реализации и оставшиеся ограничения записаны в
[плане ЛР3](../weblab3plan.md); приёмка контракта не заменяет runtime-проверки.

Источник требований — [F-1–F-6 и четыре сценария](../README.md#требования-к-системе),
[ADR-1/ADR-2 и решение v2 ADR-3](ADR.md). [API contract](api-contracts.md) описывает текущие соглашения.

Этот документ содержит ресурсы, доступ, соглашения, mapping сценариев,
обоснование HTTP и воспроизводимые команды. Фактический цикл работы — в
[AI_REVIEW](../AI_REVIEW.md); подробные ревью, diff и приёмка — в
[плане/журнале](../weblab2plan.md#7-ревью-и-коррекции-контракта).
Проверки контракта не доказывают выполнение бизнес-логики или NF-целей.
Согласованные три коммита и их текущее состояние — в
[активном разделе плана](../weblab2plan.md#11-согласованная-переработка-и-коммиты--активное-выполнение);
архивный исходный draft не заменяет итоговый контракт для реализации ЛР3.

## Уточнения контракта для ЛР3

Исходная приёмка ЛР2 и её проверки сохранены в [журнале ЛР2](../weblab2plan.md).
Следующие поправки согласованы для реализации ЛР3; контракт на момент её завершения содержал
**51 уникальный operationId**. После ЛР5 по тестированию актуальный YAML содержит
54 операции. Само число операций не доказывает runtime-покрытие;
его результаты приведены в [плане ЛР3](../weblab3plan.md).

- `Category` возвращает required nullable `parent_id` и `description`;
  `CategoryCreate` принимает их необязательно, `CategoryPatch` отдельно описывает
  непустой patch. `listCategories.search` ищет подстроку name или description
  без учёта регистра; `parent=root` выбирает корни, `parent=Id` — непосредственных
  детей. Фильтры объединяются через AND. Новая гарантия отсутствия циклов не вводится.
- `listProducts.sorting_order=asc|desc` сортирует price, затем id в том же
  направлении; без параметра остаётся id ASC. Чтение `category_ids: []` допустимо
  после v1-записи или удаления категории; v2 write сохраняет непустой список.
  Поиск товаров использует параметр `name` и только имя товара. Это отличается
  от `search` пользователей (email/full_name) и категорий (name/description);
  параметры не являются взаимозаменяемыми alias.
- `listProductPriceHistory` сохраняет фильтр периода из TUI/MPA: независимые
  необязательные RFC 3339 `date_from` и `date_to` ограничивают changed_at
  интервалом [date_from,date_to). Нижняя граница включена, верхняя исключена;
  отсутствие границы не ограничивает эту сторону. При обеих датах требуется
  date_from < date_to, иначе 400. Число операций остаётся равным 51.
- Admin-only `listUsers` поддерживает search по email/full_name без учёта
  регистра и role; оба фильтра применяются через AND.
- `Review.author_name` — текущее публичное имя автора без контактов; пустое имя
  отображается как «Покупатель». Soft delete пользователя не анонимизирует отзыв.
  Buyer-only `getProductReviewEligibility` возвращает `{can_review: boolean}`
  для delivered-покупки без существующего своего отзыва; POST повторяет проверки.
- `CartItem.deleted_at` — required nullable дата soft delete товара. POST/PATCH
  корзины отклоняют quantity сверх доступного остатка с 409 `insufficient_stock`;
  draft не резервирует товар, checkout повторно проверяет остаток.
- `Id.maximum` записан точным целым `9223372036854775807`. Новые пароли
  регистрации/смены используют печатный ASCII U+0020…U+007E, 8–72 байта.
  Login/current_password сохраняют совместимость с прежними bcrypt-паролями.
- Read-схемы сохраняют legacy email без проверки формата, пустые full_name,
  company_name и house. Входные команды v2 остаются строгими; checkout с неполным
  адресом отклоняется с 422. `OrderRead` — oneOf строгого `Order` и `LegacyOrder`.
  У `Order` immutable snapshot и datetime `checked_out_at`; у `LegacyOrder`
  `checked_out_at=null`, nullable seller_id, текущий адрес книги либо null,
  deadline = created_at + legacy TTL. Доступ к живому адресу проверяется через
  заказ; владение адресной книгой не требуется от продавца заказа.
  `CheckoutResult.orders` содержит исключительно строгий `Order`.
- JWT и signing key общие с v1; отзыв токена и актуальная роль гарантированы
  запросами v2. Legacy v1 намеренно продолжает принимать отозванный JWT и роль
  из токена: ЛР3 не исправляет эти известные ошибки v1.
- Первый `servers.url` — `/`, чтобы Swagger UI использовал текущий origin.
- Явный `jsonSchemaDialect` опущен: стандартный OAS 3.1 base dialect включает
  JSON Schema Draft 2020-12 и поддерживается Swagger UI 5.34.1. Схемы и поведение
  сохранены; checker продолжает использовать Ajv2020. Основание —
  [OpenAPI 3.1.0, §4.8.24.2.3](https://spec.openapis.org/oas/v3.1.0.html#specifying-schema-dialects).

Текущие contract-check отчёты сохраняются в `artifacts/weblab3/`, не перезаписывая
исторические `artifacts/weblab2/`. Mock и schema checks не доказывают runtime
RBAC, stock atomicity, отзыв JWT, replay или платёжную policy.

## Реестр ресурсов и операций

Названия ниже — стабильные `operationId`. «Свой» означает проверку владельца
по актуальному пользователю, а не доверие ID из запроса. Все пути имеют префикс
`/api/v2`; публичное API означает внешнюю границу приложения, не отсутствие auth.

| Ресурс / пути без префикса | Операции | Данные / доступ / основание |
| --- | --- | --- |
| `GET /users`, `POST /users` | `listUsers`, `registerUser` | Список только admin; саморегистрация buyer/seller с email, паролем, именем и необязательным телефоном, без назначения admin/analyst. |
| `POST /tokens`, `DELETE /tokens/current` | `issueToken`, `revokeCurrentToken` | JWT либо запрос email-кода; выход отзывает именно текущий JWT. Любой действующий пользователь. |
| `POST /tokens/confirmations` | `confirmToken` | Подтверждение второго фактора, выдача JWT только после действующего одноразового кода. |
| `POST /account-recoveries`, `POST /account-recoveries/confirmations` | `requestAccountRecovery`, `confirmAccountRecovery` | Восстановление после блокировки через email; не выдаёт JWT и не меняет пароль. |
| `GET/PATCH/DELETE /users/{user_id}` | `getUser`, `patchUser`, `deleteUser` | Owner/admin; password_hash не возвращается. Только admin меняет role; смена роли действует на следующем запросе, удалённый пользователь не авторизуется. |
| `GET /users/me`, `PATCH /users/me/password` | `getCurrentUser`, `changeCurrentPassword` | GET — удобный alias личного профиля; пароль меняется отдельно текущим пользователем. |
| `/categories`, `/categories/{category_id}` | `listCategories`, `getCategory`, `createCategory`, `patchCategory`, `deleteCategory` | Публичное чтение, запись admin. Справочник для каталога и публикации товара. |
| `POST /sellers`, `GET /sellers/me`, `/sellers/{seller_id}` | `createSellerProfile`, `getCurrentSeller`, `getSeller`, `patchSeller`, `deleteSeller` | Публичный GET компании/описания/рейтинга без контактов владельца. GET /me — alias; PATCH/DELETE по ID доступны owner seller/admin и не переносят профиль другому user_id. |
| `GET/POST /products`, `GET/PATCH/DELETE /products/{product_id}` | `listProducts`, `getProduct`, `createProduct`, `patchProduct`, `deleteProduct` | Единый каталог и CRUD. Admin видит полный товар, seller — свой полный, остальные — публичный. Seller создаёт без seller_id, сервер выводит владельца; admin обязан указать seller_id. Stock абсолютный, reserve read-only; PATCH/DELETE требуют свежий If-Match. F-1/F-5. |
| `GET /products/{product_id}/price-history` | `listProductPriceHistory` | Публичная read-only история цен. |
| `GET/POST /products/{product_id}/reviews` | `listProductReviews`, `createProductReview` | Публичный список; buyer создаёт rating/comment без product_id в теле, только после delivered и не более одного отзыва на товар. Missing product 404, нет права 403, duplicate 409. F-6. |
| `/users/me/addresses`, `/users/me/addresses/{address_id}` | `listCurrentAddresses`, `createCurrentAddress`, `getCurrentAddress`, `patchCurrentAddress`, `deleteCurrentAddress` | CRUD собственных адресов buyer; user_id задаёт сервер. F-2/F-3. |
| `GET /users/me/cart`, `POST /users/me/cart/items`, `/users/me/cart/items/{product_id}` | `getCurrentCart`, `createCartItem`, `patchCartItem`, `deleteCartItem` | Cart — проекция единственного draft заказа, не новая таблица. Первое добавление создаёт draft; существующая позиция меняется PATCH, не дублируется POST. F-2/ADR-2. |
| `POST /orders` | `checkoutCart` | Только buyer: draft/cart ID + свой address ID; Idempotency-Key только здесь. Атомарный reserve/fixed price/address snapshot/split по seller; ответ всегда список orders. F-3/ADR-1/ADR-3. |
| `GET /orders` | `listOrders` | Buyer own / seller relevant own / admin all через одну коллекцию. Не включает draft; пагинация и фильтр статуса. |
| `/orders/{order_id}` | `getOrder`, `patchOrderStatus` | Buyer own, seller relevant own, admin. PATCH: buyer/admin cancel pending/paid; только seller own paid→shipped→delivered. Клиент не назначает paid. F-4. |
| `GET /orders/{order_id}/payment-link`, `POST /payment-callbacks/mock-bank` | `getOrderPaymentLink`, `processMockBankCallback` | Buyer own pending / публичная учебная техническая граница. Ссылка не создаёт платёж/попытку, callback использует неподписанный demo token. F-4. |
| `GET /products/{product_id}/review-eligibility` | `getProductReviewEligibility` | Только buyer; предварительная can_review-проекция delivered-покупки и отсутствия своего отзыва. POST повторяет проверки. |
| `GET /reviews`, `GET/PATCH/DELETE /reviews/{review_id}` | `listReviews`, `getReview`, `patchReview`, `deleteReview` | Buyer own / admin all; фильтр product_id для списка. PATCH только owner buyer; admin читает и удаляет для модерации, не редактирует мнение автора. Создание — во вложенной коллекции товара; Location ведёт на /reviews/{review_id}. |
| `GET /sellers/{seller_id}/statistics` | `getSellerStatistics` | Seller own; admin/analyst any. Интервал [date_from,date_to), paid/shipped/delivered; не публично. F-5. |
| `GET /reports/platform`, `/reports/order-dynamics`, `/reports/category-sales` | `getPlatformReport`, `getOrderDynamicsReport`, `getCategorySalesReport` | Admin/analyst read-only, без персональных адресов/телефонов и произвольного доступа к БД. F-5. |

Read-only отчёты, история цен и рейтинги не нуждаются в искусственном CRUD.
`order_items` включены в заказ, `product_categories` — массив ID; внутренние
таблицы и триггеры не превращаются в самостоятельные ресурсы автоматически.
Для всех пяти ролей есть необходимые функции; admin/analyst не получают
покупательскую корзину только из-за широкой роли в PostgreSQL.

Canonical URI ресурса не зависит от роли. `/users/me` и `/sellers/me` — только
GET-aliases; адресная книга, корзина и смена пароля сохраняют текущие `/me`-пути.
Отдельные `/admin/...`, `/sellers/me/products` и списки заказов по роли не нужны.

### Матрица доступа

| Функция | Гость | Buyer | Seller | Admin | Analyst |
| --- | --- | --- | --- | --- | --- |
| Публичный каталог / категории / история / отзывы / профиль seller | read | read | read | read | read |
| Текущий user / JWT logout | — | own | own | own | own |
| Users / роли и moderation категорий | — | — | — | manage | — |
| Seller company profile | read | read | own manage | moderation | read |
| Product stock/reserve / CRUD | — | — | own | any | — |
| Addresses / cart / собственные reviews | — | own | — | только review moderation | — |
| Orders / items / delivery address | — | own | own relevant | any | — |
| Cancel pending/paid | — | own | — | any | — |
| Ship / deliver | — | — | own | — | — |
| Получение payment link | — | own pending | — | — | — |
| Seller statistics | — | — | own | any | any |
| Platform / order dynamics / category sales reports | — | — | — | read | read |

Саморегистрация buyer/seller открыта; callback — отдельная публичная учебная
граница Mock Bank. Упомянутые роли PostgreSQL не определяют HTTP-доступ.

## Общие соглашения

OpenAPI 3.1.0, JSON Schema 2020-12. `servers` содержит только origin;
версия API находится в каждом полном пути. Идентификаторы — positive int64.
Деньги — десятичные строки с ровно двумя знаками, RUB; цены положительные,
суммы/выручка могут быть нулевыми. Даты — RFC 3339 с часовым поясом.

Коллекции: page=1, limit=20, максимум 100, ответ `items`, `has_more`, `page`,
`limit`; пустая коллекция — 200, отсутствие индивидуального ресурса — 404.
Отсутствующий draft — 404 `cart_not_found`; чтение не создаёт корзину.
Порядок сортировки фиксируется в описании каждой коллекции; `has_more` не
гарантирует snapshot при конкурентных изменениях, обязательного total нет.

PATCH использует `application/merge-patch+json`: отсутствие свойства сохраняет
его; null удаляет необязательное значение; массив заменяется целиком. Обязательные
поля удалить нельзя. Серверные поля, пустой patch и неизвестные поля отклоняются.
Очищенные phone/description/comment возвращаются как JSON null: каноническая
сериализация сохраняет required nullable-свойства read-схем, а не опускает их.
Только Product PATCH/DELETE обязательно защищены If-Match; прочие PATCH не
обещают защиты от lost update. Stock нельзя установить ниже текущего reserve.

GET /products и GET /products/{product_id} допускают отсутствие bearer,
но переданный невалидный токен даёт
401, без переключения в гостя. Admin получает `ManagedProduct` для любого
товара, seller — для своего; guest/buyer/analyst и другой seller получают
`PublicProduct`. Вход продавца не превращает общий каталог в список своих:
для него используется обычный seller_id-фильтр, не предоставляющий новых прав.
Role-dependent GET отвечает `Cache-Control: no-store` и `Vary: Authorization`.
Деталь отдаёт сильный непрозрачный ETag выбранного представления; public и
managed теги различаются. Изменяющий клиент сначала читает своё полное
представление. If-Match принимает корректные списки strong/weak validators,
сравнивает только сильным сравнением; weak-only и stale дают 412, отсутствие
заголовка — 428. `*` — корректный HTTP-синтаксис, но запрещён нашим API-профилем
(400), который требует конкретную версию товара.

Токены: bearer JWT; роль читается из актуального состояния пользователя на
каждом защищённом запросе. Logout отзывает текущий токен, не все устройства.
Владение/роли описаны отдельно от bearer-схемы OpenAPI: JWT сам по себе не
обещает разрешение. Защищённые ответы и ошибки — `Cache-Control: no-store`.

Checkout: `Idempotency-Key` передаётся как UUID без окружающих двойных кавычек,
например `Idempotency-Key: 26f15be8-7b87-4539-912c-7ebf133fbf13`.
Ключ пользователя+операции хранит успешный результат 24 часа от завершения; replay возвращает
сохранённый результат; изменённый payload и ещё выполняющийся запрос — разные
409. Повтор результата не означает актуальный статус заказа: для этого GET.
Окно оплаты начинается от успешного checkout, `payment_expires_at` задаёт сервер.
Платёжный callback не списывает stock/reserve; отгрузка списывает их ровно один раз.

`Order.address` — неизменяемый `OrderAddressSnapshot`, полученный при checkout:
копируются id/city/street/house/zip_code/is_default выбранного адреса. ID означает
происхождение, is_default — флаг на момент оформления. Изменение адресной книги
не меняет ни один уже созданный заказ, включая обе ветви split; отдельного PATCH
адреса заказа нет. Удаление используемого адреса по-прежнему даёт 409. Независимое
хранение снимка реализовано для checkout v2; legacy-заказы сохраняют живой адрес
и возвращаются как `LegacyOrder` через `OrderRead`. См. [ADR-3](ADR.md#adr-3-фиксировать-снимок-адреса-при-оформлении-v2).

### Результат PATCH и платёжный callback

Успешный `patchOrderStatus` возвращает схему `OrderRead` согласно policy заказа и снимок результата
выполненного перехода: запрос shipped/delivered/cancelled получает тот же status.
Named examples и отдельная проверка request→response показывают эту гарантию;
`OrderRead` также допускает pending/paid при чтении. Это соглашение операции,
а не универсальное требование HTTP PATCH. Клиент не назначает paid через PATCH.
Оплата обрабатывается `processMockBankCallback`: валидный pending-заказ
становится paid, callback отвечает 204 без тела. Уже paid/cancelled также
получает 204 без изменения; это acknowledgment, не доказательство оплаты.
Актуальный статус читается через `getOrder`, использующий схему `OrderRead`.

## Отдельный не-REST-контракт

Не требуется: сценарии используют запрос/ответ и чтение актуального состояния.
Учебный Mock Bank возвращает HTTP callback, описанный в этом же YAML; HTML-страница
банка — интерфейсный шаг, не REST-ресурс платежа. Дорожки BPMN не требуют
микросервисов/брокера. SSE, WebSocket, gRPC и GraphQL не добавляются. Это не
production-интеграция: base64 token не подписан, не защищает от подделки/повтора;
замена реальным банком требует отдельного согласования.

## Историческое сопоставление v1 и v2

Таблица описывает результат ЛР3 до удаления v1; её прежняя колонка не является действующим API.

| Сохранённый v1/PPO | Реализация v2 |
| --- | --- |
| DTO товара без категорий/полного набора данных | Общие products/users/sellers/reviews/orders URI; Categories, rating, available_quantity, выбранное по правам public/full представление. Role/ownership и допустимые поля решает service/usecase; handler отображает разрешённый DTO. |
| Абсолютный stock без версии | Сильные ETag представлений, списки If-Match со strong comparison, 428/412; версия учитывает stock/reserve/category/rating и изменения через v1 тоже. BUG-002 остаётся открытым для v1; MPA передаёт ETag через v2. |
| Публичные seller stats, нет analyst routes/admin orders JSON | Owner/admin/analyst access и отчёты; GET /orders с областью admin all, без персональных заказов для analyst. |
| POST cancel/ship/deliver | PATCH status с явными role/ownership/source-state правилами. |
| Checkout без dedup, ID-only ответ | POST orders с Idempotency-Key и orders[]; одна/несколько групп, rollback, повторы при сбоях. |
| Заказ хранит address_id адресной книги | Независимый снимок адреса на checkout по ADR-3; изменение книги не меняет доставку существующего заказа. Применяется к single/multi-seller checkout; delete-used-address остаётся 409. |
| TTL от старого draft.created_at | `payment_expires_at` от checkout для обеих ветвей. BUG-001 остаётся открытым для legacy-заказов; v2 сохраняет deadline и отдельную payment policy. |
| JWT role snapshot, logout без blocklist | Немедленная актуальная роль и отзыв текущего JWT. |
| Неполная/необязательная пагинация, empty products может 404 | Общие page/limit defaults и items/has_more, empty 200. |
| `{"error":"message"}`, денежные JSON numbers | Problem Details + stable code, суммы как decimal strings. |
| `orders.total_amount NUMERIC(12,2)`, агрегаты numeric/decimal | Money без произвольного предела цифр: Price="9999999999.99" × Quantity=2147483647 даёт "21474836469978525163.53", что прежний предел 18 цифр отвергал. В ЛР3 totals хранятся в NUMERIC без precision; legacy writes сохраняют прежний cast NUMERIC(12,2). |
| bcrypt ограничивает пароль 72 байтами | Новые пароли — печатный ASCII U+0020…U+007E, 8–72 байта; login/current_password сохраняют совместимость с прежними bcrypt-паролями. |

ЛР3 сохранила `/api/v1` и реализовала `/api/v2` по принятому YAML. После лабораторной v1 удалена. TUI и MPA
работают через общий HTTP-клиент; PostgreSQL хранит snapshots, deadlines и
checkout receipts, Redis — отзыв JWT и кэш receipts/карточек. Проверки обоих API
и ограничения приведены в [плане ЛР3](../weblab3plan.md). Swagger описывает только
v2. ЛР4 переносит MPA в `/legacy`;
SPA ЛР8 при отдельном запросе использует ту же актуальную спецификацию.

## Таблица «сценарий → шаг → operationId»

Нумерация повторяет все шаги [четырёх сценариев ЛР1](../README.md#пользовательские-сценарии).
Открытие формы, график, выбор значений и переход между экранами — интерфейсные
действия без отдельной API-операции. Внутренний reserve/trigger/проверка права
не являются дополнительными HTTP-запросами клиента.

<!-- scenario-map:start -->
| Сценарий | Шаг | Действие и интерфейсная часть | operationId |
| --- | --- | --- | --- |
| 1 | 1 | Открыть каталог; получить категории. Выбрать категорию — нет API-операции. | `listCategories` |
| 1 | 2 | Получить страницу товаров выбранной категории. | `listProducts` |
| 1 | 3 | Прочитать смартфон и историю. Построить график — нет API-операции. | `getProduct`, `listProductPriceHistory` |
| 1 | 4 | Добавить смартфон; создание единственного draft — внутренний эффект POST. | `createCartItem` |
| 1 | 5 | Вернуться в каталог, найти чехол, добавить его в тот же draft. Навигация — нет API-операции. | `listProducts`, `getProduct`, `createCartItem` |
| 1 | 6 | Прочитать корзину, установить quantity чехла=3. | `getCurrentCart`, `patchCartItem` |
| 1 | 7 | Получить адресную книгу; при отсутствии добавить адрес. Открытие формы — нет API-операции. | `listCurrentAddresses`, `createCurrentAddress` |
| 1 | 8 | Выбрать default-адрес и сохранить ID локально — нет API-операции. | — |
| 1 | 9 | POST checkout со своим draft/address и key; validate/reserve/price/split — внутренние эффекты. | `checkoutCart` |
| 1 | 10 | Прочитать созданные заказы и точные decimal RUB суммы; переход на экран — нет API-операции. | `listOrders`, `getOrder` |
| 1 | 11 | Для каждого заказа получить ссылку; страница Mock Bank/выбор оплаты — нет REST API-операции; HTTP callback и последующее чтение статуса. | `getOrderPaymentLink`, `processMockBankCallback`, `getOrder` |
| 1 | alt7 | Создать адрес перед checkout, когда список пуст. | `createCurrentAddress` |
| 1 | alt9 | Чужой адрес 403, отсутствующий 422; нет draft 404, empty/shortage 409; запрос не создаёт частичный reserve. | `checkoutCart` |
| 1 | alt11 | Decline/amount mismatch 422; deadline 410; worker отмены — нет API-операции; наблюдать cancelled через GET. | `processMockBankCallback`, `getOrder` |
| 2 | 1 | Общий каталог с seller_id своего профиля; свои товары получают полное представление. Навигация — нет API-операции. | `listProducts` |
| 2 | 2 | Открыть форму и заполнить поля — нет API-операции. | — |
| 2 | 3 | Прочитать категории; выбор category_ids локально — нет API-операции. | `listCategories` |
| 2 | 4 | Опубликовать товар вместе с category_ids; seller_id выводит сервер. | `createProduct` |
| 2 | 5 | Проверить появление в публичном каталоге. | `listProducts`, `getProduct` |
| 2 | 6 | GET своей полной карточки с ETag, PATCH price 5000→3500 и категории с If-Match. | `getProduct`, `patchProduct` |
| 2 | 7 | Запись price history — внутренний эффект PATCH; чтение результата. | `patchProduct`, `listProductPriceHistory` |
| 2 | 8 | Выбрать период отчёта — нет API-операции. | — |
| 2 | 9 | Прочитать собственную статистику [date_from,date_to). DB function — внутренний механизм. | `getSellerStatistics` |
| 2 | alt | Изменение чужого товара/чужая статистика 403; stock ниже reserve 409, stale ETag 412, нет If-Match 428; поля 422, query/dates 400. | `patchProduct`, `getSellerStatistics` |
| 3 | 1 | Получить свои delivered-заказы и детали выбранного. | `listOrders`, `getOrder` |
| 3 | 2 | Прочитать карточку товара из заказа. | `getProduct` |
| 3 | 3 | Проверить право на отзыв и открыть форму при can_review=true; POST повторит проверки. | `getProductReviewEligibility` |
| 3 | 4 | POST rating/comment в reviews товара; проверка delivered/уникальности — внутри POST. | `createProductReview` |
| 3 | 5 | Сохранение и rating trigger — тот же POST, не отдельный метод клиента. | `createProductReview` |
| 3 | 6 | Публично прочитать отзыв и карточку товара. | `listProductReviews`, `getProduct` |
| 3 | alt4 | Duplicate 409; найти свой отзыв по product_id и PATCH. Missing product 404, не delivered 403, rating вне 1–5 422, чужой review 403. | `createProductReview`, `listReviews`, `getReview`, `patchReview` |
| 4 | 1 | GET /orders даёт продавцу relevant own paid-заказы; прочитать детали. | `listOrders`, `getOrder` |
| 4 | 2 | Отметить отправку PATCH status=shipped; ответ перехода содержит shipped, не прежний paid/pending. | `patchOrderStatus` |
| 4 | 3 | Проверки/atomic stock+reserve — внутренние эффекты того же PATCH. | `patchOrderStatus` |
| 4 | 4 | Отметить доставку PATCH status=delivered, без дополнительного списания; ответ перехода содержит delivered. | `patchOrderStatus` |
| 4 | 5 | Buyer читает delivered и может перейти к сценарию 3; переход экрана — нет API-операции. | `getOrder` |
| 4 | alt | Buyer до shipped: PATCH cancelled, ответ cancelled; release reserve внутри операции. Чужой заказ 403, неправильный/повторный переход 409, сохранение 500 с rollback. | `patchOrderStatus`, `getOrder` |
<!-- scenario-map:end -->

Все шаги 1–11 / 1–9 / 1–6 / 1–5 сопоставлены. Административные функции,
профили, выход, удаления и аналитика не притворяются частью этих четырёх
сценариев: достаточность вне них проверяется по реестру ролей и F-5.

## Обоснование HTTP

- Ресурс — наблюдаемая клиентом сущность/проекция. Cart ≠ новая DB table;
  создание orders атомарно оформляет draft. Order items/category links не
  требуют независимого CRUD; ratings/history/reports управляются сервером.
- POST создаёт ресурсы и не идемпотентен по определению; GET безопасен;
  DELETE идемпотентен по эффекту. PATCH частичный, PUT заменял бы целое
  представление и здесь не нужен для полного CRUD.
- Merge Patch: `{"price":"3500.00"}` сохраняет stock/name; null очищает только
  optional fields и возвращается canonical null; category array заменяется целиком. Бизнес-инварианты не
  сводятся к JSON Schema: например, stock>=reserve и review после delivered.
- Checkout key — dedup, If-Match — условие актуальной версии: разные задачи.
  Повтор с тем же key возвращает старый результат, текущий status читается GET.
  Повтор ship отклоняется и не списывает повторно; callback 204 cancelled
  означает только acknowledgment, не успешную оплату.
- Коды: 200 body, 201 создано, 204 без body; 400 syntax/query, 401 auth,
  403 permission, 404 missing, 409 state/unique, 410 expired payment,
  412 stale ETag, 415 media, 422 fields, 428 требуется condition.
- Заголовки: Authorization/WWW-Authenticate; Content-Type/Accept;
  canonical Location на отдельное создание; сильный ETag представления/If-Match на Product;
  Vary Authorization и no-store для Product GET с выбором представления;
  Idempotency-Key только checkout; no-store на private/errors; Allow на 405.

## Воспроизводимые проверки

Prerequisites: Node >=24.18, npm >=10. Точные dev-зависимости —
[package.json](../tools/openapi/package.json) и lockfile: Redocly CLI 2.63.0,
Prism CLI 5.16.0, Ajv 8.20.0 + ajv-formats 3.0.1, yaml 2.9.1. Эти проверки контракта не запускают Go-сервер.
Поддержка: [OpenAPI 3.1 / JSON Schema](https://spec.openapis.org/oas/v3.1.0.html),
[Redocly CLI](https://redocly.com/docs/cli),
[Ajv2020](https://ajv.js.org/json-schema.html#draft-2020-12),
[Prism README](https://github.com/stoplightio/prism),
[статические примеры и Prefer](https://github.com/stoplightio/prism/blob/main/docs/guides/01-mocking.md).

```bash
make openapi-tools     # npm ci из lockfile, без lifecycle install scripts
make openapi-check     # lint + тесты проверочных скриптов + examples + coverage + smoke
# Отдельные проверки:
make openapi-lint
make openapi-examples
make openapi-coverage
make openapi-smoke     # сам запускает и завершает свой Prism на 127.0.0.1:4010
make openapi-mock      # ручной foreground-запуск; Ctrl-C для остановки
```

`make openapi-mock` оставляет ручной Prism работающим до Ctrl-C; запросы
отправляет пользователь из другого терминала, например:

```bash
curl -i http://127.0.0.1:4010/api/v2/products
```

`make openapi-smoke` запускает собственный Prism, выполняет HTTP-последовательность
с assertions и завершает его автоматически. Ручной mock сам по себе не
выполняет эти проверки.

Перед `openapi-smoke` ручной mock должен быть остановлен: занятый порт даёт
ошибку, скрипт не использует и не завершает чужой процесс. Сырые результаты
генерируются в игнорируемом `artifacts/weblab3/`: examples.json, coverage.json,
smoke.json, prism.log. JSON-отчёты содержат SHA-256 именно проверенного YAML.
Источник истины в Git — YAML/скрипты/этот документ, не локальные отчёты.

Lint проверяет структуру, refs, уникальность operationId, security, examples;
три no-invalid-*-examples включены как error. Ajv2020 независимо проверяет
все схемы и request/response/parameter/header/schema examples и defaults,
включая inline schemas каждого контейнера, без coercion,
с форматами и вложенными refs. ContentSchema base64 JSON проверяется отдельно,
поскольку стандартная JSON Schema рассматривает это как annotation.
Coverage проверяет все 31 основной шаг и альтернативы, operationId, F-1–F-6,
роли, версию путей и присутствие операций в реестре.

Проверочные скрипты используют JavaScript Number: малые demo ID проверяются,
но точность на всей границе int64 не доказана. Coverage проверяет обязательные
шаги, но не строгую структуру маркеров таблицы и запрет неизвестных шагов.
Это ограничения статического checker, а не runtime-гарантии.

Smoke проходит сценарий 1 (включая login-предусловие), CRUD товара,
role-dependent public/full examples, изменение адресной книги и чтение прежнего
снимка заказа, выбранные error examples и три результата PATCH статуса.
Проверяются request schemas, response
schemas/status/media type, ETag/Location/Cache-Control/WWW-Authenticate и точное
совпадение выбранного named example. ID/суммы/qty связываются между шагами.
Для PATCH status проверяется равенство результата запрошенному status независимо
от имени/формы $ref схемы OrderRead. Обработчики SIGINT/SIGTERM завершают
собственный Prism и записывают неуспешный отчёт при прерванном прогоне.
**Prism stateless:** paid/pending и ошибочные исходы выбираются через Prefer,
а не вычисляются из previous requests. Фильтрация каталога и соответствие
Location конкретному body ID также не доказываются: Prism отдельно сэмплирует
header/body, для второго cart item выдаёт общий header example первого товара.
Force 401/403/409/410/412/422/428 проверяет форму ответа, не причину отказа.
Public/full views и прежний address snapshot выбраны статически: это демонстрация
согласованности примеров, не проверка RBAC или независимого хранения адреса.
JWT placeholder — не аутентификация; mock не проверяет роли/DB/атомарность/TTL/
dedup/cache/failure behavior. Всё перечисленное проверяется на сервере в ЛР3.

### Что означает coverage

`openapi-coverage` — статическая проверка связности таблицы с OpenAPI,
не покрытие кода, не процент HTTP-проверок и не доказательство достаточности API.
`37 checked` означает 31 основной шаг и 6 альтернатив из таблицы;
Текущий контракт содержит `54 operations`; это число операций в YAML,
а не число операций, вызванных через mock. Историческое `50 operations`
в отчётах ЛР2 относится к принятой тогда версии до поправок ЛР3.
`sha256` связывает отчёт с конкретным содержимым YAML.

Ожидания вручную перенесены из принятых сценариев README в
[checkCoverage](../tools/openapi/check-contract.mjs): сценарий 1 — шаги 1–11,
2 — 1–9, 3 — 1–6, 4 — 1–5; альтернативы —
`1/alt7`, `1/alt9`, `1/alt11`, `2/alt`, `3/alt4`, `4/alt`.
При изменении требований этот список обновляется явно.

Дубликат — повтор пары «номер сценария / номер шага», не повтор operationId:

| Две строки таблицы | Дубликат шага? |
| --- | --- |
| Сценарий 1, шаг 9; ещё раз сценарий 1, шаг 9 | Да: обе имеют ключ `1/9`. |
| Сценарий 1, шаг 9; сценарий 2, шаг 9 | Нет: ключи `1/9` и `2/9` различны. |
| Шаги 4/2 и 4/4 используют `patchOrderStatus` | Нет: одна операция допустимо используется в разных шагах. |

Checker извлекает operationId из YAML и проверяет ссылки на них в Markdown.
Наличие имени каждой операции в документе проверяется простым поиском строки.
Неподходящая, но существующая операция может пройти эту проверку: смысл шага,
метод, поля и условия доступа дополнительно сопоставляются с требованиями
при семантическом ревью. Markdown не является самостоятельной спецификацией API.

### Где находятся тесты и HTTP-прогон

| Файл | Назначение | Запускает Prism? |
| --- | --- | --- |
| [check-contract.test.mjs](../tools/openapi/check-contract.test.mjs) | Негативные и регрессионные тесты schema/examples/coverage validator. | Нет. |
| [smoke.test.mjs](../tools/openapi/smoke.test.mjs) | Тесты самого HTTP-checker с искусственными Response. | Нет. |
| [smoke.mjs](../tools/openapi/smoke.mjs) | Многошаговый HTTP-прогон по mock. | Да, собственный процесс на 127.0.0.1:4010. |

Отдельный запуск тестов скриптов: `npm --prefix tools/openapi test`.
YAML содержит схемы/примеры, а последовательность запросов и assertions — JavaScript.
Smoke получает методы/пути по operationId, валидирует запросы, выбирает
статический ответ через Prefer, проверяет schema/status/media type/headers и
согласованность данных примеров между шагами. Сравнение выбранного example
с ответом Prism само по себе не является независимой проверкой правильности API.
Проверка shipped в заранее выбранном shipped example не доказывает переход
заказа: настоящий PATCH и последующий GET проверяются на сервере в ЛР3.

Примеры проверяются до HTTP-прогона через lint/Ajv; smoke дополнительно
демонстрирует использование контракта через HTTP. Фактические результаты,
независимое ревью и замечания dev-tool audit сохранены в
[журнале](../weblab2plan.md#7-ревью-и-коррекции-контракта) и [AI_REVIEW](../AI_REVIEW.md).
Использовать доверенный YAML, demo data и loopback; `--ignore-scripts` не
устраняет обнаруженные транзитивные уязвимости инструментов.

## Первичные источники семантики

- [HTTP / If-Match, RFC 9110](https://www.rfc-editor.org/rfc/rfc9110.html).
- [PATCH / atomicity, RFC 5789](https://www.rfc-editor.org/rfc/rfc5789.html).
- [Merge Patch / null / arrays, RFC 7396](https://www.rfc-editor.org/rfc/rfc7396.html).
- [Problem Details, RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html).
- [428 / caching, RFC 6585](https://www.rfc-editor.org/rfc/rfc6585.html).
- [Header Object / required, OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0.html#header-object).

Scope/retention/replay/errors Idempotency-Key — соглашение нашего API,
не ссылка на обязательный для всех серверов механизм.
