# Cache and token revocation

PostgreSQL is authoritative for products, orders and checkout results. Redis
stores caches and the v2 JWT blocklist. Blocklist checks are an authentication
dependency; they have different failure semantics from ordinary cache reads.

## Wiring and persistence

`cmd/api` creates bounded v2 Redis adapters regardless of `redis.enabled`.
That flag controls only the preserved legacy product cache. Redis must be
available for protected v2 requests. `redis.operation_timeout` defaults to two
seconds; requests also carry their caller context. The Compose Redis service
has a persistent volume, AOF with `appendfsync always`, and `noeviction` so
revocation keys are not silently evicted. A successful logout is stored until
JWT expiry. Destroying the Redis volume loses that blocklist; a fresh stand must
also discard its old sessions rather than trust an empty replacement store.

TUI and MPA do not connect Redis themselves; they call v2 over HTTP.

## Implemented keys

| Key | Lifetime | Semantics |
| --- | --- | --- |
| `products:{id}` | 5 minutes | Legacy product cache, deliberately unchanged. |
| `v2:revoked:{jti}` | Remaining JWT lifetime | V2 authentication rejects this token; v1 intentionally ignores the blocklist. |
| `v2:checkout:{digest}` | Remaining part of 24 hours after completion | Digest scopes buyer ID and normalized UUID; caches the committed checkout receipt. |
| `v2:products:{database_digest}:{id}:{revision}` | 5 minutes | Complete domain aggregate for exactly one product revision. |

Database identity is hashed for the v2 product namespace; the configured DSN
itself is never placed in a key. Separate databases sharing Redis use separate
product namespaces. When replacing an entire database with a fresh dataset at
the same identity, clear only that stand's product namespace or use a new
identity; do not flush a shared Redis instance.

## V2 correctness

Before using a product cache entry, the service reads current revision and
deleted state from PostgreSQL. A hit must match ID/revision and be active.
A miss, malformed entry or Redis error falls back to the coherent database
aggregate. The returned aggregate is published under its own revision, so an
older concurrent fill cannot replace a newer revision. Old keys expire.
Services choose public/managed visibility after loading the aggregate; HTTP
DTOs and actor-specific views are not cached. Internal mutation, review,
history and transactional paths keep direct database reads. No FOR UPDATE
read is cached. This design is verified for consistency, not claimed faster
without measurements.

Checkout commits the normalized request and immutable result to PostgreSQL in
the same transaction as reserve/split. Cache publication happens after commit.
A lost cache write cannot reverse the business result; a later request recovers
from the database receipt before looking for the consumed cart. Replay does
not extend the 24-hour window. A database transaction guard, not a Redis lease,
controls concurrent execution of the same key.

If revoked-JWT lookup fails, a protected v2 operation returns a server error.
It never treats an unavailable blocklist as proof that a token is valid.
Logout does not report success if revocation storage fails.

## Preserved legacy limitations

Legacy `ProductRepoCache` still invalidates only update/delete, including its
pre-commit timing. Stock/reserve and review changes may leave `products:{id}`
stale until TTL. These known v1 defects were explicitly retained. The fresh v2
metadata path and separate cache do not depend on legacy entries.

Catalog, category-tree and session-object caches remain unimplemented. Redis
Cluster, automatic failover and cache performance tuning are outside this lab.
Key mechanics remain in adapters behind service-owned ports; HTTP handlers and
UI controllers do not invalidate cache.
