# Development and architecture rules

Read the relevant sections before changing code; apply Go and review rules to every change.

## User-Facing Text

Write interface text for its audience and immediate task. Include information
that helps the user choose an action, supply valid input or understand a result.
In Swagger, the user is an API consumer: document observable request/response
behavior and the rules needed to integrate with the API. Keep development
history, coursework acceptance, verification procedures and internal mechanisms
in project documentation unless they affect the consumer's action or outcome.
Check interface text from the user's perspective before considering it complete.

## Architecture

The dependency, layer and [Go rules](#go-and-clean-code) below apply to all
development tasks, regardless of coursework, branch or API version. These rules do not authorize unrelated rewrites.

Runtime call flow:

```text
TUI / MPA -> typed v2 HTTP client -> handler/v2 -> service/v2 -> repository
```

Source dependency direction goes inward. Dependency inversion is done through service-owned interfaces.

```text
handler/v2 -> service/v2 <- repository / cache adapters
```

The service layer does not depend on repository implementations. Service exports the repository interfaces it needs, accepts those interfaces through constructors, and calls through them. Repository implementations depend on service-defined interfaces and satisfy them.

| Directory              | Purpose                                                          |
| ---------------------- | ---------------------------------------------------------------- |
| `internal/model/`      | Domain models, not DB rows and not HTTP DTOs                     |
| `internal/service/`    | Business logic, use cases, service-owned repo interfaces, errors |
| `internal/repository/` | Repository implementations, SQL/pgx code, DB mapping             |
| `internal/handler/v2/` | HTTP adapters/response helpers             |
| `internal/api/v2/`, `internal/apiclient/v2/` | Shared transport DTOs and the HTTP client for TUI/MPA |
| `internal/web/`        | Server-rendered MPA controllers, templates, static CSS           |
| `internal/cache/`      | Redis/cache mechanics and cache-aside abstractions               |
| `internal/middleware/` | Auth, RBAC, logging, recovery, actor propagation                 |
| `internal/port/`       | External service contracts (e.g. payment gateway)                |
| `internal/adapter/`    | External service implementations satisfying ports                |
| `internal/component/`  | Wiring helpers for tech UI composition        |
| `internal/mocks/`      | Generated mocks; do not edit manually                            |
| `cmd/api`              | API + web server entry point                                     |
| `cmd/seed`             | Seed data command                                                |
| `cmd/techui`           | Console client of the v2 HTTP API                                 |
| `migrations/`          | Goose schema and database role changes                           |
| `config/`, `docker-compose.yml` | Current local configuration and PostgreSQL/Redis dependencies |
| `diagrams/src/`        | Editable PPO diagrams and DBML for review in WebLab#1            |
| `WEB_labs/`            | WebLabs 2026 assignment; requirements rather than code           |
| `api/openapi.yaml`     | Canonical implemented v2 contract, served by Swagger UI          |
| `tools/openapi/`       | Isolated contract checks and stateless mock tools                |
| `docs/`, `README.md`   | Current PPO documentation and future WebLab design context       |
| `.codex/`             | Codex defaults and scoped specialist definitions                 |

## Dependency Rules

- `service` must not import `internal/repository`, `pgx`, `pgconn`, SQLSTATE values, constraint names, or repository-specific libraries. Keep dependencies minimal.
- `handler` and `web` must not import `internal/repository`.
- Repository interfaces are owned by the consuming service layer.
- In this project, repo interfaces should live in `internal/service` unless a narrower consumer package already exists.
- Repository implementations live in `internal/repository` and implement service-defined interfaces.
- Data mapping must be explicit:

```text
DB row -> model -> DTO / view data
```

- DB rows, SQL-specific types, HTTP DTOs, and web view data must not leak across layers.
- Pass dependencies explicitly through constructors; apply the state and startup
  rules in [Go And Clean Code](#go-and-clean-code).
- Compile-time repository interface checks should usually use pointer form:

```go
var _ service.ProductRepo = (*ProductRepository)(nil)
```

## Errors

- Shared repository-facing application errors may be defined in `internal/service`, but they must remain database-agnostic.
- Repository code should translate known `pgx`/`pgconn`/database conditions into application/domain errors at the repository boundary.
- Service and handler code must not depend on DB-specific error types, SQLSTATE codes, constraint names, or `pgx`/`pgconn` details.
- Service may treat unknown repository errors as repository/internal failures without inspecting database-specific details.
- Handlers map service/application errors to HTTP status codes. Centralized mapping lives in `internal/handler/v2/response.go`.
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
- Service tests should be unit tests with test doubles, generally in package `service_test`.
- Use package `service` only when intentionally testing unexported helpers.
- Gomock is preferred for service-owned interfaces. Hand-written fakes are acceptable only when the fake is substantially clearer than a generated mock or when mock generation is unavailable.
- `go:generate mockgen` directives should live near service-defined interfaces or in a dedicated generation file.
- Generated mocks go to `internal/mocks/service/`. Do not inspect or edit generated mocks during normal work; regenerate them from the owning interface instead.

## Repository Layer

- Repository code should contain SQL, transactions, DB error translation, and DB-to-domain mapping.
- Repository methods should use domain/value types from `internal/model` or small parameter structs.
- Do not return DB rows or HTTP DTOs from repositories.
- New or changed repository reads return a complete result with nil error, or a
  zero result (nil for slices) with a nonnil error. Stop before mapping a row
  whose Scan failed; do not expose partially hydrated aggregates. Preserve
  historical data compatibility when changing existing behavior.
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

- Transport-only DTOs live in `internal/api/v2` and are shared with `internal/apiclient/v2`.
- Request validation happens at the handler boundary.
- Request DTOs may expose `Validate() error`, or validation may use a dedicated validator.
- Business invariants stay in the service layer.
- Handlers must not contain business logic.
- Handlers must not access repositories directly.
- Handlers must not perform cache invalidation.
- Handlers must not know database details.
- For a fixed API, register routes with explicit typed handler bindings or
  generated bindings. Do not hand-write dispatch through `operationId` strings,
  a generic operation switch or an untyped handler registry. Runtime specification
  metadata and validation are allowed when supplied as explicit constructor
  dependencies; they do not replace typed application calls.
- The only supported API is `/api/v2`, defined by `api/openapi.yaml`. Use JSON
  Merge Patch and Problem Details.
  For v2, the service/use case decides whether the caller may see stock/reserve;
  handlers serialize the permitted public/managed DTO, not decide the policy.

## Web UI Layer

- The current web UI is a server-rendered MPA. Preserve its conventions for MPA changes. WebLab#8 requires a separate SPA, JavaScript package/build workflow, and generated API client; design those only when that lab is in scope.
- Templates live in `internal/web/templates/*.html`. Each page defines `title` and `content`, then renders through `templates/layout.html`.
- Shared CSS lives in `internal/web/static/css/style.css`.
- Web handlers live in `internal/web/web_handler.go`; routes live in `internal/web/router.go`.
- Web handlers parse forms, call the typed v2 HTTP client, map DTOs to view data,
  set cookies, redirect, and render templates. Current MPA handlers do not call
  services or repositories directly.
- Web handlers must not import `internal/service` or `internal/repository`,
  contain business invariants, or perform cache invalidation.
- Use POST forms for mutations and redirect after success.

## Cache / Redis

Handlers must not perform cache invalidation. Redis/key mechanics belong in `internal/cache`. Cache-aside behavior should be implemented behind cache abstractions or service decorators. Service/usecase code or a cache-aware decorator should trigger invalidation as part of mutations. Keep [cache.md](cache.md) synchronized with the implemented keys.

Redis stores revocations, receipt cache and revisioned product cache; see
[cache](cache.md) for keys and failure semantics. Revocation lookup fails closed;
product/receipt cache failures fall back to PG. Do not add unrelated caches.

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
- V2 checkout fixes an immutable delivery-address snapshot; later address-book
  edits do not change it. LegacyOrder reads explicitly retain live-address
  semantics. Migration 015 persists checkout snapshots and per-order payment policy.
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

- Prefer current idiomatic Go features and standard-library APIs supported by
  the version in `go.mod`. For sorting, prefer `slices.Sort`, `slices.SortFunc`
  or `slices.SortStableFunc` over reflection-based `sort.Slice`/`SliceStable`
  when their semantics fit. Check API documentation before calling an API
  deprecated; retain older alternatives when compatibility or behavior requires them.
- Use idiomatic Go composition and concrete return types. Introduce a narrow,
  consumer-owned interface when a caller needs interchangeable behavior or a test
  seam; do not create an interface for every struct or mechanically translate
  SOLID into Java-style class hierarchies.
- Use domain-specific names, make side effects explicit and keep functions small
  with one responsibility and moderate nesting. Choose boundaries by
  responsibility, not arbitrary line limits. Prefer a simple standard Go idiom
  before introducing custom general-purpose infrastructure.
- Keep each service, repository and function cohesive around its responsibility.
  Split unrelated use cases and dependencies instead of growing a god service,
  god repository or operation mega-switch. Use typed methods and data in the
  application core, not service locators or `map[string]any` dependency/payload
  containers. Dynamic data belongs at a boundary that actually requires it.
- Reuse existing behavior when its semantics match. An API version alone is not
  a reason to duplicate CRUD or use cases; historical data compatibility may require explicit handling. Prefer local composition over speculative generic
  frameworks and abstractions without a current consumer.

### State, Startup And Lifecycle

- Keep mutable application state on instances and supply dependencies through
  explicit constructors. Package variables may hold sentinel errors, compiled
  regular expressions or static embedded assets when treated as immutable.
  They must not hide configurable dependencies or mutable application state.
- Assemble the application explicitly in an entry point or a composition package
  it calls. `init()` and package variable initializers must not wire the
  application, parse configuration or API specifications, open resources, perform
  I/O or start goroutines. A rare
  package-level technical registration must have a concrete justification and
  must not conceal application assembly or fallible startup work.
- Return configuration, specification parsing and resource initialization errors
  to the caller. The entry point decides how to report startup failure and exit;
  imported packages must not panic or terminate the process for such failures.
- Validate required dependencies at construction/startup and fail before serving
  requests. Do not silently create default clients, repositories or no-op
  substitutes for missing dependencies. Optional behavior needs an explicit
  contract and configuration; a valid zero value needs no artificial constructor.
- Make lifecycle ownership explicit: the component that opens a resource closes
  it, or explicitly transfers ownership. Propagate caller contexts; give background
  work an owner, cancellation and a wait/shutdown path. Clean up resources opened
  before a later startup step fails.

### Local Changes

- Comments should explain why, not restate what the code already says.
- Avoid unrelated refactors and formatting-only churn.
- Do not manually edit generated files.
- Use parameterized SQL exclusively. Never concatenate SQL with user input.
- Use goose for migrations. Migration files live in `./migrations/`.

## Implementation And Review Gates

- Before handoff, the developer checks component responsibilities, explicit
  dependencies, state and initialization, and compliance with project style.
  Report actual checks and unresolved exceptions briefly; no separate large
  report is required. Self-check does not replace independent review.
- Before repeating a new cross-layer pattern, implement one representative path
  through the affected layers and have `code-reviewer` review it independently of
  its author. Use `architecture` for supporting analysis when needed. The
  agent handling the task checks dependency direction, typed contracts,
  composition and lifecycle ownership, resolves findings and only then authorizes
  replication. Reuse an established compliant pattern without a new design gate;
  mechanical edits need no extra document or architecture review. This gate does
  not bypass Learning Mode or transfer student-owned decisions to agents.
- `code-reviewer` assesses functional correctness and architecture separately.
  Trace changed imports, interfaces, constructors, state, data mappings and
  startup/shutdown paths against these rules; passing tests alone do not establish
  architectural compliance. Report the two results separately, including checks
  not performed.
- New violations of mandatory rules block approval even without a reproduced
  functional bug. Distinguish them from preferences and pre-existing debt; do not
  demand unrelated legacy cleanup. Each finding names the exact location, rule,
  concrete consequence and smallest correction. Return blockers to the executor
  and recheck the correction before approval.
- An exception needs a concrete constraint, an alternative considered and a
  bounded scope, recorded in the review or task discussion. The responsible agent must
  resolve it against project requirements and user-owned decisions before
  approval; «tests pass» alone is not a justification. A local exception does not
  become a pattern for other code.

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

## Testing stand workflow

Read [testing](testing.md) before changing the runner, cleanup or recovery. Keep
deployment, test orchestration, source delivery, recovery and reporting distinct.
Integration defaults to a disposable stand; acceptance reuse requires an owned
stand and exclusive lock. Preserve the TAD interruption, data ownership and
parallel-run requirements. Do not mutate the application database during QA.
