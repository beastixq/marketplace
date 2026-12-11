# Setup

## Prerequisites

- Go `1.25.0` or newer compatible toolchain (the module declares `go 1.25.0`).
- Docker and Docker Compose for local PostgreSQL and Redis.
- `goose` for database migrations.
- `mockgen` only when regenerating mocks.

## Local Services

The persistent stand is defined by the root `docker-compose.yml`: API, PostgreSQL
and Redis. Its configuration is `config/docker.yaml`; PostgreSQL uses the named
volume `marketplace_db-data`, preserving the WebLab dataset. The existing TAD
volume `marketplace_postgres-data` is retained separately and not migrated or deleted.

The root `Dockerfile` packages the API and embedded MPA. The container runs as
UID/GID `10001:10001`, reads `config/docker.yaml` from the read-only mount at
`/etc/marketplace/config.yaml` and logs to stdout. Compose uses
`marketplace-api:local` by default. `API_IMAGE` selects a different image tag.

For the first deployment:

```bash
docker compose build api
docker compose up -d --wait db cache
DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/marketplace?sslmode=disable' make migrate
docker compose up -d
```

Subsequent starts use `docker compose up -d`. After code changes, use
`docker compose up -d --build api`; after adding migrations, repeat `make migrate`.
`docker compose down` retains data; `down -v` deletes this stand's data volume.

Test commands also need host Python 3 and `make`, plus Goose CLI in `PATH` for
isolated provisioning. Docker/Compose 2.24.4+ is supported. Goose 3.26.0 is verified locally and pinned
in CI; binaries are available in the [official release](https://github.com/pressly/goose/releases/tag/v3.26.0).
Go, pytest, Allure and traffic tools live inside the runner. Migrations run on
the host, without a migration container. Use `make test-stand-up`; see
[testing stand](testing.md#container-test-stand).
Source-based application startup remains available below.
`make test-integration` creates and cleans up a temporary PostgreSQL/Redis stand.
`make test-e2e` uses the existing API stand; `make test-e2e-isolated` creates its
own. `test-stand-up` explicitly starts the persistent stand. No manual stand
registration is required.
Integration and E2E commands show test output and save raw results/logs without
generating Allure HTML. Add `-report` to generate it, e.g. `test-integration-report`
or `test-e2e-isolated-report`. Full `test-all` runs, including CI, retain reports.
Integration always defaults to isolation because tests may alter global state in their test database. GitHub uses hosted
runners, not a runner installed on the student's computer. The public static
Allure and Actions artifact access are described in [testing](testing.md#ci-and-bug-handoff).

For a host-side Go process, start dependencies only (and stop any existing API
container before taking its port):

```bash
docker compose up -d db cache
```

Default services:

| Service | Address | Credentials |
| --- | --- | --- |
| PostgreSQL | `localhost:5432` | `postgres` / `postgres`, database `marketplace` |
| Redis | `localhost:6379` | no password in local compose |

The Compose file uses PostgreSQL `16.11-alpine`, Redis `8.6-alpine` and the root
API Dockerfile. UI/API is at `http://localhost:8080`. The host Go commands below
are an alternative to the API container, using the same port.

Check containers:

```bash
docker compose ps
```

## Configuration

For the container test stand, the root `Dockerfile` now builds a separate API
image with the server binary and embedded UI. The test-tool image stays in
`tests/Dockerfile`. API mounts only a read-only configuration file and runs as
UID/GID `10001:10001`; its logs are available through `docker logs`. Build tags,
the persistent runtime directory and the explicit upgrade command are described
in [testing](testing.md#container-test-stand). The source-based startup below
remains available independently of that stand.

The persistent testing containers are `marketplace-api` (UI/API on
`http://localhost:8080`), `marketplace-db` (PostgreSQL on `127.0.0.1:5432`) and
`marketplace-cache` (Redis on `127.0.0.1:6379`). Port 6379 must be free for this persistent Compose stand. Existing API operations
are ordinary Docker commands: `docker start marketplace-api`,
`docker stop marketplace-api`, `docker logs -f marketplace-api`.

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
| `auth.email_required` | `false` | `AUTH_EMAIL_REQUIRED` |
| `auth.max_attempts` | `5` | edit config |
| `auth.lock_duration` | `15m` | edit config |
| `auth.code_ttl` | `5m` | edit config |
| `auth.resend_interval` | `1m` | edit config |
| `auth.smtp_addr` | unset | `AUTH_SMTP_ADDR` |
| `auth.smtp_from` | unset | `AUTH_SMTP_FROM` |
| `auth.smtp_timeout` | `5s` | edit config |
| `payment.ttl` | `2m` | edit config |
| `payment.gateway_url` | `http://localhost:8080` | edit config |
| `logging.file` | `logs/marketplace.log` | edit config |

Do not commit real secrets. Use environment variables for local overrides:

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/marketplace?sslmode=disable'
export JWT_SECRET='local-dev-secret'
```

## Database Migrations

Run migrations with the installed Goose CLI. `make migrate` requires an explicit
`DATABASE_URL`; it does not start PostgreSQL or run tests:

```bash
make migrate
```

For the testing stand prepared with `make test-stand-up`, use its forwarded port:

```bash
DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/marketplace?sslmode=disable' make migrate
```

The old WebLab container `marketplace-db-1` is stopped; its named data volume is
retained. Port 5432 now belongs to the testing stand. Initial
deployment applies migrations explicitly through the same target; repeating
it applies only pending versions. `test-stand-up` itself only starts Compose services. The test server and runner still connect to
`db:5432` inside Docker. `MIGRATIONS_DIR` defaults to `migrations`, and `GOOSE`
can specify the CLI executable. These overrides do not change the database DSN.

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

- Canonical JSON API: `/api/v2/...`.
- Swagger UI and the original OpenAPI: `/swagger/`.
- Server-rendered MPA: `/`; static assets: `/static/...`.
- Demo Mock Bank: `/mock_bank/payment`.

The default origin is `http://localhost:8080`. Swagger Authorize accepts the
JWT returned by `POST /api/v2/tokens` or email confirmation at
`POST /api/v2/tokens/confirmations`. Its requests go to the current server,
not Prism. Local assets are committed; reproducible restoration commands are in
[tools/swagger/README.md](../tools/swagger/README.md).

`server.internal_url` optionally sets the MPA's fixed HTTP loopback origin;
otherwise it is derived from `server.addr`. It is never taken from request
Host headers. `payment.gateway_url` is the origin only, for example
`http://localhost:8080`; the gateway appends `/mock_bank/payment` itself.

Redis is required for authentication; the server checks connectivity at startup. Preserve the Redis volume for revocation; see [cache.md](cache.md).
Password and email-code failures are counted in PostgreSQL. By default, five
consecutive failures block new sign-ins for 15 minutes; existing sessions remain valid.
Configure the attempt limit, lock duration, code lifetime, resend interval and SMTP
timeout in the `auth` section. The interval between sends must not exceed the code
lifetime. All API instances sharing the database must use the same policy.
Successful sign-in or email recovery clears the failure counter. A password
change still requires the current password and invalidates pending confirmations.
If SMTP has not accepted the sign-in message, sign-in returns HTTP 503 and
does not pretend that a code was sent. Another delivery can be attempted after
the resend interval. Recovery requests keep their uniform acceptance response.

The optional `mail` Compose profile runs Mailpit. It accepts SMTP on
`mailpit:1025` within the project network and displays received messages in
its web inbox on loopback port `8025` (override with `MAIL_PORT`). It does
not deliver messages to external accounts. For manual testing, enable
`AUTH_EMAIL_REQUIRED=true`, set `AUTH_SMTP_ADDR=mailpit:1025` and
`AUTH_SMTP_FROM=marketplace@example.test`, and start the profile with
the API. Register with a synthetic address ending in `@example.test`.
The sign-in confirmation page asks for the six-digit code visible in the
Mailpit inbox. If email delivery is not configured, automatic lock expiration
remains available even though email recovery is not.

### Manual email demonstration

Use a separate Compose project so the normal Marketplace stand and its
database are not changed. The following commands use fresh local containers
and volumes; choose other ports if any of the four are already occupied.
Run them in a separate terminal from the repository root:

```bash
export COMPOSE_PROJECT_NAME=marketplace-auth-demo
export API_CONTAINER_NAME=marketplace-auth-demo-api
export DB_CONTAINER_NAME=marketplace-auth-demo-db
export CACHE_CONTAINER_NAME=marketplace-auth-demo-cache
export API_IMAGE=marketplace-api:mail-demo
export DB_PORT=15435 CACHE_PORT=16385 UI_PORT=18085 MAIL_PORT=18025
export AUTH_EMAIL_REQUIRED=true
export AUTH_SMTP_ADDR=mailpit:1025 AUTH_SMTP_FROM=marketplace@example.test

docker compose --profile mail up -d --wait db cache mailpit
DATABASE_URL='postgres://postgres:postgres@127.0.0.1:15435/marketplace?sslmode=disable' make migrate
docker compose --profile mail up -d --build api
```

1. Open [Marketplace registration](http://127.0.0.1:18085/register) and
   register a buyer using a synthetic address such as `u1@example.test`,
   name `u1`, and a password you create. The confirmation form appears
   instead of an authenticated session.
2. Open [Mailpit](http://127.0.0.1:18025/). Select the newest
   **Marketplace sign-in code** message for that recipient. The message
   body contains `Code:` followed by six digits. Mailpit accepts the
   message locally, so no real mailbox must be created.
3. Return to Marketplace, enter the code and sign in. The profile becomes
   accessible. If the code expires, start sign-in again.

After the demonstration, remove only this dedicated disposable project and
its data. Do not run this command against the regular Marketplace project:

```bash
docker compose -p marketplace-auth-demo --profile mail down --volumes
```

Close the demonstration terminal to discard its environment overrides.

For a fresh lab dataset, use a new database rather than trying to reconstruct
historical checkout snapshots. Historical order records remain readable.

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
the v2 API remains available in the same process.

## Logs

Default logging writes JSON logs to `logs/marketplace.log` and mirrors to stdout. Change `logging.format`, `logging.file`, and `logging.console` in `config/config.yaml` for local debugging.
