# Architecture

This project is an online marketplace backend and server-rendered web app written in Go.
PostgreSQL is the source of truth, including failed authentication attempts and
pending confirmation digests. Redis stores v2 token revocations and caches
checkout receipts and product aggregates. The service owns the authentication
policy; the SMTP adapter sends codes without deciding how to authenticate.
Challenges are persisted before the send. Once the relay accepts a message,
the repository records acceptance for that exact challenge ID; a late send
cannot mark a replacement challenge as sent.

## Runtime Flow Vs Source Dependencies

Runtime call flow:

```text
TUI / MPA -> typed HTTP client -> v2 handler -> v2 service -> repository
```

Source dependency direction:

```text
v2 handler -> v2 service <- v2 repository / cache adapters
```

The distinction is mandatory. The service layer uses repository behavior through interfaces, but it does not depend on repository implementations. Service packages export the interfaces they need. Repository packages import service interfaces and implement them.

## Layers

| Layer | Path | Responsibility |
| --- | --- | --- |
| Domain model | `internal/model/` | Business/domain structs and value types. Not DB rows and not HTTP DTOs. |
| Service | `internal/service/` | Use cases, business rules, authorization decisions, order lifecycle, service-owned interfaces, application errors. |
| Repository | `internal/repository/` | SQL, pgx/pgxpool, transactions, DB row mapping, database error translation. |
| API handler | `internal/handler/v2/` | JSON HTTP handlers, transport DTOs in `internal/api/v2`, request validation, service error mapping. |
| Web UI | `internal/web/` | Server-rendered MPA controllers, `html/template` templates, static CSS. |
| Middleware | `internal/middleware/` | Auth, RBAC, request logging, recovery, actor propagation. |
| Ports/adapters | `internal/port/`, `internal/adapter/` | External service contracts and implementations, currently payment gateway code. |
| Components | `internal/component/` | Wiring helpers for tech UI composition. |
| Commands | `cmd/api`, `cmd/seed`, `cmd/techui` | Application entry points. |

V2 registers explicit `chi` routes to named HTTP handler methods. Handlers are
grouped by resource: users, tokens, sellers, categories, products, addresses,
cart, orders, reviews and reports. Public routes, protected routes and product
reads with optional authentication use separate `chi.Group` blocks with shared
middleware. The request
validator belongs to the handler instance and uses the
canonical OpenAPI schemas after `chi` selects a route; it does not register
routes, dispatch operations or select authentication policy. Swagger serves the
same canonical specification.

## Dependency Rules

- Application SQL belongs in `internal/repository`; migrations and standalone
  test cleanup SQL are outside application layers. External service integration
  tests may wire real repository adapters for test composition.

- `internal/service` must not import `internal/repository`, `pgx`, `pgconn`, SQLSTATE values, or constraint names.
- `internal/service` must not *reason* about repository internals either: no service comment, error wrapping, or control flow may rely on knowing the repository's SQL shape, conflict handling, locking, or transaction strategy. The repository interface contract is the only thing the service is allowed to depend on; if reasoning starts to leak, either narrow the contract or move the policy into the service.
- The business core (`internal/service`) owns the contracts on both its boundaries. Outer layers either invoke service-published methods (handler/web/techui → service) or satisfy service-declared interfaces (repository/adapter → service). Adapters never define what their port means. Document each repository method's semantics on the **interface declaration** in `internal/service`, not on the implementation in `internal/repository`. Implementations may add a brief "how" note naming the SQL idiom they use; they must not restate or redefine the contract. Same split as `io.Reader` (contract) vs. `*os.File.Read` (mechanics).
- `internal/handler` and `internal/web` must not import `internal/repository`.
- Repository interfaces live where consumed, normally `internal/service`.
- Repository implementations live in `internal/repository`.
- Dependencies are passed through constructors, not hidden globals.
- Compile-time repository checks should usually use pointer form:

```go
var _ service.ProductRepo = (*ProductRepository)(nil)
```

## Data Mapping

Mapping must remain explicit:

```text
DB row -> model -> DTO / view data
```

DB structs and SQL-specific types do not cross into service. HTTP DTOs and web view data do not cross into service or repository. The service layer should work in domain models and small parameter structs.

## Business Rules

Business rules belong in service code:

- Cart is an order with status `draft`; there is no separate cart table.
- Each buyer can have only one draft cart.
- `address_id` is nullable for draft orders.
- Checkout address must belong to the buyer.
- One order belongs to one seller.
- Checkout splits draft carts by seller.
- Order lifecycle is `draft -> pending -> paid -> shipped -> delivered`.
- Cancellation is allowed only before `shipped`.
- Seller access is limited to own products and own relevant orders.
- Buyer access is limited to own addresses, orders, and reviews.
- A buyer can leave one review per product, and only for a product in a `delivered` order. The seller sets this status; buyer confirmation or carrier integration is not implemented.
- An order can contain a product only once; quantity changes update the existing item.
- `price_at_purchase` is fixed when draft becomes pending.
- Product price history can be backed by a DB trigger, but service code still enforces business rules explicitly.

## Error Boundaries

Repository code translates database conditions into database-agnostic service errors at the repository boundary. Service and handler code must not inspect `pgx`, `pgconn`, SQLSTATE codes, or constraint names.

Handlers map service/application errors to HTTP status codes in `internal/handler/v2/response.go`. Use `errors.Is` / `errors.As`, wrap with `%w`, use `pgerrcode.*` in repository code, and use `net/http` constants in HTTP code.

## Web And API Surfaces

The process serves `/api/v2/`, Swagger UI at `/swagger/`, and the
server-rendered MPA at `/`. The canonical [OpenAPI](../api/openapi.yaml) defines
v2 transport behavior. Its amended contract and compatibility decisions are
recorded in [the implementation plan](../weblab3plan.md).

The legacy v1 handlers and usecases were removed after WebLab#3. Historical
order rows retain a readable address representation and effective deadline;
all application operations use the v2 service and repository.

`internal/api/v2` owns transport-only DTOs shared by the HTTP adapter and typed
client. It has no service, repository or domain dependency. Domain results are
mapped explicitly to these DTOs; repository rows never cross into handlers.
The MPA maps DTOs to view data and calls the same `internal/apiclient/v2` client
as TUI. Neither UI creates services, inspects JWT signatures, or accesses SQL.
Bearer values are scoped to an immutable client copy for each user/request.

Services decide ownership, roles and public/managed product views. A seller
still sees the common catalog. HTTP handlers parse headers and validation input,
serialize the permitted view, and map application errors. Strong product ETags
use a DB-maintained revision and separate public/managed tags. Conditional
writes compare the version atomically with persistence.

Checkout persists an independent address snapshot and payment deadline for v2
orders. Its receipt is committed with stock reservation and split orders;
Redis is populated after commit and can be rebuilt from that receipt. Legacy
orders retain live-address reads and the old deadline calculation. The single payment and expiration service uses the order's effective deadline. See [order lifecycle](order-lifecycle.md) and [payments](payments.md).

Swagger serves the canonical embedded YAML with pinned local UI assets.
Runtime contract tests are separate from stateless Prism checks.

The [local NGINX deployment](routing.md) forwards v2 operations to the same Go
router, publishes Swagger at `/api/v2/docs/` and the existing MPA at
`/legacy/`, and serves the welcome, management, documentation and status pages.
The browser renders Markdown and NGINX counters from the raw endpoints without
the Go layer. pgAdmin runs on the Compose network and is reached through `/admin/`.

## Cache Boundary

Redis mechanics live in `internal/cache`, behind service-owned ports. Handlers
and UI controllers do not invalidate cache. See [cache.md](cache.md) for keys,
TTLs and failure behavior.

V2 revocation checks fail closed; revocation storage is an authentication
dependency. Checkout and product cache failures fall back to PostgreSQL where
possible. A successful database commit is not reversed by a cache-write failure.
Catalog, category-tree and session-object caches are not implemented.
