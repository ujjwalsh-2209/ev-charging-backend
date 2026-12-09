# ADR 0002: Redis is optional, never on the critical path

**Status:** accepted

## Context

Rate limiting and live SSE updates are easier with Redis, but requiring Redis
means a cache outage takes the API down and every local demo needs another
moving part. Charger traffic itself is stateful and lives in the API process.

## Decision

- `REDIS_ADDR` is optional.
- Rate limits use a Redis fixed-window counter when Redis is configured; an
  in-memory counter is the fallback. The middleware fails open: a Redis error
  logs and permits the request instead of returning `500`.
- SSE uses `MemoryHub` for a single instance. With Redis, `RedisHub` publishes
  to `sessions:<id>` and each instance forwards updates to its own clients.
- `/ready` reports `redis: up`, `redis: down` or `redis: disabled`, but Redis
  being down does not fail readiness of the core API; the database does.

## Consequences

- A laptop demo needs only Postgres.
- Two API instances with Redis share rate-limit counters and live updates.
- Without Redis, rate limits are per process and SSE subscribers only see
  updates from the instance that served their stream.
- Losing Redis degrades (per-process limits, local-only streams) rather than
  failing. The trade-off is that a Redis outage can briefly allow more requests.
