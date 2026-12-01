# Known Issues

Открытые баги, подтвержденные технические риски и отложенный технический долг документации.

## BUG-001 Payment TTL Starts From Draft Cart Creation

Status: open
Severity: medium
Area: v1/orders/payments
Found: 2026-05-13

Problem:
`PaymentService` считает дедлайн оплаты как `orders.created_at + payment.ttl`.
При single-seller checkout сервис переиспользует существующую draft cart row,
поэтому pending order наследует `created_at` корзины. Если корзина была создана
давно, окно оплаты может оказаться сильно меньше ожидаемого или уже истекшим.

Expected:
Окно оплаты должно начинаться от момента checkout или от отдельного момента
создания payment window, а не от создания draft cart.

Known Context:
- Multi-seller checkout создает новые pending orders, поэтому там `created_at`
  ближе к моменту checkout.
- Обновлять `created_at` при checkout нежелательно: поле начинает терять смысл
  времени создания записи.

Options:
- Добавить отдельное поле вроде `checked_out_at` или `payment_expires_at`.
- Всегда создавать новую pending order при checkout, даже для одного продавца.
- Обновлять `created_at` при checkout только как временный компромисс.

Decision:
В плане WebLab#2 студент выбрал окно от успешного checkout с явными read-only
`checked_out_at` и `payment_expires_at` в [контракте v2](../api/openapi.yaml).
В ЛР3 checkout v2 сохраняет эти поля и payment policy; callback и worker
используют persisted deadline v2. Legacy-заказы сохраняют прежний расчёт
от created_at, поэтому дефект v1 остаётся открытым. [Передача](openapi-spec.md).

## TD-001 ER Chen Missing Entity Relationships

Status: deferred by student, 2026-09-30
Severity: low
Area: docs/WebLab#1/diagrams

Problem:
ER-диаграмма Чена, опубликованная в README, не показывает связи
«пользователь — профиль продавца», «заказ — продавец», «заказ — адрес» и
«позиция заказа — товар». Эти связи присутствуют в текущей схеме DBML.

Artifacts:
- [Редактируемый источник ER Chen](../diagrams/src/ER_Chen.graphml).
- [Изображение в README](../diagrams/out/ER_Chen.png).
- [Схема DBML для сверки](../diagrams/src/schema.dbml).

Expected:
При последующем исправлении согласовать связи и их кратности с предметной
областью и схемой БД, затем обновить экспорт диаграммы.

Decision:
Студент явно отложил исправление. Наличие диаграммы не означает, что её
согласованность со схемой БД проверена и принята.

## TD-002 Checkout BPMN Stock Reservation

Status: deferred by student, 2026-09-30
Severity: low
Area: docs/WebLab#1/diagrams

Problem:
BPMN оформления показывает проверку наличия товара и переходы статусов,
но не отражает резервирование при checkout и освобождение резерва при
истечении срока оплаты. Эти действия определены в ADR-1 и жизненном цикле
заказа.

Artifacts:
- [Редактируемый источник BPMN](../diagrams/src/BPMN_Checkout.graphml).
- [Текущий экспорт](../diagrams/out/BPMN_Checkout.png).
- [ADR-1](ADR.md#adr-1-резервировать-товар-при-оформлении-заказа).
- [Жизненный цикл заказа](order-lifecycle.md).

Expected:
При последующем исправлении показать резервирование и освобождение резерва,
а также отсутствие частичного оформления при ошибке; сверить процесс с ADR-1
и текущим поведением checkout.

Decision:
Студент явно отложил исправление исходника и экспортов этой BPMN. Новую BPMN
оформлять отдельно; она не закрывает этот технический долг.

## BUG-002 Absolute Stock Update Can Override Seller's Stale Intent

Status: open
Severity: medium
Area: v1/products/orders
Found: 2026-05-13

Problem:
Legacy API v1 принимает `stock_quantity` как абсолютное значение без
проверки версии. В исходной форме продавца это приводило к следующему сценарию. Если
продавец открыл форму при `stock_quantity = 100`, решил уменьшить запас до `90`,
а пока форма была открыта заказ/отгрузка изменили остаток до `96`, отправка формы
запишет `90`. Это безопасно с точки зрения row lock и constraint
`reserved_quantity <= stock_quantity`, но может потерять намерение продавца
"уменьшить на 10" и фактически уменьшить только на 6 относительно свежего
состояния.

Expected:
Нужно явно выбрать бизнес-семантику редактирования склада:

- абсолютное "установить stock_quantity в N";
- относительное "увеличить/уменьшить stock_quantity на delta";
- optimistic concurrency: абсолютное значение принимается только если продавец
  редактировал актуальную версию товара.

Known Context:
- `ProductService.UpdateProduct` берет `FOR UPDATE` lock и проверяет, что новое
  значение не ниже `reserved_quantity`.
- `ProductRepo.UpdateProduct` сейчас делает `SET stock_quantity = $value`.
- Технической гонки записи без lock нет; проблема именно в stale form / lost
  intent.

Options:
- Добавить `version` или `updated_at` check в форму и API update.
- Перевести UI склада на delta operation для пополнения/списания.
- Оставить абсолютное значение, но явно показать продавцу предупреждение и
  свежий `reserved_quantity`/available stock.

Decision:
В плане WebLab#2 студент выбрал абсолютное значение с optimistic concurrency:
strong ETag и обязательный If-Match для всех Product PATCH/DELETE, 428 при
отсутствии условия и 412 при устаревшей версии или weak-only условии. Lists
сравниваются по strong comparison; `*` отклоняется с 400 отдельной политикой
конкретной версии, а не как некорректный HTTP-синтаксис. GET выбирает public/full
представление по правам с разными сильными ETag. [Контракт v2](../api/openapi.yaml)
реализован в ЛР3 с атомарным compare-and-mutate и revision, учитывающей записи
через v1. MPA передаёт ETag в v2 и отклоняет stale mutation. V1 не требует
If-Match, поэтому дефект остаётся открытым для v1. Результаты проверок —
в [плане ЛР3](../weblab3plan.md). [Передача](openapi-spec.md).

## BUG-003 Category Search Resets Product Creation Form Fields

Status: open
Severity: low
Area: web/products/categories
Found: 2026-05-13

Problem:
На форме создания продукта поиск категории обновляет HTML-страницу, и уже
заполненные поля (`name`, `description`, `price`, `stock_quantity` и другие)
сбрасываются.

Expected:
Поиск/фильтрация категорий не должен уничтожать введенные пользователем данные.

Options:
- Передавать текущие значения формы через query/form state при поиске категории.
- Делать поиск категорий отдельным endpoint/fragment without full form reset.
- Упростить UX: показывать категории без отдельной перезагрузки страницы.

Decision:
TBD.

## WebLab#3: состояние прежнего handoff

Обязательства handoff ЛР2 реализованы в ЛР3: checkout v2 сохраняет независимый
снимок адреса по [ADR-3](ADR.md#adr-3-фиксировать-снимок-адреса-при-оформлении-v2),
checked_out_at и payment_expires_at. Totals хранятся как NUMERIC без precision;
Price="9999999999.99" × Quantity=2147483647 = "21474836469978525163.53"
не ограничивается прежним NUMERIC(12,2). Новые пароли v2 используют печатный
ASCII длиной 8–72 байта; login/current_password совместимы с legacy bcrypt.
Это не исправляет известные дефекты v1. Проверки YAML/mock сами по себе
не доказывают runtime-корректность; фактические HTTP/PG/Redis проверки и
ограничения записаны в [плане ЛР3](../weblab3plan.md).

## TD-003 Simplify V2 Address Resource Paths

Status: deferred by student until after WebLab#3, 2026-11-11
Area: API/addresses

Текущий контракт и реализация используют `/api/v2/users/me/addresses`
и `/api/v2/users/me/addresses/{address_id}`. Студент отложил упрощение до
`/api/v2/addresses` и `/api/v2/addresses/{address_id}` до завершения ЛР3.
Это будущее изменение контракта и клиентов, а не дополнительный alias или
реализованный маршрут. При возвращении к задаче согласовать совместимость,
затем обновить YAML, сервер, общий HTTP-клиент и проверки ownership.

## TD-004 Make Search Filters Explicit

Status: open, implementation deferred
Found: 2026-11-11
Area: API/search

Пользователь отметил, что имя `search` не объясняет область поиска без чтения
описания. Сейчас users.search ищет подстроку в email или full_name,
categories.search — в name или description; products.name ищет только название.
Контракт и клиенты продолжают использовать эти параметры без изменений.

При возвращении к задаче определить явные фильтры email/full_name для
пользователей и name/description для категорий, правила сочетания фильтров,
подстроки и регистра, а также необходимость общей строки поиска. Это изменение
семантики контракта, а не механическое переименование search в одно из полей.
Сначала обновить YAML, затем сервер, клиенты, GUI/TUI и проверки.

## TD-005 Shorten Agent Guidance

Status: scheduled, mandatory immediately after WebLab#3
Priority: first task after WebLab#3, before starting another lab
Found: 2026-11-11
Area: agent guidance/documentation

На момент постановки задачи `AGENTS.md` содержал 877 строк. Постоянные правила,
история лабораторных и подробные инструкции смешаны в одном загружаемом файле;
это затрудняет поиск требований и увеличивает объём контекста агента.

Сразу после завершения согласованных работ ЛР3 сократить и структурировать
`AGENTS.md`: оставить общие обязательные правила и краткую навигацию, вынести
историю и подробности в соответствующие документы с явными условиями чтения.
Убрать повторы, сохранив требования, ограничения и решения пользователя;
согласовать ссылки и инструкции `.codex/agents/*.toml`.

Критерий завершения: корневой файл стал существенно короче, обязательные правила
не потеряны, для вынесенных инструкций указано, когда их читать, локальные ссылки
проверены. Это обязательная следующая задача после ЛР3, а не необязательная
уборка; сейчас реорганизация не начинается и в остаток ЛР3 не включается.

## TD-006 Extend Testing Coursework Coverage To API V2

Status: deferred
Found: 2026-12-01
Area: testing / CI

Ветка `benchmark` (`37c5a9b`) содержит E2E покупки через `/api/v1` и
интеграционные тесты прежних сервисов. Сохранять их как проверки совместимости
v1. При пробном объединении с WebLab#3 (`95fb158`) они прошли на отдельной БД
с миграциями 001–017; E2E прошёл в Docker-сети с API и Redis. Отдельный набор
v2 integration и HTTP runner ЛР3 также прошли.

После объединения расширить общий тестовый стенд и CI: явно включить v2
integration с выделенной БД и Redis, добавить v2 E2E и закрыть недостающие
критерии четырёх сценариев ЛР1 из аудита в `weblab3plan.md`. Сохранять прежние
ожидания v1. Проверки восстановления, очистки данных, отчётности и параллельных
запусков адаптировать к обеим версиям там, где они зависят от новых сущностей.
Полная адаптация пакета TAD к v2 не является условием перехода к WebLab#4.
