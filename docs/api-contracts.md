# API Contracts

This file is the preserved **v1 inventory**. Its URLs, DTOs and known defects
remain available. Canonical v2 behavior is defined by [OpenAPI](../api/openapi.yaml),
served by Swagger at `/swagger/`, and implemented through separate v2 usecases.
TUI/MPA use v2; [compatibility and checks](../weblab3plan.md) describe the shared
database, common JWT and deliberately v2-only revocation/live-role guarantees.

This is the current PPO implementation inventory, checked against
`internal/handler/router.go`. It is not the approved OpenAPI 3.1+ YAML required
by WebLab#2, nor evidence of contract-test coverage from WebLab#3. The external REST contract was derived from accepted WebLab#1 scenarios and
decisions; update this inventory when the v1 implementation changes.

WebLab#2 produced a checked [OpenAPI 3.1.0 contract for `/api/v2`](../api/openapi.yaml),
finally accepted by the student on 2026-11-10.
[Design, scenario mapping, checks and the WebLab#3 handoff](openapi-spec.md) explain
the intentional differences. Contract acceptance does not replace runtime checks or authorize new Git changes;
the Go server now implements `/api/v2` through separate usecases while preserving
`/api/v1` and its existing error/DTO conventions. Swagger documents v2 only.

The v2 design uses canonical products/users/sellers/reviews resources and one
role-scoped `/orders` list. Product GET selects public or managed fields by
rights, without turning a seller's global catalog into an own-only list.
Review creation is `POST /products/{product_id}/reviews`; `/me` profile aliases
are GET-only. The new immutable checkout address snapshot is documented in
[ADR-3](ADR.md#adr-3-фиксировать-снимок-адреса-при-оформлении-v2).
These decisions are implemented in WebLab#3; all routes below describe preserved v1.
V2 lists use `items`, `page`, `limit`, `has_more`. User `search` matches email or
full_name; category `search` matches name or description. Product search uses
`name` and matches product name. These parameter names are not aliases.
Checkout sends `Idempotency-Key` as a plain UUID without surrounding double quotes.
Order reads and status PATCH return `OrderRead` (strict `Order` or `LegacyOrder`
according to order policy); checkout returns strict `Order` objects only.

## Base Contract

The JSON API is mounted under:

```text
/api/v1
```

Requests and responses use JSON. Error responses use:

```json
{"error":"message"}
```

Authenticated endpoints expect a bearer token:

```http
Authorization: Bearer <jwt>
```

Public web pages are separate from the JSON API and are routed from `internal/web/router.go`.

## Status Code Conventions

Use `net/http` constants in code.

| Status | Use |
| --- | --- |
| `200 OK` | Successful read or mutation with a body. |
| `201 Created` | Resource created. |
| `204 No Content` | Successful mutation with no response body. |
| `400 Bad Request` | Bad input, invalid query params, empty cart, invalid quantity. |
| `401 Unauthorized` | Missing/invalid auth or wrong password. |
| `403 Forbidden` | Role/ownership/permission failure. |
| `404 Not Found` | Missing resource. |
| `409 Conflict` | Domain conflict such as duplicate email/review, review before delivery, invalid order state, stock conflict. |
| `410 Gone` | Expired payment. |
| `422 Unprocessable Entity` | Payment declined or amount mismatch. |
| `500 Internal Server Error` | Unexpected internal failure. |

Service error mapping lives in `internal/handler/service_error.go`.

## Public Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/auth/register` | Register buyer or seller user. |
| `POST` | `/api/v1/auth/login` | Login and receive token. |
| `POST` | `/api/v1/payments/callback/mock-bank` | Mock bank callback. |
| `GET` | `/api/v1/products` | Catalog listing. |
| `GET` | `/api/v1/products/{id}` | Product details. |
| `GET` | `/api/v1/products/{id}/price-history` | Product price history. |
| `GET` | `/api/v1/products/{id}/reviews` | Product reviews. |
| `GET` | `/api/v1/categories` | Category list/tree. |
| `GET` | `/api/v1/sellers/{id}` | Seller profile. |
| `GET` | `/api/v1/sellers/{id}/stats` | Seller statistics. |

## Authenticated User Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/auth/logout` | Revoke current session/token when blocklist is available. |
| `GET` | `/api/v1/users/me` | Current user profile. |
| `PATCH` | `/api/v1/users/me` | Update current user profile. |
| `DELETE` | `/api/v1/users/me` | Delete current account. |
| `PATCH` | `/api/v1/users/me/password` | Change password. |

## Buyer Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/addresses` | List own addresses. |
| `POST` | `/api/v1/addresses` | Create address. |
| `PATCH` | `/api/v1/addresses/{id}` | Update own address. |
| `DELETE` | `/api/v1/addresses/{id}` | Delete own address. |
| `GET` | `/api/v1/cart` | Get draft cart. |
| `POST` | `/api/v1/cart/items` | Add cart item. |
| `PATCH` | `/api/v1/cart/items/{id}` | Update cart item quantity. |
| `DELETE` | `/api/v1/cart/items/{id}` | Remove cart item. |
| `GET` | `/api/v1/orders` | List own orders. |
| `GET` | `/api/v1/orders/{id}` | Get own order. |
| `GET` | `/api/v1/orders/{id}/items` | Get order items. |
| `POST` | `/api/v1/orders` | Checkout cart. |
| `POST` | `/api/v1/orders/{id}/payment-link` | Create payment link. |
| `POST` | `/api/v1/orders/{id}/cancel` | Cancel order before shipped. |
| `POST` | `/api/v1/reviews` | Create review for product in the current buyer's delivered order. |
| `PATCH` | `/api/v1/reviews/{id}` | Update own review. |

## Seller Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/sellers` | Create own seller profile. |
| `PATCH` | `/api/v1/sellers/{id}` | Update own seller profile. |
| `DELETE` | `/api/v1/sellers/{id}` | Delete own seller profile. |
| `GET` | `/api/v1/sellers/me/orders` | List orders relevant to seller. |
| `POST` | `/api/v1/orders/{id}/ship` | Mark own paid order as shipped. |
| `POST` | `/api/v1/orders/{id}/deliver` | Mark own shipped order as delivered. |

## Seller Or Admin Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/products` | Create product. |
| `PATCH` | `/api/v1/products/{id}` | Update product. |
| `DELETE` | `/api/v1/products/{id}` | Delete product. |

## Buyer Or Admin Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `DELETE` | `/api/v1/reviews/{id}` | Delete review. Buyer deletes own review; admin moderates. |

## Admin Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/admin/users` | List users. |
| `GET` | `/api/v1/admin/users/{id}` | Get user by ID. |
| `PATCH` | `/api/v1/admin/users/{id}` | Update user. |
| `DELETE` | `/api/v1/admin/users/{id}` | Delete user. |
| `PATCH` | `/api/v1/admin/sellers/{id}` | Update seller profile. |
| `DELETE` | `/api/v1/admin/sellers/{id}` | Delete seller profile. |
| `POST` | `/api/v1/categories` | Create category. |
| `PATCH` | `/api/v1/categories/{id}` | Update category. |
| `DELETE` | `/api/v1/categories/{id}` | Delete category. |

## Contract Maintenance

When adding or changing an endpoint:

- Update route registration in `internal/handler/router.go`.
- Add request validation at the handler boundary.
- Keep business rules in service.
- Add/update DTOs in `internal/handler/dto.go` when response shape changes.
- Update service error mapping when introducing a new public error.
- Update this document and any relevant `.http` request examples.
