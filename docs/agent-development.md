# Правила изменения кода для агента

Перед изменением или ревью архитектуры, кода, SQL, тестов и инфраструктуры прочитайте
относящиеся к задаче разделы. Корневой [AGENTS.md](../AGENTS.md) задаёт режим
согласований; этот справочник сохраняет подробные технические ограничения.
Карта реализации — [architecture.md](architecture.md), стиль —
[style-guide.md](style-guide.md), тестовый процесс — [testing.md](testing.md).
Пути ниже указаны относительно корня репозитория.

## Architecture

Runtime call flow:

```text
handler / web / techui -> service -> repository implementation
```

Source dependency direction goes inward. Dependency inversion is done through service-owned interfaces.

```text
handler / web / techui -> service <- repository implementation
```

The service layer does not depend on repository implementations. Service exports the repository interfaces it needs, accepts those interfaces through constructors, and calls through them. Repository implementations depend on service-defined interfaces and satisfy them.

| Directory              | Purpose                                                          |
| ---------------------- | ---------------------------------------------------------------- |
| `internal/model/`      | Domain models, not DB rows and not HTTP DTOs                     |
| `internal/service/`    | Business logic, use cases, service-owned repo interfaces, errors |
| `internal/repository/` | Repository implementations, SQL/pgx code, DB mapping             |
| `internal/handler/`    | HTTP handlers, request/response DTOs, response helpers           |
| `internal/web/`        | Server-rendered MPA controllers, templates, static CSS           |
| `internal/cache/`      | Redis/cache mechanics and cache-aside abstractions               |
| `internal/middleware/` | Auth, RBAC, logging, recovery, actor propagation                 |
| `internal/port/`       | External service contracts (e.g. payment gateway)                |
| `internal/adapter/`    | External service implementations satisfying ports                |
| `internal/component/`  | Wiring helpers for repository/service/tech UI composition        |
| `internal/mocks/`      | Generated mocks; do not edit manually                            |
| `cmd/api`              | API + web server entry point                                     |
| `cmd/seed`             | Seed data command                                                |
| `cmd/techui`           | Console UI driving service-layer use cases without HTTP          |
| `migrations/`          | Goose schema and database role changes                           |
| `config/`, `docker-compose.yml` | Current local configuration and PostgreSQL/Redis dependencies |
| `diagrams/src/`        | Editable PPO diagrams and DBML for review in WebLab#1            |
| `WEB_labs/`            | WebLabs 2026 assignment; requirements rather than code           |
| `docs/`, `README.md`   | Current PPO documentation and future WebLab design context       |
| `.codex/`             | Codex defaults and scoped specialist definitions                 |

## Dependency Rules

- Production `service` must not import `internal/repository`, `pgx`, `pgconn`, SQLSTATE values, constraint names, or repository-specific libraries. Keep dependencies minimal.
  Tagged external `service_test` integration tests may wire real repositories
  and `PgxTxManager`; this exception does not change runtime dependency rules.
- `handler` and `web` must not import `internal/repository`.
- Repository interfaces are owned by the consuming service layer.
- In this project, repo interfaces should live in `internal/service` unless a narrower consumer package already exists.
- Repository implementations live in `internal/repository` and implement service-defined interfaces.
- Data mapping must be explicit:

```text
DB row -> model -> DTO / view data
```

- DB rows, SQL-specific types, HTTP DTOs, and web view data must not leak across layers.
- Dependencies should be passed through constructors, not hidden globals.
- Compile-time repository interface checks should usually use pointer form:

```go
var _ service.ProductRepo = (*ProductRepository)(nil)
```

## Errors

- Shared repository-facing application errors may be defined in `internal/service`, but they must remain database-agnostic.
- Repository code should translate known `pgx`/`pgconn`/database conditions into application/domain errors at the repository boundary.
- Service and handler code must not depend on DB-specific error types, SQLSTATE codes, constraint names, or `pgx`/`pgconn` details.
- Service may treat unknown repository errors as repository/internal failures without inspecting database-specific details.
- Handlers map service/application errors to HTTP status codes. Centralized mapping lives in `internal/handler/service_error.go`.
- Use `%w` when wrapping errors.
- Use `errors.Is` / `errors.As` when checking errors.
- Use `pgerrcode.*` instead of raw SQLSTATE strings.
- Use `net/http` constants instead of raw HTTP status codes.

## Service Layer

- Business rules, ownership checks, authorization decisions, order lifecycle transitions, and orchestration belong in service code.
- Repositories may enforce data-integrity constraints and transactions, but should not decide business policy unless it is purely persistence-level integrity.
- Service owns both inbound usecase APIs and outbound ports. Outer layers call service APIs; repositories/adapters satisfy service-defined interfaces.
- The service is the business core and owns the contracts at both its boundaries. Inbound (handler/web/techui → service): the service publishes its public methods and the outer callers accept those signatures — they do not redefine them. Outbound (service → repository/port): the service declares the interface in `internal/service` and the repository implementation in `internal/repository` (or adapter in `internal/adapter`) satisfies it — the implementation does not get to define what the contract means. This is hexagonal/ports-and-adapters: the core declares ports on both sides, adapters plug in.
- Interface method comments in `internal/service` define semantic contracts: return meaning, error sentinels, idempotency, and forbidden caller assumptions. Implementation comments may mention only the mechanism.
- For atomic check-then-mutate flows, choose the weakest safe mechanism: plain pre-check if stale rows cannot leak into user-visible incorrect behavior; transaction/locking when money, inventory, or lifecycle correctness depends on it. State the choice in review, not as noisy implementation comments.
- Public service methods should take `context.Context` as the first argument.
- Service unit tests use test doubles, generally in package `service_test`.
  Real PostgreSQL integration tests use the same external package, the
  `integration` tag, component-owned `*_service_integration_test.go` files,
  and `Test<Component>_<Method>_Integration` names. Run integration packages
  sequentially (`-p=1`); do not move mock-error matrices into them.
- Use package `service` only when intentionally testing unexported helpers.
- Gomock is preferred for service-owned interfaces. Hand-written fakes are acceptable only when the fake is substantially clearer than a generated mock or when mock generation is unavailable.
- `go:generate mockgen` directives should live near service-defined interfaces or in a dedicated generation file.
- Generated mocks go to `internal/mocks/service/`. Do not inspect or edit generated mocks during normal work; regenerate them from the owning interface instead.

## Repository Layer

- Repository code should contain SQL, transactions, DB error translation, and DB-to-domain mapping.
- Repository methods should use domain/value types from `internal/model` or small parameter structs.
- Do not return DB rows or HTTP DTOs from repositories.
- Build queries with squirrel (`sq.StatementBuilder.PlaceholderFormat(sq.Dollar)`). Use `Suffix(...)` for `RETURNING`, `ON CONFLICT`, and `FOR UPDATE`. Raw SQL is acceptable only when squirrel cannot express the query; new raw SQL blocks are a style smell and need justification.
- Existence checks use `SELECT 1 ... LIMIT 1` + `pgx.ErrNoRows`, not `SELECT EXISTS (...)`.
- When porting code from another branch, scaffold, or AI-generated output, normalize it to these conventions *before* committing. Idiomatic style in the source repository is not a license to deviate here.
- SQL, transactions, constraints, triggers, and PostgreSQL roles should be tested with integration tests against a real database.
- Repository unit tests use `pgxmock` in `*_repo_unit_test.go`; they complement,
  rather than replace, the database-backed `*_repo_integration_test.go` files
  selected by the `integration` build tag.
- Pure mapper/helper logic may be unit-tested separately.
- Repository integration tests should generally use package `repository_test`.
- Centralize the test entrypoint in `repository/testmain_test.go` and the
  tagged PostgreSQL setup in `repository/testmain_integration_test.go`.

`repository/testmain_test.go` should contain shared test infrastructure, not business test cases:

- `TestMain`
- test DB connection setup
- migrations or test schema preparation
- cleanup/truncation helpers
- shared repository test configuration

## Handler Layer

- HTTP DTOs live in `internal/handler`.
- Request validation happens at the handler boundary.
- Request DTOs may expose `Validate() error`, or validation may use a dedicated validator.
- Business invariants stay in the service layer.
- Handlers must not contain business logic.
- Handlers must not access repositories directly.
- Handlers must not perform cache invalidation.
- Handlers must not know database details.
- API routes are prefixed with `/api/v1/`. Error responses use `{"error":"message"}`.

## Web UI Layer

- The current web UI is a server-rendered MPA. Preserve its conventions for MPA changes. WebLab#8 requires a separate SPA, JavaScript package/build workflow, and generated API client; design those only when that lab is in scope.
- Templates live in `internal/web/templates/*.html`. Each page defines `title` and `content`, then renders through `templates/layout.html`.
- Shared CSS lives in `internal/web/static/css/style.css`.
- Web handlers live in `internal/web/web_handler.go`; routes live in `internal/web/router.go`.
- Web handlers may parse request/form data, call services, shape view data, set cookies, redirect, and render templates.
- Web handlers must not import `internal/repository`, must not contain business invariants, and must not perform cache invalidation.
- Use POST forms for mutations and redirect after success.

## Cache / Redis

Handlers must not perform cache invalidation. Redis/key mechanics belong in `internal/cache`. Cache-aside behavior should be implemented behind cache abstractions or service decorators. Service/usecase code or a cache-aware decorator should trigger invalidation as part of mutations. Keep [docs/cache.md](cache.md) synchronized with the implemented keys.

The only current runtime key is `products:{id}` (5m in `cmd/api`), invalidated
after product update/delete. Stock and review changes can leave this value stale
until TTL. Catalog, category, and session keys remain unimplemented conventions;
the student intends to implement later cache work personally. Do not restore
these keys as incidental cleanup; see [docs/cache.md](cache.md) before
changing cache behavior.

Cache failures should not break core business behavior unless the operation explicitly requires cache consistency.

## Business Rules

- Cart is a draft order; there is no separate cart table.
- Each buyer can have only one draft cart.
- `address_id` is nullable for draft orders.
- Checkout address must belong to the buyer.
- One order belongs to one seller.
- Draft cart is split by seller during checkout.
- Order lifecycle: `draft -> pending -> paid -> shipped -> delivered`.
- Cancellation is allowed only before `shipped`.
- Seller can access only own products and own relevant orders.
- Buyer can access only own addresses and reviews.
- A user can leave only one review per product: `UNIQUE(user_id, product_id)`.
- Buyer can review only products from `delivered` orders.
- An order can contain a product only once; quantity changes update the existing item.
- `price_at_purchase` is fixed when draft becomes `pending`.
- Product price history may be enforced by a database trigger as an audit/data-integrity guarantee.
- Service logic must still explicitly enforce business rules such as fixing `price_at_purchase`.
- `get_seller_statistics(seller_id, date_from, date_to)` returns:
  - `total_orders`
  - `total_revenue`
  - `avg_order_value`
  - `top_product_name`

## PostgreSQL Roles

| Role                  | Rights                                                           |
| --------------------- | ---------------------------------------------------------------- |
| `marketplace_buyer`   | SELECT products, categories; CRUD own orders, reviews, addresses |
| `marketplace_seller`  | CRUD own products; SELECT order_items for own products           |
| `marketplace_admin`   | ALL PRIVILEGES                                                   |
| `marketplace_analyst` | SELECT ALL, no writes                                            |

## Migrations

- Keep migrations deterministic; do not edit old migrations without an explicit request.
- Add schema changes as new Goose files with the next numeric prefix.
- For order/payment/stock schema changes, update `docs/database.md` and integration tests.
- Consider indexes for new foreign keys and query filters.

## Go And Clean Code

- Prefer small interfaces owned by consumers.
- Accept interfaces only when behavior is needed, not merely for abstraction.
- Return concrete/domain structs where appropriate.
- Avoid hidden global dependencies.
- Keep function boundaries clear.
- A function should do one thing.
- Comments should explain why, not restate what the code already says.
- Avoid unrelated refactors and formatting-only churn.
- Do not manually edit generated files.
- Use parameterized SQL exclusively. Never concatenate SQL with user input.
- Use goose for migrations. Migration files live in `./migrations/`.

## Default working scope

For code tasks, focus on:

- `cmd/`
- `internal/`
- `migrations/`
- `docs/`
- `config/`
- `docker-compose.yml`
- `go.mod`
- `go.sum`

Do not inspect these for ordinary code tasks unless relevant to the request.
WebLab#1 explicitly uses PPO materials and editable diagram sources as inputs:

- `DBCourseWork/`
- `PPO_labs/`
- `diagrams/out/`
- `diagrams/old/`
- `reviews/`
- `prompts/`
- `caveman/`
- report artifacts
- generated PDFs/images

## Engineering Workflow And Test Infrastructure

Testing coursework models a real handoff between developer, QA and DevOps.
Explain their deployment, operation, test and bug-handoff workflows separately.
The persistent stand must have documented deployment/configuration and ordinary
operational commands independent of the test controller. Make may wrap those
commands; controller metadata must not be the only way to operate the stand.
Test commands should attach to the configured running environment by default;
temporary provisioning is an explicit isolated mode. This is a target boundary,
not a claim that arbitrary-stand attachment is already implemented.
Apply Clean Architecture to automation as well as application code: separate
test orchestration policy from Docker, source delivery, storage recovery and
report-history mechanisms, using the smallest useful boundaries. Before changing
stand/controller behavior, read TD-003 in [known issues](known-issues.md).
Preserve the Lab2 storage, interruption and parallel-run requirements; independent
stacks alone do not prove safe concurrent tests on the same shared database.

## Git Commits

- Write commit subjects and bodies in Russian. Keep technical names and paths
  as identifiers, but do not use English subjects or message prose.
- Describe completed changes in the past tense, not an infinitive or a plan:
  `Разделены текущий PPO и будущие лабораторные`, not `Разделить текущий PPO`.
- Keep messages concise and specific: state what changed and the relevant
  boundary or limitation. Split unrelated areas into thematic commits; keep
  editable diagram sources with their corresponding exports.
- Agree the exact file set before committing. Do not silently include unrelated
  staged/worktree changes. See [commit style](style-guide.md#git-commits).

## Cost-Controlled Reads

Commands are cheap; context reads are expensive.

OK without asking when relevant:
- tests, builds, linters, formatters;
- code generation;
- make targets;
- dependency downloads;
- targeted git commands.

Avoid without a specific reason:
- reading generated mocks end-to-end;
- reading vendored/third-party code;
- reading large fixtures, PDFs, or reports;
- cat'ing 1k+ line files;
- re-reading files just edited.

Prefer targeted reads: `rg`, `Read` with offset/limit, `git status --short`, narrow `git log`.

## Custom Subagents

Project-scoped subagents:
- Codex: `.codex/agents/*.toml`

Keep the Codex agent definitions aligned with this file.

Use subagents only when the user explicitly asks to delegate or split work.

| Agent            | Use for                                                                                                       |
| ---------------- | ------------------------------------------------------------------------------------------------------------- |
| `go-backend-dev` | Go backend implementation: services, repositories, API handlers, migrations, payment, caching, backend tests. |
| `frontend-dev`   | Current MPA work; future WebLab#7 design and WebLab#8 SPA only when those tasks are requested.                   |
| `architecture`   | Clean Architecture review/design, dependency-boundary analysis, cross-layer refactors, ownership decisions.   |

Do not delegate work only because a matching agent exists. When using agents, keep tasks scoped and make each agent follow this `AGENTS.md` plus the relevant docs above.
