# Правила изменения кода для агента

Перед изменением или ревью архитектуры, кода, SQL, тестов и инфраструктуры прочитайте
относящиеся к задаче разделы. Корневой [AGENTS.md](../AGENTS.md) задаёт
полномочия и маршруты чтения. Здесь описаны правила изменения Go-слоёв
и границы тестовой инфраструктуры.
Карта реализации — [architecture.md](architecture.md), стиль —
[style-guide.md](style-guide.md), тестовый процесс — [testing.md](testing.md).
Пути ниже указаны относительно корня репозитория.

## Architecture

See [Architecture](architecture.md) for layer ownership and dependency rules,
[Project Map](project-map.md) for paths and wiring, and the
[ADR catalog](adr/README.md) for accepted decisions.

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
- Document contract semantics on the interface. Explain return values, error
  sentinels, idempotency and any preconditions the caller must respect.
- For atomic check-then-mutate flows, choose the weakest safe mechanism: plain pre-check if stale rows cannot leak into user-visible incorrect behavior; transaction/locking when money, inventory, or lifecycle correctness depends on it. State the choice in review, not as noisy implementation comments.
- Public service methods should take `context.Context` as the first argument.
- Follow [Service Tests](testing.md#service-tests) for unit and PostgreSQL integration tests.
- Gomock is preferred for service-owned interfaces. Hand-written fakes are acceptable only when the fake is substantially clearer than a generated mock or when mock generation is unavailable.
- `go:generate mockgen` directives should live near service-defined interfaces or in a dedicated generation file.
- Generated mocks go to `internal/mocks/service/`. Do not inspect or edit generated mocks during normal work; regenerate them from the owning interface instead.

## Repository Layer

These query-building rules apply to application repository code. For the SQL
boundary and the scope of migration and cleanup scripts, see
[Dependency Rules](architecture.md#dependency-rules).

- Repository code should contain SQL, transactions, DB error translation, and DB-to-domain mapping.
- Repository methods should use domain/value types from `internal/model` or small parameter structs.
- Do not return DB rows or HTTP DTOs from repositories.
- Keep transactions and row-to-model mapping explicit.
- Parameterize SQL values and build queries with squirrel
  (`sq.StatementBuilder.PlaceholderFormat(sq.Dollar)`). Use `Suffix(...)` for
  `RETURNING`, `ON CONFLICT` and `FOR UPDATE`. Use raw SQL only when squirrel
  cannot express the query and explain the reason.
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

Read [Cache](cache.md) before changing keys, invalidation or wiring. Keep the
runtime key inventory there and preserve the scope of student-owned cache work.

## Migrations

- Keep migrations deterministic; do not edit old migrations without an explicit request.
- Add schema changes as new Goose files with the next numeric prefix.
- For order/payment/stock schema changes, update `docs/database.md` and integration tests.
- Consider indexes for new foreign keys and query filters.

## Engineering Workflow And Test Infrastructure

Testing coursework models a real handoff between developer, QA and DevOps.
Explain their deployment, operation, test and bug-handoff workflows separately.
The persistent stand must have documented deployment/configuration and ordinary
operational commands independent of the test controller. Make may wrap those
commands; controller metadata must not be the only way to operate the stand.
The default tests attach to the configured common stand. Temporary provisioning
uses the explicit isolated mode. Separate test orchestration from Docker,
source delivery, recovery and reporting where the change needs a boundary.
Follow [Data Ownership And Recovery](testing.md#data-ownership-and-recovery)
and check the remaining scope of TD-003 in [Known Issues](known-issues.md)
before changing the stand or controller.
Preserve the Lab2 storage, interruption and parallel-run requirements; independent
stacks alone do not prove safe concurrent tests on the same shared database.

## Custom Subagents

Project-scoped subagents:
- Codex: `.codex/agents/*.toml`

Keep the Codex agent definitions aligned with this file.

Use subagents only when the user explicitly asks to delegate or split work.
For an architecture discussion in a separate chat, see the [ADR catalog](adr/README.md).

| Agent            | Use for                                                                                                       |
| ---------------- | ------------------------------------------------------------------------------------------------------------- |
| `go-backend-dev` | Go backend implementation: services, repositories, API handlers, migrations, payment, caching, backend tests. |
| `frontend-dev`   | Current MPA work; future WebLab#7 design and WebLab#8 SPA only when those tasks are requested.                   |
| `architecture`   | Architecture discussion and review, dependency analysis and accepted ADRs. |

Do not delegate work only because a matching agent exists. When using agents, keep tasks scoped and make each agent follow this `AGENTS.md` plus the relevant docs above.
