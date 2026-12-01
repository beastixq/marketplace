# API contract

The only supported JSON API is `/api/v2`. [OpenAPI 3.1](../api/openapi.yaml)
is authoritative for all 51 operations, DTOs, errors and authorization. The server
serves the same YAML through `/swagger/openapi.yaml` and Swagger UI at `/swagger/`.
See [scenario mapping and design](openapi-spec.md) for the WebLab#2 decisions.

- Authenticate with `POST /api/v2/tokens`, then `Authorization: Bearer <jwt>`.
- Lists return `items`, `page`, `limit`, `has_more`.
- Mutations use explicit DTOs; PATCH uses `application/merge-patch+json`.
- Errors use `application/problem+json`.
- Checkout requires a plain UUID `Idempotency-Key`; results are retained for 24 hours.
- Product mutations use `If-Match` with the appropriate managed ETag.
- Order reads include recorded address snapshots for new orders and live addresses
  for historical orders that have no snapshot.

The old `/api/v1` routes are removed. Their historical implementation and tests
are available in Git at `3546ef1` (completed WebLab#3 before cleanup). New API
clients and tests use the canonical v2 contract. Historical coursework evidence
is not a description of currently supported routes.
