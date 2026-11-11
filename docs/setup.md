# Setup

## Prerequisites

- Go `1.25.0` or newer compatible toolchain (the module declares `go 1.25.0`).
- Docker and Docker Compose for local PostgreSQL and Redis.
- `goose` for database migrations.
- `mockgen` only when regenerating mocks.

## Local Services

Start PostgreSQL and Redis:

```bash
docker compose up -d
```

Default services:

| Service | Address | Credentials |
| --- | --- | --- |
| PostgreSQL | `localhost:5432` | `postgres` / `postgres`, database `marketplace` |
| Redis | `localhost:6379` | no password in local compose |

The Compose file currently uses PostgreSQL `16.11-alpine` and Redis
`8.6-alpine`. It starts dependencies only; the Go API/MPA process is started
separately below. WebLab#4's web-server/SPA routing stand is not configured yet.

Check containers:

```bash
docker compose ps
```

## Configuration

The API reads `config/config.yaml` by default:

```bash
go run ./cmd/api -config config/config.yaml
```

Important config values:

| Setting | Default | Override |
| --- | --- | --- |
| `server.addr` | `:8080` | edit config |
| `database.dsn` | local PostgreSQL DSN | `DATABASE_URL` |
| `auth.jwt_secret` | dev secret | `JWT_SECRET` |
| `auth.jwt_ttl` | `24h` | edit config |
| `payment.ttl` | `2m` | edit config |
| `payment.gateway_url` | `http://localhost:8080` | edit config |
| `logging.file` | `logs/marketplace.log` | edit config |

Do not commit real secrets. Use environment variables for local overrides:

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/marketplace?sslmode=disable'
export JWT_SECRET='local-dev-secret'
```

## Database Migrations

Run migrations with goose:

```bash
goose -dir migrations postgres "$DATABASE_URL" up
```

Check migration status:

```bash
goose -dir migrations postgres "$DATABASE_URL" status
```

Rollback the last migration only when you intentionally need to test a down migration:

```bash
goose -dir migrations postgres "$DATABASE_URL" down
```

## Seed Data

Запускайте seed после всех Goose-миграций в новой БД. Допускаются только
неизменённые системные аккаунты миграции 008. Команда создаёт весь набор одной
транзакцией; повторный запуск на наполненной БД завершается с кодом 1.
Автоматической очистки, `TRUNCATE` и перезаписи существующих данных нет.

```bash
go run ./cmd/seed -config config/config.yaml                 # demo по умолчанию
go run ./cmd/seed -config config/config.yaml -profile bulk    # массовый набор
```

`DATABASE_URL` переопределяет DSN из YAML. Оба профиля используют
`auth.bcrypt_cost` и `payment.ttl` из того же конфига, что и API.
Все новые учебные аккаунты имеют пароль `Seed123!` (печатный ASCII, 8 символов).
Для массовой генерации общий учебный пароль хешируется один раз с указанной
стоимостью; это публичные тестовые credentials, предназначенные для локального стенда.
Миграционные аккаунты и их хеши остаются без изменений.

| Роль | Demo email | Bulk email |
| --- | --- | --- |
| Покупатель | `b1@example.test`, `b2@example.test` | `b1@example.test` … `b1000@example.test` |
| Продавец | `s1@example.test`, `s2@example.test` | `s1@example.test` … `s1000@example.test` |
| Администратор | `a1@example.test` | `a1@example.test` … `a100@example.test` |
| Аналитик | `n1@example.test` | `n1@example.test` … `n100@example.test` |

| Сущности | Demo | Bulk |
| --- | ---: | ---: |
| Новые пользователи (плюс 2 системных из миграции 008) | 6 | 2200 |
| Продавцы | 2 | 1000 |
| Категории / связи с товарами | 3 / 6 | 1000 / 2000 |
| Товары | 6 | 2000 |
| Адреса | 4 | 2000 |
| Заказы / позиции | 10 / 12 | 15000 / 30000 |
| Draft / pending / paid / shipped / delivered / cancelled | 2 / 1 / 1 / 1 / 4 / 1 | 1000 / 2800 / 2800 / 2800 / 2800 / 2800 |
| Отзывы | 2 | 2800 |
| Изменения цены | 12 | 10000 |

Demo подходит для четырёх сценариев: `b1` имеет draft с `p1` продавца `s1`
и `p2` продавца `s2` для split checkout, live pending для оплаты и paid для
передачи в доставку. У `b2` есть отдельная корзина, адреса и shipped для завершения
доставки. Покупки delivered дают `b1` право впервые оценить `p3` и `p4`; отзывы
`b1` на `p1` и `b2` на `p2` уже существуют. Один delivered-заказ `b2` на `p5`
сохраняет legacy policy и `checked_out_at=null` для демонстрации `OrderRead`.
Остальные оформленные заказы имеют v2 policy, снимок собственного адреса,
время checkout и сохранённый deadline. Draft хранит нулевой `total_amount`;
API рассчитывает текущую сумму корзины из её позиций.

Имена имеют вид `b1`, `s1`, `p1`, `c1`; описания и комментарии пустые.
Непустые `city=c1`, `street=s1`, `house=1`, `zip_code=1` нужны для валидного v2
checkout; у каждого покупателя два собственных адреса и ровно один default.
Состав, связи, цены и количества воспроизводимы; даты сдвигаются относительно
момента запуска, bcrypt salt и числовые ID могут отличаться.

Суммы рассчитываются через decimal. Каждый оформленный заказ содержит товары
одного продавца; резерв равен сумме позиций pending и paid, а доступный остаток
каждого товара равен 100. История цены непрерывна и заканчивается текущей ценой;
все её записи предшествуют заказам. Отзывы созданы только для уникальных
пар buyer/product из delivered, рейтинги пересчитывают штатные DB-триггеры;
товары без отзывов сохраняют `rating=null`. Pending получают полный настроенный
TTL последним запросом перед commit, поэтому массовая генерация не расходует
время оплаты. Receipts и отозванные JWT seed не создаёт.

## Running The App

Start the API and web MPA:

```bash
go run ./cmd/api -config config/config.yaml
```

The same server mounts:

- Legacy JSON API: `/api/v1/...`.
- Canonical JSON API: `/api/v2/...`.
- Swagger UI and the original OpenAPI: `/swagger/`.
- Server-rendered MPA: `/`; static assets: `/static/...`.
- Demo Mock Bank: `/mock_bank/payment`.

The default origin is `http://localhost:8080`. Swagger Authorize accepts the
JWT returned by `POST /api/v2/tokens`. Its requests go to the current server,
not Prism. Local assets are committed; reproducible restoration commands are in
[tools/swagger/README.md](../tools/swagger/README.md).

`server.internal_url` optionally sets the MPA's fixed HTTP loopback origin;
otherwise it is derived from `server.addr`. It is never taken from request
Host headers. `payment.gateway_url` is the origin only, for example
`http://localhost:8080`; the gateway appends `/mock_bank/payment` itself.

Redis is required for protected v2 operations. `redis.enabled` controls the
legacy product cache, while v2 revocation/receipt/product adapters are wired
separately. Preserve the Redis volume for revocation; see [cache.md](cache.md).
For a fresh lab dataset, use a new database rather than trying to reconstruct
historical checkout snapshots. Existing v1 defects remain intentionally intact.

## Tech UI

Start the server first, then the standalone HTTP client:

```bash
go run ./cmd/techui -config config/client.yaml
```

The client configuration contains `base_url` and `timeout`. Override the origin
without changing its file:

```bash
MARKETPLACE_API_URL=http://127.0.0.1:8080 go run ./cmd/techui -config config/client.yaml
```

TUI needs neither `DATABASE_URL` nor `JWT_SECRET`, opens no PostgreSQL/Redis
connections and starts no background worker. Both TUI and MPA call v2 while
legacy API requests remain available in the same process.

## Logs

Default logging writes JSON logs to `logs/marketplace.log` and mirrors to stdout. Change `logging.format`, `logging.file`, and `logging.console` in `config/config.yaml` for local debugging.
