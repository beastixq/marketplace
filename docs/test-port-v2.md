# Перенос тестов с v1 на v2 — 2026-12-01

До удаления v1 лабораторная WebLab#3 была реализована и проверена на обеих
версиях. История до такой уборки сохранена в `3546ef1`; исходные TAD-тесты и
микробенчмарк — в `37c5a9b`. Новый runtime обслуживает только `/api/v2`.
По решению студента независимые агенты gpt-6.2-sol/high переносили тесты;
production и тестовые изменения рассмотрены независимым reviewer.

## Результаты переноса

- Сервис: 35 новых top-level unit tests и 7 integration suites, все 13 старых
  TAD integration cases сопоставлены с актуальным поведением. В отдельном
  package-прогоне service/v2: 82,1 % операторов unit, 89,1 % вместе с integration.
- Repository: 42 новых leaf unit cases и 26 integration cases; вместе с
  сохранившимися проверками 148 unit и 174 tagged leaf cases.
- E2E: покупка, checkout, оплата, отправка, доставка и отзыв через v2;
  requests и curl, парные HTTP-проверки, очистка receipt и точных Redis-ключей,
  защита от удаления чужих связей, recovery checkpoint и отчётность сохранены.
- Фактические Go unit/race и PG/Redis tests на выделенных БД прошли. Реальные E2E
  requests/curl и guard очистки прошли; после них остались только два bootstrap
  аккаунта и исходная категория. 66 Python infrastructure tests прошли в порте.

Число leaf cases старого и нового кода не равно числу проверенных бизнес-правил:
прежние мелкие методы хранения объединены в атомарные v2 операции. Не заявляется
тождество покрытия удалённых методов, SQL shapes или старых намеренных дефектов.

## Карта legacy unit → v2

| Источник в `11e18d0:internal/service` | Эквивалент и уточнения |
| --- | --- |
| `address_service_test.go`: list, create, update, delete | `TestCurrentAddresses`: scoped list, empty, ошибка чтения/записи, создание, чужой покупатель и роль, PATCH с явным false, delete; адресные ограничения на PG в `TestV2ResourceOwnershipPersistence_Integration`. |
| `auth_service_test.go`: register, login, logout, validate | `TestRegisterUser`, `TestIssueToken`, `TestRevokeCurrentToken`, `TestAuthenticate`: хэш без утечки, конфликт, отказ БД, неверный пароль, deactivated/not found, неверная подпись/формат, точная граница срока, revoked, сбой Redis (`TestDomain_RevocationFailureDeniesBeforeProfileRead`), срок записи JTI, чтение актуальной роли. |
| `user_service_test.go`: read by ID/email, list, create/update/password/delete | `TestUserReads`, `TestRegisterUser`, `TestIssueToken`, `TestAuthenticate`, `TestPatchAndDeleteUser`, `TestChangeCurrentPassword`: фильтры и доступ, скрытие хэша, запись под lock, полное/частичное обновление и недопустимый пустой PATCH, смена пароля в транзакции. `TestDomain_…` покрывают null phone, запрет менять роль владельцу, legacy Unicode current password. `TestPersistence_ProfileAndPasswordDoNotLoseUpdates_Integration` и `TestPersistence_ProfilePatchDoesNotRestoreDemotedRole_Integration` проверяют конкурентные записи. |
| `category_service_test.go`: list/get/create/update/delete | `TestCategoryReads`, `TestCategoryWrites`: пустой/непустой список, фильтры, lookup и write errors, конфликт, роль администратора, nullable patch; отсутствующий parent — `TestDomain_MissingCommandReferencesAreValidation`. |
| `seller_service_test.go`: get by ID/owner, create/update/delete, stats | `TestSellerReads`, `TestCreateSellerProfile`, `TestSellerMutations`, `TestSellerStatistics`: read/write/not found, разрешения своего продавца и admin, чужой продавец, валидация диапазона, округление; статистика также на PG в `TestV2ReportAggregates_Integration`. |
| `product_service_test.go`: get/replace categories, list/get, history, reviews, create/update/delete | `TestProductReads`, `TestProductHistoryAndReviews`, `TestCreateProduct`, `TestManagedProductMutations`. Категории теперь часть агрегата и CAS PATCH. Проверяются связь с продавцом, публичные/managed ETag, скрытые удалённые товары, справочники, чужой товар, ошибки чтения/записи, устаревшая ревизия. Existing PG/Redis tests: CAS, authoritative revision, cache/visibility. |
| `review_service_test.go`: eligibility, get/create/update/delete | `TestProductReviewEligibility`, `TestCreateProductReview`, `TestReviewReadAndOwnedMutations`: только доставленная покупка, все роли, дубликат и гонка вставки, удалённый товар, чужой отзыв, ошибки чтения/записи, очистка nullable comment. Guest/wrong role дают явный Unauthorized/Forbidden по v2. |
| `backoffice_service_test.go`: admin orders and three reports | `TestListOrdersScopes`, `TestPlatformReport`, `TestDatedReports`: admin/analyst/buyer scopes, период, даты, пагинация и ошибки. Недопустимый URL `status` валидируется на HTTP-границе по enum OpenAPI, а не сервисным методом. |
| `order_service_test.go`: reads and cart | `TestListOrdersScopes`, `TestGetOrderWithItems`, `TestGetCurrentCart`, `TestWriteCartItem`, `TestDeleteCartItem`: список scoped по владельцу, агрегат заказ+позиции, отказ от чтения черновика как заказа, корзина/позиции без дубликатов, новый/существующий draft, lock, проверка доступного остатка, propagation ошибок. |
| `order_service_test.go`: checkout | `TestCheckoutCartRejectsInvalidState` (cart missing/stale/empty, foreign/missing address, product/stock, ошибки). PG: `TestV2PendingOrderLifecycle_Integration` (один продавец, cart ID, снимок и запас), `TestV2ConcurrentCheckoutLastUnit_Integration` (две транзакции достигли точки блокировки до чтения, один успех), `TestPersistence_CheckoutGuardReplayAndRetention_Integration`, `TestPersistence_CheckoutRollbackAndLostResponse_Integration`, `TestPersistence_MultiSellerCheckoutAtomicSplit_Integration`. |
| `order_service_test.go`: cancel/ship/deliver/expire; `order_state_test.go` | `TestOrderStatusTransitionPolicy`, `TestOrderStatusTransitionFailures`, `TestExpireOrders`: матрица доступных переходов v2, владельцы/роли, ошибки lock/write, точный инвентарный эффект и порядок product ID, повторная проверка deadline/status, продолжение после отказа и контекст отдельных ошибок. PG: `TestV2PendingOrderLifecycle_Integration`, `TestPersistence_PaymentExpiryRaceAndStockOnce_Integration`, `TestPersistence_ConcurrentShippingConsumesStockOnce_Integration`. |
| `payment_service_test.go` и `TestOrderService_PayOrder` | `TestOrderPaymentLink`, `TestProcessMockBankCallback`, `TestV2PaymentCallbackPersistsOnlyAcceptedResult_Integration`: сумма, callback token, роль/владелец ссылки, rejected/late/mismatch, idempotent paid/cancelled, unsupported status и невозможность успешного платежа после ошибок. Реальные гонки на PostgreSQL — `TestPersistence_PaymentExpiryRaceAndStockOnce_Integration`. |
| `order_expiration_worker_test.go` | `TestExpirationWorker`: ticks, stop on cancellation, no initial call on already cancelled context, error logged and no error logs on success. `TestExpireOrders` проверяет, что joined errors сохраняют order ID и обе причины. |
| `actor_test.go` | Общий тип Actor и его тест остаются под управлением координатора; реализации v1 не нужны. |

## Карта TAD service integration → v2

| Тест в `37c5a9b` | Где проверено |
| --- | --- |
| `TestAddressService_CreateAddress_Integration` | `TestV2ResourceOwnershipPersistence_Integration/address_ownership_and_role` |
| `TestAuthService_Register_Integration` | `TestV2AccountAuthPersistence_Integration` + существующий Redis `TestPersistence_RedisRevocationAndLiveRole_Integration` |
| `TestBackofficeService_GetPlatformStats_Integration` | `TestV2ReportAggregates_Integration`, включая delta платформы и category aggregate, paid filter и границы analyst/buyer |
| `TestCategoryService_CreateCategory_Integration` | `TestV2ResourceOwnershipPersistence_Integration/category_persisted_and_buyer_blocked` |
| `TestOrderService_Checkout_Integration` | `TestV2PendingOrderLifecycle_Integration`, `TestPersistence_CheckoutRollbackAndLostResponse_Integration`, `TestPersistence_MultiSellerCheckoutAtomicSplit_Integration`; внешняя ошибка записи receipt откатывает обе резервации, не только отвергает заранее |
| `TestOrderService_Lifecycle_Integration` | `TestV2PendingOrderLifecycle_Integration`: cancel pending/paid, expire, paid→shipped→delivered, inventory и rejected late cancel |
| `TestOrderService_ConcurrentCheckout_Integration` | `TestV2ConcurrentCheckoutLastUnit_Integration`: разные buyers/keys, overlapping lock boundary, один отказ без потери черновика |
| `TestPaymentService_ProcessOrderPayment_Integration` | `TestV2PaymentCallbackPersistsOnlyAcceptedResult_Integration`: повтор, mismatch, decline, expiry с состоянием и stock/reserve после каждого сценария |
| `TestProductService_UpdateProduct_Integration` | `TestV2ProductUpdateHistoryAndRollback_Integration`: цена, категории и price-history; настоящий FK failure после записи цены откатывает агрегат, историю и ревизию; stock < reserved |
| `TestReviewService_CreateReview_Integration` | `TestV2PendingOrderLifecycle_Integration/deliver`: pending, paid и shipped без права, доставленный чужой заказ без права, отзыв своего покупателя и запрет дубликата |
| `TestSellerService_GetSellerStats_Integration` | `TestV2ReportAggregates_Integration`: count, revenue, avg, top product в диапазоне |
| `TestSellerService_CreateSeller_Integration` | `TestV2ResourceOwnershipPersistence_Integration/seller_ownership_and_role` |
| `TestUserService_CreateUser_Integration` | Регистрация и committed read из PostgreSQL в `TestV2AccountAuthPersistence_Integration`; отдельный stand-recovery checkpoint с `TEST_FAULT_GATE=integration` принадлежит интеграции Testing, не дублирован в service suite. |

## Границы сервисного переноса

- У v2 нет прямой оплаты по запросу покупателя, отдельных вызовов чтения
  account-by-email и order items, второго запроса после регистрации или
  поиска email перед вставкой. Значимое поведение проверяется через
  составное чтение, логин и mock-bank callback; подтверждается реальный
  конфликт уникальности при вставке. Старые сигнатуры не воссозданы.
- Выбор «последнего» черновика из нескольких и поиск draft среди всех заказов
  были реализацией v1, а не инвариантом. v2 опирается на единственный
  черновик, проверяет его ID и не раскрывает его через чтение заказов.
- `GetProductCategories` и `ReplaceProductCategories` как отдельные
  сервисные действия и fallback для репозитория без category support
  отсутствуют. Товар без категорий не создаётся обычной командой v2.
  Чтение состава категорий и атомарная замена остались.
- Репозиторный v2 порт агрегирует атомарное завершение checkout и переход
  заказа. Прежние mock-ошибки по отдельным вызовам `CreateOrderItem`,
  `DeleteCart`, `ChangeStockAndReserved`, `GetOrderItemsByOrderID`
  не выделены как сервисные этапы; покрыты отказ атомарной операции,
  неприменение изменений и отсутствие частичного успешного результата.
- Worker v2 не имеет legacy полей журнала `stage`, `product_id`,
  `quantity`, `reserved_quantity`; ошибка одного order ID по-прежнему
  не прерывает обработку остальных, join содержит причины/ID.
  Функция, возвращавшая копию списка статусов, удалена; проверяется политика
  вызовами настоящих use cases.
- Прямой вызов `ListOrders` с непредусмотренным статусом не имеет
  прежней сервисной валидации. По HTTP поле валидируется `validateRequest`
  до вызова service (OpenAPI enum). Отдельно этот URL в service suite
  не вызывался; production-код не корректировался.
- Expiry по-прежнему сканирует просроченные заказы всей БД. Для интеграции
  использована выделенная БД `service_port`, не общая или рабочая.

## Карта покрытия repository

| Старый набор | Перенесённый или уже существующий эквивалент |
| --- | --- |
| `UserRepo`: get by ID/email; list; create/update/delete; смена пароля; ошибки чтения/записи | `TestV2Repository_UserPersistence_Integration`: возврат полей, поиск email, фильтры роли и нечувствительного к регистру поиска, конфликт email на создании и замене, сохранение имени/хеша/телефона, мягкое удаление и недоступность через чтение и листинг. `TestV2Repository_ResourceWrites/user` и `Deletes/user` проверяют ошибки записи, нулевой результат и отсутствующую строку; существующие `TestV2Read_GetUser`, `PublicLists` и `PublicSingleErrors` оставляют ошибки получения/чтения. Раздельная смена пароля вместо v1 DAL-метода проверяется существующими `TestPersistence_ProfileAndPasswordDoNotLoseUpdates_Integration` и `…ProfilePatchDoesNotRestoreDemotedRole_Integration` в service/v2; не запускались в моём repository-прогоне. |
| `AddressRepo`: create/get/owner list/update/delete; not found и сбои | `TestV2Repository_AddressPersistence_Integration`: новый адрес, отсутствующий владелец, поля улицы/дома/индекса/default, изоляция владельца, обе страницы и `HasMore`, удаление и попытка обновления отсутствующей строки. `ResourceWrites/address`, `Deletes/address` и существующие ошибки публичных чтений. |
| `CategoryRepo`: create/get/list/update/delete; дубликат; размер и offset страницы | `TestV2Repository_CategoryPersistence_Integration`: создание с родителем и ограничение уникальности имени, поиск корней, первые две страницы дочерних категорий и пустая следующая, изменение имени и снятие родителя, удаление и недоступность. `ResourceWrites/category`, `Deletes/category`, существующие ошибки публичных чтений. |
| `SellerRepo`: create/get by ID/owner/update/delete; stats; ошибки | `TestV2Repository_SellerPersistence_Integration`: запись/чтение, запрет второго профиля владельца, обновление, поиск обоими способами, удаление. `ResourceWrites/seller`, `Deletes/seller` и существующие ошибки чтений. `…SellerStatistics_Integration`: только продажи нужного продавца, даты [from, to), оплаченные статусы, количество разных заказов, выручка по цене покупки, среднее, топ по штукам, пустой период. |
| `ProductRepo`: get/list/create/update/delete; price history и категории; stock/reserved и блокировка | `TestV2Repository_ProductPersistence_Integration`: поля товара, дедупликация и атомарная замена категорий, некорректная категория откатывает изменения товара и истории, очистка категорий, триггер цены с actor, граница периода истории, запрет stock ниже reserved, CAS и мягкое удаление. `…ListProducts_Integration`: продавец, категория, поиск, цена, сортировка, видимость удалённого, две страницы. `…LockProducts_Integration`: ошибка без транзакции, сортировка и реальный PostgreSQL row lock. `…TransitionOrder_Integration` проверяет изменение stock/reserve и откат при устаревшем статусе. Остались `TestV2Read` и `TestV2Read_TransactionResult` для ошибок чтения, наполнения, завершения транзакции. |
| `ReviewRepo`: create/get/list/update/delete; duplicate и delivered-only purchase | `TestV2Repository_ReviewPersistence_Integration`: поля и имя автора, специфический конфликт второго отзыва, изменение и удаление, выдача по товару/автору в свежем порядке, `HasMore`, отсутствующая строка. `…HasDeliveredPurchase_Integration`: все статусы заказа; положителен только delivered соответствующих покупателя и товара. Unit `…HasDeliveredPurchase` проверяет пограничную ошибку БД; `Deletes/review` и существующие тесты чтения/завершения транзакции сохранены. |
| `OrderRepo`: lookup, buyer/seller list, create/update/status/delete, expiry, cart lock; TAD `GetAdminOrders` | `TestV2Repository_ListOrders_Integration`: buyer/seller/admin, статус, порядок и страницы, draft скрыт, точное чтение суммы и строк заказа. `…CartItems_Integration`: идемпотентный draft и его изменение; `…GetCart_Integration`: нужен tx и реально сериализуется locked read даже без существующей корзины. `…TransitionOrder_Integration`: блокировка PostgreSQL, успешный переход и rollback stock/reserve при устаревшем статусе. `…ListExpiredOrders_Integration`: граница обоих сохранённых типов заказов, только pending. Реальные checkout, split, снимок адреса, race expiry/оплата и отгрузка дополнительно покрыты существующими `TestPersistence_*` в service/v2; не запускались в моём repository-прогоне. |
| `OrderItemRepo`: CRUD и условные update/delete | `TestV2Repository_CartItems_Integration`: create/update/delete через (cart ID, product ID), дубликат отвергается, нет результата для отсутствующего товара/удалённой позиции, цена cart берётся актуальная. `…ListOrders_Integration` проверяет гидратацию строки с ценой покупки; `Deletes/cart item` проверяет zero affected и сбой; `TestV2Read_Hydration` проверяет ошибки гидратации. |
| `BackofficeRepo`: platform stats, order dynamics, category sales; TAD `GetOrderDynamics` | `…PlatformReport_Integration`: реальные totals, агрегаты ролей/статусов, верхние товары, draft/удалённые из totals исключены. `…OrderDynamics_Integration`: day/week/month, UTC-границы, исключение draft, только оплаченный доход, размер/offset страниц. `…CategorySales_Integration`: реальные суммы и единицы, distinct orders, оплаченные статусы, правая граница даты и страницы. Существующие `TestV2Read_PlatformReport` и `PublicLists` оставляют ошибки запросов. |
| `PgxTxManager` и TAD вложенный commit/rollback с PostgreSQL | Общий `TestPgxTxManager_WithTransaction` сохранён: начало, commit/rollback, ошибки, повторное использование tx. `TestV2Repository_WithinTx_Integration` переносит TAD: вложенная запись видна внешней транзакции, реально сохраняется после commit, пропадает после rollback при выходе с ошибкой. |

## Границы переноса repository

- Нет самостоятельного CRUD для завершённого заказа и строк по внутренним идентификаторам: v2 работает с агрегатом корзины/заказа, проводит checkout и переходы; каскадные удаления/чистки старых draft покрываются сценарием v2 checkout, а не несуществующим CRUD-методом.
- Нет отдельного repository-метода «обновить только пароль», «заменить категории», «изменить stock/reserve» или legacy-патча с пустым payload. Поведенческие эквиваленты покрыты на соответствующей границе (full save/CAS, checkout/transition, service patch/locking). `SetCartItem` принимает заблокированную текущую корзину от сервисного потока; старый самостоятельный SQL guard «обновить строку только если draft» не является обещанием этой функции.
- Не закреплены детали старого SQL (строки запросов целиком, неиспользуемые v1 partial-updates, формы `RETURNING`, pgx-ошибки и устаревшие sentinel errors, запись пользователя-интерфейса в price history, единственный устаревший expiration cutoff). Проверены актуальные ошибки v2, итоговые строки и настоящие ограничения/блокировки PostgreSQL.
- Не все прежние ошибки отдельных команд транзакции воспроизведены по месту: сохранены общие транзакционные ошибки, критический rollback на реальном конфликте категории, отказ при устаревшем статусе и покрытие значений/ошибок при завершении транзакции. Не заявляется тождество строк или процент покрытия старых удалённых реализаций.


## Тестовый стенд

Обычный `make test-integration` автоматически создаёт отдельные PostgreSQL и
Redis, применяет миграции, запускает тесты и восстанавливает/очищает окружение.
Переиспользование общего owned stand предусмотрено только существующим сценарием
acceptance с проверкой записи владения и эксклюзивной блокировкой. Никакой ручной
регистрации стенда не требуется. Основная БД приложения не используется.

### Проверка объединённой версии

`make test-integration` на собственном временном Compose-проекте завершился
с кодом 0: 62 записи тестов, integration passed, recovery restored=true;
после прогона удалены его контейнеры, сеть и тома PostgreSQL/Redis. Первый
запуск не скачал Go-модули из-за TLS handshake timeout, повтор прошёл с
локальным кешем модулей. PostgreSQL и Redis на основном стенде не менялись.

API Dockerfile включает `api/` в образ и расчёт хеша, Compose сохраняет имя
основного WebLab volume `db-data` и AOF Redis. Полная сборка Dockerfile в
локальном окружении не завершилась из-за TLS timeout при обращении к Docker
Hub за базовыми образами. На отдельной Docker-сети проверен фактически
собранный CGO_ENABLED=0 API binary с конфигурацией контейнера, включая E2E
requests/curl, guard очистки и отсутствие оставшихся строк тестового заказа.

Unit-отчёт, statement coverage (74,3 % суммарно для service/repository) и
branch coverage проверены. Gobco 1.3.4 не находит импорт тестируемого пакета,
если его alias отличается от имени пакета. Убран alias `svc` у импорта
`service/v2` в его внешних тестах; содержание проверок не менялось.
Повторная генерация отчёта ветвей прошла: service/actor — 0/2,
service/v2 — 417/540, repository — 155/302. Исторический сбой CGO
(BUG-008) в этом прогоне не воспроизведён.
