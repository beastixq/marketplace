# Project map

The application is a Go monolith. `cmd/api` serves `/api/v2/`, Swagger at
`/swagger/` and the server-rendered MPA at `/`. `cmd/techui` is a separate HTTP
client. Both interfaces use `internal/apiclient/v2`; PostgreSQL and Redis are
server dependencies. The old v1 runtime has been removed after WebLab#3.

| Path | Responsibility |
| --- | --- |
| `cmd/api` | Server composition, HTTP and expiration worker lifecycle |
| `cmd/seed` | Demo and bulk data generation |
| `cmd/techui`, `internal/component/techui`, `internal/techui` | Console client |
| `api/openapi.yaml` | Source of truth for the 54 API operations |
| `internal/handler/v2`, `internal/api/v2` | Explicit HTTP routes, handlers, request validation and DTOs |
| `internal/apiclient/v2` | Typed shared HTTP client |
| `internal/service/v2` | Use cases, service-owned persistence ports, policies and errors |
| `internal/model` and `internal/model/v2` | Domain entities and value types |
| `internal/repository` | PostgreSQL adapter, transactions and row mapping |
| `internal/middleware`, `internal/logging` | Request logging, recovery and actor propagation |
| `internal/cache` | Redis revocation, receipt and revisioned product cache adapters |
| `internal/port`, `internal/adapter/payment` | Payment gateway contract and Mock Bank implementation |
| `internal/web` | MPA controllers, templates and CSS |
| `docker-compose.proxy.yml`, `docker-compose.balance.yml`, `config/nginx`, `config/pgadmin` | Local proxy, weighted read balancing and pgAdmin |
| `docker-compose.replication.yml`, `config/postgres` | PostgreSQL asynchronous physical standby and database-role provisioning |
| `docker-compose.mirror.yml`, `config/nginx/mirror-*.conf` | Separate mirror application pool, public prefix and primary/standby routing |
| `docker-compose.metrics.yml`, `docker-compose.monitoring.yml`, `config/monitoring` | Shared container metrics and WebLab observability, Grafana dashboards and log collection |
| `static` | Welcome page, sketches, route directory, README and status views served by NGINX |
| `scripts/testing/` | Test stand controller, container runner and result processing |
| `tests/unit/` | Python unit tests of the testing infrastructure |
| `tests/e2e/` | HTTP end-to-end tests of Marketplace |
| `tests/stand/check_proxy_routes.py`, `tests/stand/check_balance.py` | Proxy route checks and isolated balancing/role verification |
| `tests/stand/check_replication.py` | Isolated verification of physical replication, lag and read-only standby |
| `tests/stand/check_mirror.py` | Mirror routes, distribution, lag and payment checks |
| `tests/stand/check_cache_headers.py`, `tests/stand/check_monitoring.py` | HTTP cache headers, gzip and monitoring checks |
| `tests/stand/check_outage_and_lag.py` | Writer outage, recovery and natural replica lag |
| `tests/loadtest/` | Shared TAD/WebLab load-test runner, fixtures, scenarios, profiles and metrics |
| `internal/mocks/service` | Generated mocks for service tests |
| `migrations` | Goose SQL migrations |
| `tools/openapi` | Contract and real HTTP checks |
| `docs`, `WEB_labs`, `diagrams/src` | Design, coursework requirements and editable documents |

The common read and mutation rules are in [OpenAPI](../api/openapi.yaml),
[architecture](architecture.md), [order lifecycle](order-lifecycle.md),
[payments](payments.md), [cache](cache.md) and [testing](testing.md).
Historical diagrams and acceptance evidence describe their recorded revisions.
The [WebLab#3 ledger](../weblab3plan.md) records the completed dual-version lab
and subsequent v2-only cleanup. The [route table](routing.md) describes the
proxy stand, including `/legacy/` for the existing MPA. An independent SPA
belongs to WebLab#8.
