# Architecture

This project is an online marketplace backend and server-rendered web app written in Go. PostgreSQL is the source of truth; Redis is part of the target cache/session architecture.

## Runtime Flow Vs Source Dependencies

Runtime call flow:

```text
handler / web / techui -> service -> repository implementation
```

Source dependency direction:

```text
handler / web / techui -> service <- repository implementation
```

The distinction is mandatory. The service layer uses repository behavior through interfaces, but it does not depend on repository implementations. Service packages export the interfaces they need. Repository packages import service interfaces and implement them.

## Layers

| Layer | Path | Responsibility |
| --- | --- | --- |
| Domain model | `internal/model/` | Business/domain structs and value types. Not DB rows and not HTTP DTOs. |
| Service | `internal/service/` | Use cases, business rules, authorization decisions, order lifecycle, service-owned interfaces, application errors. |
| Repository | `internal/repository/` | SQL, pgx/pgxpool, transactions, DB row mapping, database error translation. |
| API handler | `internal/handler/` | JSON HTTP handlers, request/response DTOs, request validation, service error mapping. |
| Web UI | `internal/web/` | Server-rendered MPA controllers, `html/template` templates, static CSS. |
| Middleware | `internal/middleware/` | Auth, RBAC, request logging, recovery, actor propagation. |
| Ports/adapters | `internal/port/`, `internal/adapter/` | External service contracts and implementations, currently payment gateway code. |
| Components | `internal/component/` | Wiring helpers for repository/service/tech UI composition. |
| Commands | `cmd/api`, `cmd/seed`, `cmd/techui` | Application entry points. |

## Dependency Rules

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

Handlers map service/application errors to HTTP status codes in `internal/handler/service_error.go`. Use `errors.Is` / `errors.As`, wrap with `%w`, use `pgerrcode.*` in repository code, and use `net/http` constants in HTTP code.

## Web And API Surfaces

The JSON API is routed in `internal/handler/router.go` under `/api/v1`.

WebLab#2 adds a checked [external `/api/v2` contract draft](../api/openapi.yaml),
not handlers or a new service architecture. [Its handoff](openapi-spec.md) records
DTO/access/HTTP differences for WebLab#3, which must retain `/api/v1`.
Contract lint, example validation and stateless mock are not runtime evidence.
The demo bank callback is described in the same HTTP contract; the accepted
scenarios require no broker, push channel or separate payment service here.

The v2 contract uses canonical resource paths and role-dependent product
representations. In WebLab#3, service/usecase must decide role, ownership and
permitted fields; handlers map the permitted domain result to public/managed
DTOs. A seller login keeps the global catalog; seller_id is only a filter.
Optional bearer validation rejects invalid supplied tokens instead of falling
back to a guest. The products collection and detail GETs require no-store and
Vary Authorization; detail ETags are distinct and strong for public/managed
representations.

[ADR-3](ADR.md#adr-3-фиксировать-снимок-адреса-при-оформлении-v2) requires an
immutable checkout address snapshot, persisted independently of the address
book in WebLab#3. Checkout policy belongs to service/usecase; persistence and
transaction mechanics belong to repository. Storage/migration design is still
future implementation work, not a new dependency or database change in WebLab#2.

The web MPA is routed in `internal/web/router.go`. Templates live in `internal/web/templates`; shared CSS lives in `internal/web/static/css/style.css`.

Both surfaces call service methods. Neither surface owns business policy, persistence, or cache invalidation.

## Cache Boundary

Cache key mechanics belong behind cache abstractions, not handlers. Cache invalidation should be triggered from service/usecase code or service decorators as part of mutations. Current behavior and gaps are tracked in `docs/cache.md`.

Currently implemented runtime keys:

| Key | TTL | Invalidation |
| --- | --- | --- |
| `products:{id}` | `5m` | Product update/delete only |

Historical PPO key conventions that are not implemented unless `docs/cache.md`
says otherwise (later cache work is student-owned):

| Key | TTL | Intended Invalidation |
| --- | --- | --- |
| `products:catalog:page:{n}` | `5m` | Any product change |
| `categories:tree` | `1h` | Category CRUD |
| `sessions:{token}` | Session lifetime | Logout/token revocation |

Cache failures should not break core business behavior unless the operation explicitly requires cache consistency.
