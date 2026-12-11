# Database

PostgreSQL is the primary data store. Migrations are managed by goose and live in `migrations/`.

## Local DSN

Default local DSN:

```text
postgres://postgres:postgres@localhost:5432/marketplace?sslmode=disable
```

Set it with:

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/marketplace?sslmode=disable'
```

## Migration Order

| File | Purpose |
| --- | --- |
| `001_create_tables.sql` | Core tables. |
| `002_create_indexes.sql` | Initial indexes. |
| `003_create_roles.sql` | PostgreSQL roles and grants. |
| `004_create_trigger.sql` | Product price history trigger. |
| `005_create_functions.sql` | Seller statistics function. |
| `006_orders_add_seller_id.sql` | `orders.seller_id`. |
| `007_product_and_seller_rating.sql` | Rating support. |
| `008_system_accounts.sql` | System accounts. |
| `009_add_reserved_quantity.sql` | Product reservation accounting. |
| `010_add_address_house.sql` | Address house/apartment fields. |
| `011_order_cart_item_invariants.sql` | One draft cart per buyer and one product row per order. |
| `012_drop_users_phone_unique.sql` | Allow multiple users to share a phone number. |
| `013_v2_product_revision.sql` | Product revision and its product/category triggers. |
| `014_v2_order_totals.sql` | Unbounded finite order totals with at most two fractional digits. |
| `015_v2_order_snapshot.sql` | Immutable checkout snapshot, payment policy, deadlines and order indexes. |
| `016_v2_checkout_receipts.sql` | Checkout receipts, immutability trigger, expiry index and grants. |
| `017_v2_phone.sql` | V2 phone length. |
| `018_read_only_role.sql` | Read-only replica role. |
| `019_authentication.sql` | Private `authentication` schema, lockout state and email-code digests. |
| `020_auth_policy_limits.sql` | Keep non-negative attempt counters while allowing the application to configure the threshold. |
| `021_auth_challenge_sent.sql` | Persist SMTP acceptance of each challenge; pre-existing challenges require a new code. |

Run:

```bash
goose -dir migrations postgres "$DATABASE_URL" up
```

## Tables

Core tables:

- `users`
- `sellers`
- `categories`
- `products`
- `product_categories`
- `addresses`
- `orders`
- `order_items`
- `reviews`
- `product_price_history`
- `checkout_receipts`

Keep `docs/db-schema.md` synchronized when schema changes.

## Important Constraints

- `users.email` is unique.
- `users.role` is one of `buyer`, `seller`, `admin`, `analyst`.
- `sellers.user_id` is unique.
- `categories.parent_id` is a self-reference.
- `products.price > 0`.
- `products.stock_quantity >= 0`.
- `products.reserved_quantity >= 0`.
- `products.reserved_quantity <= products.stock_quantity`.
- `orders.status` is one of `draft`, `pending`, `paid`, `shipped`, `delivered`, `cancelled`.
- `orders.address_id` is nullable for draft orders.
- `orders` has one draft cart per buyer via partial unique index on `user_id` where `status = 'draft'`.
- `order_items` has `UNIQUE(order_id, product_id)`.
- `reviews.rating` is between 1 and 5.
- `reviews` has `UNIQUE(user_id, product_id)`.

## Product Reservation

`products.stock_quantity` is total stock. `products.reserved_quantity` tracks stock reserved by pending/paid flow. The invariant `reserved_quantity <= stock_quantity` is enforced by the database and must also be respected by service logic.

## Price History Trigger

Migration `004_create_trigger.sql` creates `insert_price_change_info()` and trigger `catch_price_change`.

When `products.price` changes, the trigger inserts a row into `product_price_history`. Repository code may set:

```sql
SELECT set_config('app.current_user', $1, true)
```

so `changed_by` can record the application actor instead of only the database role.

## Seller Statistics Function

Migration `005_create_functions.sql` creates:

```sql
get_seller_statistics(seller_id, date_from, date_to)
```

It returns:

- `total_orders`
- `total_revenue`
- `avg_order_value`
- `top_product_name`

The function counts paid, shipped, and delivered orders in the requested date interval.

## PostgreSQL Roles

| Role | Intended rights |
| --- | --- |
| `marketplace_buyer` | Read catalog/categories; CRUD own buyer resources through app policy. |
| `marketplace_seller` | Manage own products and view own relevant order data through app policy. |
| `marketplace_admin` | Full administrative access. |
| `marketplace_analyst` | Read-only reporting access. |

Database grants are a safety layer. Application service code still enforces ownership and business policy.

## Repository Rules

- Use parameterized SQL only.
- Use pgx/pgxpool in repository code, not service code.
- Translate known database errors into service errors at repository boundaries.
- Use `pgerrcode.*`, not raw SQLSTATE strings.
- Keep DB row structs private to repository where possible.
- Test SQL, triggers, constraints, and role behavior against a real database.

## V2 persistence

WebLab#3 uses a fresh database migrated through `017_v2_phone.sql`; it does
not convert historical legacy orders into v2 snapshots. Only v2 serves these tables.
`orders.payment_policy` defaults to `legacy`; v2 checkout writes `v2`, an explicit
`checked_out_at`, a `payment_expires_at` and typed `snapshot_*` address columns.
The snapshot and deadline cannot be changed after checkout. The original
`address_id` foreign key still prevents deleting an address used by an order.
Legacy reads retain their live address and creation-time payment deadline.

`orders.total_amount` uses `NUMERIC` without a precision limit, constrained to
finite nonnegative values with at most two fractional digits. Product prices and
purchase prices remain `NUMERIC(12,2)`. Legacy repository writes explicitly cast
totals to `NUMERIC(12,2)`, preserving their previous overflow and rounding behavior.
Rolling migration 014 back also casts all totals to that old range and can fail
if v2 has already stored a larger amount.

A database trigger increments `products.revision` on every product update,
including stock, reserve and rating changes by either API. Product-category
insert/update/delete, including category deletion cascades, updates the affected
product revision. The v2 repository reads product fields, ordered category IDs
and revision in one statement. Conditional mutations compare revision in SQL.

`checkout_receipts` stores the normalized UUID key scoped to a buyer, normalized
cart/address payload, immutable JSON checkout result and completion/expiry times.
Expiry is exactly 24 hours after completion. Checkout writes the receipt in the
same transaction as orders and reservations. A nonblocking transaction advisory
lock protects the key; PostgreSQL remains authoritative when Redis is unavailable.
An expired receipt can be deleted and replaced under that guard. Historical rows
use creation time plus TTL, while new orders use persisted deadlines.

Migration 017 widens `users.phone` to `VARCHAR(30)` for the v2 contract. New receipt
tables receive explicit admin and analyst grants; migration 003's grants on
existing tables do not automatically cover newly created tables. Those grants
are part of migration 016, alongside the receipt table.

The unreleased combined migrations 013/014 were split by the student's request
on 2026-11-11. Databases with the previous Goose numbering must be recreated;
their version records cannot be treated as the new migration sequence. Migrations
001–012 are unchanged. This project uses fresh seed data for this transition.


## Физическая репликация WebLab#5

Студент согласовал PostgreSQL primary-replica с асинхронной потоковой
репликацией. Текущая версия PostgreSQL — 16.11, оба узла используют один
образ. [Compose-дополнение](../docker-compose.replication.yml) монтирует
[primary.conf](../config/postgres/primary.conf), который подключает базовую
конфигурацию PostgreSQL из PGDATA и переопределяет параметры репликации.
Docker Compose отвечает только за запуск и монтирование файлов.

- `db` (primary) принимает запись; `wal_level=replica`,
  `max_wal_senders=4`, `wal_keep_size=64MB`,
  `synchronous_standby_names` пуст.
- `db-replica` (hot standby) хранит отдельный том; первичная копия создаётся
  через `pg_basebackup -R -X stream`, WAL затем передаётся от primary.
  Пароль задаётся в `.env` и используется через файл passfile с правами
  0600 внутри тома. Файл не хранится в репозитории.
- `make configure-replication` на primary создаёт отдельного
  пользователя `marketplace_replicator` с LOGIN и REPLICATION,
  без суперпользовательских прав. Это инфраструктурная настройка, а не
  миграция прикладной схемы. HBA primary разрешает парольное подключение
  репликации этому пользователю; остальные подключения сохраняют
  парольную аутентификацию по сети.
- Повторный старт не выполняет новый base backup при наличии PG_VERSION
  и standby.signal. Незавершённый целевой каталог не перезаписывается.
  Здоровье standby проверяется по recovery и состоянию WAL receiver.

Primary подтверждает запись без ожидания применения WAL на standby;
поэтому чтение из реплики может отставать. `pg_stat_replication` на primary
показывает `state=streaming`, `sync_state=async`; на standby
`pg_is_in_recovery()` возвращает true, `transaction_read_only` — on.
Разницу между полученным и воспроизведённым WAL можно измерять через
`pg_wal_lsn_diff(pg_last_wal_receive_lsn(), pg_last_wal_replay_lsn())`.
Документация PostgreSQL:
[pg_basebackup](https://www.postgresql.org/docs/16/app-pgbasebackup.html),
[streaming replication](https://www.postgresql.org/docs/16/warm-standby.html).

Постоянный replication slot не вводится: для начального локального
эксперимента задано 64 МБ удерживаемого WAL. Достаточность при длительной
недоступности standby не проверена. Если standby отстал за доступный WAL,
потребуется согласованная повторная инициализация его тома; автоматически
данные не удаляются. Автоматическое продвижение standby и переключение
primary не предусмотрены. Остановить реплику можно командой
`docker compose ... stop db-replica`, не удаляя её том и не останавливая
primary. Команды запуска приведены в [README](../README.md#репликация-postgresql).

Проверка в изолированном проекте подтвердила initial copy, применение
последующих изменений, задержку при паузе replay, запрет записи и
догоняющую репликацию после перезапуска. Это не измерение задержки под
нагрузкой. В зеркале два читающих экземпляра используют standby, запись выполняется
на primary; см. [маршрутизацию зеркала](routing.md#weblab5-отдельное-зеркало).
