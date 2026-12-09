# EV Charging Backend

A production-shaped Go backend for an all-in-one EV charging platform for India. Drivers search charging stations, see **live connector status**, top up a wallet, start and stop a charging session on a **simulated OCPP 1.6J charger**, watch it live, and receive a correct bill and invoice.

> **Status:** stages 1–8 of the build guide are implemented: auth, stations, OCPP, sessions, billing, invoices, a ledger wallet with mock UPI payments, signed idempotent webhooks, SSE live updates, Redis-backed rate limits, background jobs, metrics, integration tests, CI and Docker.
>
> **Everything external is simulated.** Chargers are simulated (they speak real OCPP 1.6J over WebSocket), station data is fake, and the payment gateway is a local mock. No real chargers or real money are involved. The wallet is a demonstration ledger, not a licensed payment instrument.

## Contents

[Why](#why-this-project) · [Features](#features) · [Architecture](#architecture) · [Quick start](#quick-start) · [Charging demo](#charging-demo) · [Wallet and payments](#wallet-and-payments) · [Live updates](#live-updates) · [API](#api) · [OCPP](#ocpp-support) · [Billing](#billing-and-the-ledger) · [Jobs](#background-jobs) · [Security](#security) · [Tests](#tests) · [Docker](#docker) · [Limitations](#known-limitations)

## Why this project

EV drivers in India often need a separate app for each charging network. This project explores the backend of one app that lists chargers from many operators, shows their live status, and runs a complete charge-and-pay flow in one place.

The backend is built around a `ChargerProvider` interface and an OCPP gateway, so a new charger source can be added without changing the rest of the system. Today the source is a simulator. Real operators could be added later, either by pointing their chargers at the gateway or by writing an adapter for a partner API.

## Features

- **Foundation:** environment configuration with validation, PostgreSQL and Redis in Docker, SQL migrations, structured JSON logs, liveness and readiness checks, graceful shutdown
- **Auth:** signup and login with bcrypt, JWT access tokens, protected routes, user and admin roles, login/signup rate limits
- **Stations:** stations, chargers and connectors with fake seed data (several Indian cities, including two- and three-wheeler connectors); near-me search by location, radius, connector type and vehicle class
- **Live status:** an OCPP 1.6J gateway receives BootNotification, Heartbeat, StatusNotification and MeterValues, keeping connector status and sessions up to date
- **Simulator:** a program that runs many fake chargers, plugs and unplugs cars, injects faults and goes offline
- **Charging sessions:** start and stop remotely, a database-enforced state machine, one live session per connector, idempotent start requests
- **Meter values and billing:** readings arrive over OCPP, duplicates are ignored, and the running cost is computed from the tariff snapshot
- **Wallet ledger:** append-only ledger with row locks, holds per session, capture/release, refunds, and an integrity check that proves `balance = sum(ledger)`
- **Mock UPI payments:** create an order with an idempotency key, pay in a development endpoint, and receive a signed webhook; duplicate delivery credits once
- **Invoices:** one invoice per completed session, generated in the same transaction that captures the final amount; a capped bill and the capture always agree
- **Live updates:** Server-Sent Events for a session, fanned out through an in-process hub and optionally Redis for multiple API instances
- **Background jobs:** offline detector, stuck-start and silent-session reaper, payment reconciliation, ledger integrity check, OCPP log cleanup — all guarded by Postgres advisory locks
- **Observability:** structured logs with request ids, Prometheus metrics at `/metrics`, readiness at `/ready`
- **Hardening:** security headers, body-size limits, optional trusted proxies, rate limits that fail open, detached cleanup contexts, per-transaction money rules
- **Delivery:** unit and Postgres integration tests, race detector, GitHub Actions CI, multi-stage Dockerfile, full-stack Compose file, OpenAPI description and a verified Postman suite

## Architecture

```
 Client (curl / Postman / mobile app)
        |
        | REST + SSE
        v
 +---------------------- API (Go, Gin) ----------------------------+
 | auth | stations | chargers | sessions | wallet | payments        |
 | billing | invoices | admin-ready layering                        |
 |                                                                  |
 | handler -> service -> repository -> PostgreSQL                   |
 |              |                                                   |
 |              +--> wallet ledger (holds / captures / refunds)     |
 |              +--> payments (gateway interface, webhooks)        |
 |                                                                  |
 | SSE hub <-- session updates           in-process event bus        |
 |        \                                                         |
 |         +--> optional Redis pub/sub (multi-instance fan-out)      |
 |                                                                  |
 | rate limits: Redis fixed window, in-memory fallback              |
 +------------------------^-----------------------------------------+
                          | OCPP 1.6J over WebSocket
                          |
                 Charger simulator (cmd/simulator)

 +---------------------- Worker (cmd/worker) ----------------------+
 | offline detector | reaper | reconciliation | ledger check | GC   |
 | each job: Postgres advisory lock, then a transactional service    |
 +------------------------------------------------------------------+
```

A charging session touches every layer:

```
POST /sessions/start
  -> sessions service
  -> one transaction: lock connector + insert session + wallet hold
  -> provider.StartSession -> OCPP RemoteStartTransaction -> charger

charger StartTransaction -> OCPP handler -> sessions service (marks active)
charger MeterValues      -> event bus    -> sessions consumer
  -> store reading, compute running bill, publish SSE update
  -> auto-stop when the bill reaches 95% of the hold

charger StopTransaction  -> OCPP handler -> sessions service
  -> one transaction: final bill (capped at the hold), capture,
     complete session, create invoice
```

Every feature follows the same layers: **handler** (HTTP) -> **service** (business rules) -> **repository** (SQL). Handlers never run SQL, and repositories never hold business rules.

### Project structure

```
.
├── cmd/
│   ├── api/            API + OCPP gateway
│   ├── worker/         background jobs
│   ├── simulator/      fake chargers
│   └── seed/           fake stations, chargers and the demo tariff
├── internal/
│   ├── config/         environment configuration and validation
│   ├── database/       pool, DBTX interface, transaction helper
│   ├── httpx/          errors, request id, security headers, rate limits
│   ├── metrics/        Prometheus collectors and HTTP middleware
│   ├── redisx/         optional Redis client
│   ├── server/         router and wiring
│   ├── auth/           users, login, JWT, middleware
│   ├── stations/       station search and detail
│   ├── chargers/       chargers, connectors, status updates
│   ├── events/         in-process event bus
│   ├── provider/       ChargerProvider interface
│   ├── ocpp/           OCPP gateway, handlers, status mapper
│   ├── tariffs/        loads the applicable tariff
│   ├── billing/        pure cost, GST and settlement maths
│   ├── sessions/       state machine, start/stop, meter values, SSE hub
│   ├── wallet/         ledger, holds, captures, releases, integrity check
│   ├── payments/       gateway interface, mock gateway, webhooks
│   ├── invoices/       invoice records and lookup
│   ├── jobs/           runner, offline detector, reaper, reconcile, ledger check
│   └── testutil/       Postgres helper for integration tests
├── api/openapi.yaml    OpenAPI 3 description of every endpoint
├── docs/adr/           short architecture decision records
├── scripts/demo.sh     end-to-end curl demo
├── migrations/         SQL migrations 000001–000005
├── seed/               fake station data (JSON)
├── postman/            collection, environment and step-by-step runbook
├── deployments/docker/ multi-stage Dockerfile
├── .github/workflows/  CI with Postgres and Redis services
├── docker-compose.yml  local Postgres + Redis
├── docker-compose.prod.yml  full stack (migrate, api, worker, simulator, seed)
├── Makefile
└── .env.example
```

## Quick start

### Prerequisites

- Go 1.27 or newer
- Docker and Docker Compose
- `make`
- [golang-migrate](https://github.com/golang-migrate/migrate) CLI with Postgres support:

  ```bash
  go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
  ```

  Make sure `$(go env GOPATH)/bin` is on your `PATH`.

### Run it

```bash
git clone https://github.com/ujjwalsh-2209/ev-charging-backend.git
cd ev-charging-backend

cp .env.example .env
# edit .env: choose a local DB password and secrets (openssl rand -hex 32)

make up            # start PostgreSQL and Redis in Docker
make migrate-up    # create the tables
make seed          # load fake stations, chargers and the demo tariff
make run           # start the API and OCPP gateway
```

In a second terminal, start some simulated chargers. The ids must match the `external_id` values in `seed/stations.json`:

```bash
make sim                  # default speed 20
# or: go run ./cmd/simulator --url ws://localhost:8887 --ids DEL-CP-001,DEL-CP-002 --speed 5
```

Seeded chargers start `offline` with `unavailable` connectors and become available only when a simulator connects. This keeps the "start on an offline charger" test deterministic.

In a third terminal, optionally run the worker separately. When `RUN_JOBS_IN_API=true` (the development default) the API already runs the jobs, so this is only for the split deployment shape:

```bash
make worker
# set RUN_JOBS_IN_API=false in .env first if you do this
```

### Try the read-only endpoints

```bash
curl -s localhost:8080/health     # liveness
curl -s localhost:8080/ready      # database + Redis readiness
curl -s localhost:8080/metrics | head

# stations near New Delhi, then one station with live connector status
curl -s 'localhost:8080/api/v1/stations?lat=28.61&lng=77.21&radius_km=15'
curl -s localhost:8080/api/v1/stations/1
curl -s localhost:8080/api/v1/chargers/1

# sign up, log in, call a protected route
curl -s -X POST localhost:8080/api/v1/auth/signup -H 'Content-Type: application/json' \
  -d '{"name":"Asha","email":"asha@example.com","password":"Passw0rd!"}'
TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"asha@example.com","password":"Passw0rd!"}' | jq -r .token)
curl -s localhost:8080/api/v1/me -H "Authorization: Bearer $TOKEN"
```

Watch the live data change while the simulator runs:

```bash
make psql
  SELECT external_id, status, last_heartbeat_at FROM chargers;
  SELECT status, count(*) FROM connectors GROUP BY status;
  SELECT * FROM connector_status_history ORDER BY id DESC LIMIT 10;
```

Stop the simulator: after the heartbeat timeout the chargers become `offline` and their connectors `unavailable`.

## Charging demo

A session needs money in the wallet. The following flow tops up ₹1,000, pays the mock order, then starts a session. The same flow is automated in [`scripts/demo.sh`](scripts/demo.sh), which also proves the duplicate-payment, invoice and ledger invariants:

```bash
./scripts/demo.sh          # API + simulator must be running
```

```bash
# 1. Wallet starts at zero
curl -s localhost:8080/api/v1/wallet -H "Authorization: Bearer $TOKEN" | jq

# 2. Create a mock UPI order (the idempotency key makes retries safe)
ORDER=$(curl -s -X POST localhost:8080/api/v1/wallet/topup \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-topup-1' \
  -d '{"amount_paise":100000}')
echo "$ORDER" | jq
ORDER_ID=$(echo "$ORDER" | jq -r .order.gateway_order_id)

# 3. Pay it. Call this twice: the second delivery must not credit again.
curl -s -X POST "localhost:8080/api/v1/dev/payments/$ORDER_ID/pay" | jq
curl -s -X POST "localhost:8080/api/v1/dev/payments/$ORDER_ID/pay" | jq

# 4. Balance is 100000 paise
curl -s localhost:8080/api/v1/wallet -H "Authorization: Bearer $TOKEN" | jq

# 5. Find a free connector in the station detail response, then start
curl -s -X POST localhost:8080/api/v1/sessions/start \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-session-1' \
  -d '{"connector_id":1}' | jq

# 6. Watch it live (Ctrl+C to disconnect)
curl -N localhost:8080/api/v1/sessions/1/stream \
  -H "Authorization: Bearer $TOKEN"

# 7. Stop, then read the invoice and ledger
curl -s -X POST localhost:8080/api/v1/sessions/1/stop \
  -H "Authorization: Bearer $TOKEN" | jq
curl -s localhost:8080/api/v1/sessions/1/invoice \
  -H "Authorization: Bearer $TOKEN" | jq
curl -s 'localhost:8080/api/v1/wallet/transactions?limit=20' \
  -H "Authorization: Bearer $TOKEN" | jq
```

| Test | Expected |
|---|---|
| Start with the same `Idempotency-Key` twice | Same session returned, one row |
| Two users start on one connector at the same moment | One `202`, one `409` |
| Start with an empty wallet | `422 INSUFFICIENT_BALANCE` |
| Start on an offline charger | `409 CONNECTOR_UNAVAILABLE` |
| Stop twice | Second call is rejected cleanly, no double billing |
| Pay the same order twice | Wallet credited once |
| Webhook with a bad signature | `401`, wallet unchanged |
| Kill the simulator mid-session | The reaper closes and bills the session after `SESSION_SILENT_FOR` |
| `make test` / `make test-integration` | Unit and Postgres tests pass, including race tests |

### Postman collection

`postman/` contains an importable collection and environment covering auth, discovery, wallet top-up, mock payment, duplicate webhook, the full charging lifecycle, invoices, SSE notes and negative cases. It is verified end to end against Docker Postgres, Redis and the OCPP simulator.

```bash
make postman          # runs the collection with Newman
```

Latest full Docker-stack run: **51 executed requests, 100 assertions, 0 failures** (48 defined requests plus polling retries). See [`postman/README.md`](postman/README.md) for the step-by-step walkthrough, expected responses and troubleshooting.

### Configuration

Settings come from environment variables (loaded from `.env` in development). Never commit `.env`.

| Variable | Description | Default |
|---|---|---|
| `APP_ENV` | `development` or `production` | `development` |
| `APP_PORT` | API port | `8080` |
| `OCPP_PORT` | OCPP gateway port | `8887` |
| `OCPP_SHARED_SECRET` | Secret chargers use to connect (required in production) | none |
| `DB_HOST` / `DB_PORT` | Postgres address | `localhost` / `5432` |
| `DB_USER` / `DB_PASSWORD` / `DB_NAME` | Postgres credentials (required) | none |
| `JWT_SECRET` | Secret for signing tokens (required; at least 32 chars in production) | none |
| `JWT_TTL_MINUTES` | Token lifetime | `60` |
| `REDIS_ADDR` | Redis address; empty keeps Redis optional | `localhost:6379` in `.env.example` |
| `SESSION_HOLD_PAISE` | Amount held when a session starts, in paise | `20000` (₹200) |
| `PAYMENT_GATEWAY` | Gateway adapter; only `mock` is implemented | `mock` |
| `MOCK_WEBHOOK_SECRET` | HMAC secret for mock webhooks; must be changed in production | dev value |
| `RUN_JOBS_IN_API` | Run background jobs inside the API process | `true` |
| `TRUSTED_PROXIES` | Comma-separated proxy CIDRs allowed to set `X-Forwarded-For` | empty |
| `STUCK_START_AFTER` | Reaper threshold for pending/starting sessions | `60s` |
| `SESSION_SILENT_FOR` | Reaper threshold for sessions with no meter values | `10m` |
| `RECONCILE_AFTER` | Reconcile payments pending longer than this | `15m` |

### Make commands

| Command | What it does |
|---|---|
| `make up` / `make down` | Start or stop Postgres and Redis (data is kept) |
| `make run` | Run the API and OCPP gateway |
| `make worker` | Run background jobs as a separate process |
| `make seed` | Load fake stations, chargers and the demo tariff (safe to run repeatedly) |
| `make sim` | Start two simulated chargers (`SIM_SPEED=2 make sim` for a slower demo) |
| `make postman` | Run the Postman collection with Newman (API + simulator must be running) |
| `make test` / `make test-race` | Unit tests, with or without the race detector |
| `make test-integration` | Create `evtest`, migrate it, and run Postgres integration tests |
| `make openapi-lint` | Validate the OpenAPI description with Redocly |
| `make migrate-up` / `make migrate-down` | Apply all migrations or roll back the last one |
| `make psql` | Open a `psql` shell in the database container |
| `make docker-up` / `make docker-down` | Run the full stack in Docker |
| `make docker-build` | Build the application image |

To reset the database completely (this deletes all data): `docker compose down -v`.

## Wallet and payments

The wallet is an append-only ledger, not a mutable balance. Every change locks the wallet row (`SELECT ... FOR UPDATE`), checks the rules, writes a ledger row with a unique idempotency key, and updates the materialised totals in the same transaction.

| Entry | Balance | Held | When |
|---|---|---|---|
| `topup` | `+amount` | — | A verified payment succeeded |
| `hold` | — | `+amount` | A session starts |
| `capture` | `-final` | `-hold` | A session completes; `final` is capped at the hold |
| `hold_release` | — | `-hold` | A start fails or a zero-cost session ends |
| `refund` | `+amount` | — | An operator refund |

Rules the code and database enforce:

1. `available = balance - held`; a hold requires `available >= amount`.
2. A capture or release always refers to a hold for the same session.
3. Every ledger row has a unique idempotency key, so a retry cannot double-charge.
4. The ledger is never edited; mistakes are fixed with a reversing entry.
5. `wallets.balance_paise` must equal the sum of its ledger rows. The `ledger-check` job tests this hourly and exposes `ledger_mismatch_total`.

Payments are behind a `Gateway` interface (`CreateOrder`, `VerifyWebhook`, `GetOrderStatus`). The mock gateway is deterministic and local. A real gateway (Razorpay/PhonePe test mode, for example) would be another adapter; no real money is handled here.

The webhook flow is deliberately small and strict: verify the HMAC over the **raw body**, insert `webhook_events` with `ON CONFLICT DO NOTHING`, then update the payment and credit the wallet in the same transaction. A duplicate delivery returns `200` and changes nothing. A bad signature is `401`. An amount mismatch is `400` and changes nothing.

The payments reconciliation job asks the gateway for orders stuck in `created`/`pending`, then applies the same idempotent credit path used by webhooks. This closes the gap when a webhook is lost.

## Live updates

`GET /api/v1/sessions/{id}/stream` checks ownership, sends the current session snapshot, then streams meter updates as Server-Sent Events:

```
data: {"session":{...},"type":"snapshot"}

data: {"session_id":2,"status":"active","energy_wh":166,"power_w":40021,"cost_paise":353,"at":"..."}
```

A keep-alive comment is written every 15 seconds. Slow subscribers drop updates instead of blocking the meter consumer; the next update supersedes the dropped one. With `REDIS_ADDR` set, `RedisHub` publishes each update to `sessions:<id>` and every API instance forwards it to its own SSE clients. Without Redis, a single in-process `MemoryHub` is used.

Try it with `curl -N` while a simulated charge runs. The server must not leak the goroutine after Ctrl+C; the handler returns on request-context cancellation and the hub removes the subscriber.

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/health` | none | Liveness |
| GET | `/ready` | none | Readiness (Postgres, Redis) |
| GET | `/metrics` | none | Prometheus metrics |
| POST | `/api/v1/auth/signup` | none | Create an account |
| POST | `/api/v1/auth/login` | none | Log in and receive a JWT |
| GET | `/api/v1/me` | user | Current user |
| GET | `/api/v1/stations` | none | Search near a location |
| GET | `/api/v1/stations/{id}` | none | Station with chargers and live connector status |
| GET | `/api/v1/chargers/{id}` | none | One charger with its connectors |
| POST | `/api/v1/sessions/start` | user | Start a session (requires `Idempotency-Key`) |
| POST | `/api/v1/sessions/{id}/stop` | user | Ask the charger to stop |
| GET | `/api/v1/sessions/{id}` | user | Session details and running cost |
| GET | `/api/v1/sessions` | user | Session history, newest first |
| GET | `/api/v1/sessions/{id}/stream` | user | SSE live updates |
| GET | `/api/v1/sessions/{id}/invoice` | user | Invoice for a completed session |
| GET | `/api/v1/wallet` | user | Balance, held and available |
| GET | `/api/v1/wallet/transactions` | user | Ledger page, newest first |
| POST | `/api/v1/wallet/topup` | user | Create a mock UPI order (requires `Idempotency-Key`) |
| POST | `/api/v1/payments/webhook` | HMAC | Payment gateway webhook |
| POST | `/api/v1/dev/payments/{order_id}/pay` | dev only | Complete a mock order |

The full request/response contract is in [`api/openapi.yaml`](api/openapi.yaml). View it with Swagger Editor, Redoc, or `npx @redocly/cli preview-docs api/openapi.yaml`.

Station search parameters: `lat` and `lng` (required), `radius_km` (default 10, max 100), `connector_type` (`CCS2`, `TYPE2`, `CHADEMO`, `GBT`, `TYPE1`), `vehicle_class` (`car`, `two_three_wheeler`), `limit` (default 20, max 50).

Errors use one shape:

```json
{ "error": { "code": "INVALID_REQUEST", "message": "...", "request_id": "..." } }
```

Common codes: `INVALID_REQUEST` (400), `UNAUTHORIZED` (401), `INVALID_CREDENTIALS` (401), `FORBIDDEN` (403), `NOT_FOUND` (404), `EMAIL_TAKEN` (409), `CONNECTOR_BUSY` (409), `CONNECTOR_UNAVAILABLE` (409), `INVALID_STATE` (409), `INSUFFICIENT_BALANCE` (422), `RATE_LIMITED` (429), `INTERNAL` (500), `PROVIDER_FAILED` (502), `GATEWAY_FAILED` (502), `INVALID_SIGNATURE` (401), `AMOUNT_MISMATCH` (400).

## OCPP support

Protocol: OCPP 1.6J over WebSocket. Every message is also logged to the `ocpp_messages` table for debugging; the cleanup job keeps seven days.

| Message from charger | What the backend does |
|---|---|
| BootNotification | Marks the charger online and sets the heartbeat interval; rejects unknown chargers |
| Heartbeat | Updates the last-seen time |
| StatusNotification | Maps the OCPP status and updates the connector, keeping a history |
| Authorize | Accepts an id tag only if it belongs to a live session |
| StartTransaction | Marks the session active and returns the transaction id |
| MeterValues | Publishes normalized meter events for the sessions consumer |
| StopTransaction | Produces the final bill and invoice, then completes the session |

Messages to the charger: `RemoteStartTransaction` and `RemoteStopTransaction`.

Connector statuses follow OCPP 1.6:

| Status | Meaning |
|---|---|
| `available` | Free, no car connected |
| `preparing` | Car plugged in, charging not started |
| `charging` | Energy is flowing |
| `suspended_ev` / `suspended_evse` | Paused by the car or by the charger |
| `finishing` | Session ended, cable still connected |
| `reserved` | Held for a user (not implemented yet) |
| `unavailable` | Out of service (also used when a charger goes offline) |
| `faulted` | Error reported by the charger |

## Billing and the ledger

- Money is stored as `BIGINT` **paise** and energy as `BIGINT` **Wh**; there is no floating-point money.
- The tariff is copied into `sessions.tariff_snapshot` when the session starts, so later price changes never alter an old bill.
- Each interval between two meter readings is priced at the rate in force in **IST** when the interval began. Overnight windows (22:00 to 06:00) are supported.
- Energy is summed in paise×Wh and rounded once at the end, so small readings do not drift.
- GST is a separate invoice line (`18%` in the demo tariff; the rate is configuration).
- The seed creates a global demo tariff: ₹18/kWh normally, ₹14/kWh from 22:00 to 06:00, GST 18%.
- A session holds ₹200 by default. The running bill auto-stops the session at 95% of the hold.
- If the charger's final meter reading overshoots the hold, the customer is charged the hold. The invoice is **settled** to the same amount, with its lines scaled proportionally, so the invoice total, the ledger capture and the session amount always agree.
- Invoice numbers use a simple unique series such as `EV-2026-000123`. Real GST invoicing has stricter numbering rules; this project says so openly.

## Background jobs

The API runs these in development (`RUN_JOBS_IN_API=true`). In production run `cmd/worker`; each job takes a Postgres advisory lock, so running two workers never runs a job twice at the same time.

| Job | Every | What it does |
|---|---|---|
| offline detector | 30s | Chargers with no heartbeat for 90s become `offline`; idle connectors `unavailable` |
| session reaper | 30s | Pending/starting over `STUCK_START_AFTER` fail and release the hold; live sessions with no meter values for `SESSION_SILENT_FOR` are billed and closed |
| payment reconciliation | 5m | Asks the gateway about orders pending longer than `RECONCILE_AFTER` and applies the idempotent credit |
| ledger check | 1h | Verifies every wallet balance against its ledger; logs and counts mismatches |
| cleanup | 24h | Deletes OCPP messages older than seven days |

The reaper calls service methods (`FailStuckStart`, `ForceClose`), never raw SQL on money. `ForceClose` reuses the normal completion path, so billing, capture and the invoice are identical to a charger-initiated stop.

## Security

- Passwords are bcrypt hashes; JWTs are signed with `JWT_SECRET` and expire after `JWT_TTL_MINUTES`.
- Login and signup are limited to 10 requests per minute per client; authenticated routes to 120 per minute per user. Redis backs the counters when configured, and the in-memory fallback means a Redis outage cannot take the API down (fail open).
- Webhooks are authenticated by HMAC over the raw body, compared in constant time. The body is capped at 1 MiB.
- Request bodies are capped at 1 MiB globally; JSON decoding rejects unknown shapes through Gin binding.
- Security headers are set on every response; HSTS is added in production.
- `X-Forwarded-For` is ignored unless `TRUSTED_PROXIES` lists the proxy. This prevents clients from spoofing their IP to bypass rate limits.
- Production configuration refuses the development JWT/webhook secrets and requires a long `JWT_SECRET`.
- Remote commands and failure cleanup use detached contexts with a timeout, so a client disconnect cannot leave a hold stuck.

## Tests

```bash
make test                 # unit tests, no external services
make test-race            # unit tests with the race detector
make test-integration     # Postgres integration tests (creates evtest)
```

Integration tests use a real Postgres and cover the money paths that matter:

- ledger top-up/hold/capture, insufficient balance, duplicate hold, and 10 concurrent holds that must never overdraw
- duplicate webhooks delivered in parallel credit exactly once
- bad signature and amount mismatch change nothing
- stuck-start release and reaper force-close billing
- invoice totals equal captures
- ledger integrity after every run

CI runs `gofmt`, `go vet`, `go build`, `go test -race -tags integration -p 1 ./...` against Postgres and Redis services, and `make openapi-lint`. See [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

## Docker

Local development uses `docker-compose.yml` (Postgres and Redis only) so the Go binaries run on the host.

The full stack is `docker-compose.prod.yml`:

```bash
make docker-up       # build the image, migrate, start api, worker and simulator
docker compose -f docker-compose.yml -f docker-compose.prod.yml run --rm seed
```

The image is a multi-stage build ending in distroless, running as a non-root user. The same image contains `api`, `worker`, `simulator` and `seed`; Compose chooses the entry point.

## Known limitations

- The payment gateway is a local mock. No real money and no real gateway account are involved. The ledger is a demonstration, not a licensed wallet.
- The OCPP gateway runs inside the API process. Splitting it into its own service is an architecture upgrade, not a feature this project needs yet.
- Charger authentication uses one shared development secret, not per-charger credentials. Do not expose the OCPP port to the internet.
- Reservations, notifications/outbox and admin/operator endpoints are not built. The design leaves room for them (see the build guide).
- Session SSE is per-session. A station-level stream would need new topics.
- Invoice numbering is simple. Real GST invoicing needs a registered series and legal review.
- The in-memory event bus and charger registry mean the OCPP side is single-instance unless the gateway is split. Redis is used for live-update fan-out and rate limits, not for charger routing yet.

## Roadmap

- [x] **Stage 1:** Foundation: config, Postgres in Docker, migrations, `/health`
- [x] **Stage 2:** Auth: signup, login, JWT, roles
- [x] **Stage 3:** Stations, chargers, connectors, fake seed data, near-me search
- [x] **Stage 4:** Provider layer, OCPP gateway, charger simulator, live status
- [x] **Stage 5:** Charging sessions, tariffs, billing, invoices
- [x] **Stage 6:** Wallet ledger, mock UPI top-up, signed idempotent webhooks, reconciliation
- [x] **Stage 7:** SSE live updates, Redis, background jobs, rate limiting, hardening
- [x] **Stage 8:** Integration tests, CI, Docker image, OpenAPI docs, full-stack Compose
- [ ] **Next:** reservations, notifications/outbox, admin endpoints, split OCPP gateway, real gateway adapter

## What is real and what is simulated

| Part | In this project |
|---|---|
| Station locations and details | Fake seed data |
| Chargers | Simulated, speaking real OCPP 1.6J |
| Billing, ledger and invoices | Real maths and transaction rules on simulated energy and money |
| Payments | Mock gateway with real HMAC webhook verification |
| Wallet | A demonstration ledger, not a licensed payment instrument |

## About

Built by [@ujjwalsh-2209](https://github.com/ujjwalsh-2209) as a learning project to go deeper on backend engineering in Go: concurrency, transactions and protocols. I use AI tools as a tutor and code reviewer while building, and I write and test the code myself.
