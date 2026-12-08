# EV Charging Backend

A Go backend for an all-in-one EV charging platform for India. Search charging stations, see **live connector status**, start and stop a charging session on a **simulated OCPP 1.6J charger**, and receive a correct bill and invoice.

> **Status:** work in progress, built one stage at a time. Stages 1 to 5 are done. Wallet, UPI payments, live SSE updates and background jobs come next (see the [roadmap](#roadmap)).
>
> **Everything external is simulated.** Chargers are simulated (they speak real OCPP 1.6J over WebSocket), station data is fake, and no real chargers or real money are involved.

## Contents

[Why](#why-this-project) · [Features](#features-stages-1-to-5) · [Architecture](#architecture) · [Quick start](#quick-start) · [Charging demo](#charging-demo) · [API](#api) · [OCPP](#ocpp-support) · [Billing](#tariffs-and-billing) · [Design choices](#design-choices) · [Limitations](#known-limitations) · [Roadmap](#roadmap)

## Why this project

EV drivers in India often need a separate app for each charging network. This project explores the backend of one app that lists chargers from many operators, shows their live status, and runs a complete charge-and-pay flow in one place.

The backend is built around a `ChargerProvider` interface and an OCPP gateway, so a new charger source can be added without changing the rest of the system. Today the source is a simulator. Real operators could be added later, either by pointing their chargers at the gateway or by writing an adapter for a partner API.

## Features (stages 1 to 5)

- **Foundation:** configuration from environment variables, PostgreSQL in Docker, SQL migrations, structured JSON logs, health check, graceful shutdown
- **Auth:** signup and login with bcrypt, JWT access tokens, protected routes, user and admin roles
- **Stations:** stations, chargers and connectors with fake seed data (several Indian cities, including two- and three-wheeler connectors); near-me search by location, radius, connector type and vehicle class
- **Live status:** an OCPP 1.6J gateway receives BootNotification, Heartbeat and StatusNotification and keeps connector status up to date, with a status history
- **Simulator:** a program that runs many fake chargers, plugs and unplugs cars, injects faults and goes offline
- **Offline detection:** chargers that stop sending heartbeats are marked offline automatically
- **Out-of-order safe:** a status update is applied only if it is newer than the stored one
- **Charging sessions:** start and stop remotely, a database-enforced state machine, one live session per connector, idempotent start requests
- **Meter values:** readings arrive over OCPP, duplicates are ignored, and the running cost is computed from the tariff snapshot
- **Tariffs and billing:** per-kWh pricing with IST time-of-day rules, service fee, idle fee, GST as a separate line, integer paise maths
- **Invoices:** one invoice per completed session with numbered lines, generated in the same transaction that captures the final amount

## Architecture

```
 Client (curl / Postman / future mobile app)
        |
        | REST
        v
 +---------------------- Core API (Go, Gin) -----------------------+
 |  auth | stations | chargers | sessions | billing | invoices     |
 |                                                                 |
 |  handler -> service -> repository -> PostgreSQL                 |
 |                                                                 |
 |  Event bus (in process)        Offline detector (background)    |
 |        ^                                                        |
 |  OCPP gateway (WebSocket server, OCPP 1.6J)                     |
 +------------------------^----------------------------------------+
                          | OCPP over WebSocket
                          |
                 Charger simulator (cmd/simulator)
                 several fake chargers, each its own goroutine
```

A charging session touches all the layers:

```
POST /sessions/start
  -> sessions service
  -> lock connector + insert session + wallet hold (one transaction)
  -> provider.StartSession -> OCPP RemoteStartTransaction -> charger

charger StartTransaction -> OCPP handler -> sessions service (marks active)
charger MeterValues      -> event bus    -> sessions consumer (running cost)
charger StopTransaction  -> OCPP handler -> sessions service
  -> calculate final bill, capture hold, complete session, create invoice
```

Every feature follows the same layers: **handler** (HTTP) -> **service** (business rules) -> **repository** (SQL). Handlers never run SQL, and repositories never hold business rules.

### Project structure

```
.
├── cmd/
│   ├── api/            API and OCPP gateway entry point
│   ├── simulator/      fake chargers
│   └── seed/           loads fake stations, chargers and the demo tariff
├── internal/
│   ├── config/         environment configuration
│   ├── database/       connection pool, DBTX interface, transaction helper
│   ├── httpx/          error format and middleware
│   ├── server/         router and wiring
│   ├── auth/           users, login, JWT, middleware
│   ├── stations/       stations and near-me search
│   ├── chargers/       chargers, connectors, status updates
│   ├── events/         in-process event bus
│   ├── provider/       ChargerProvider interface
│   ├── ocpp/           OCPP gateway, handlers, status mapper
│   ├── tariffs/        loads the applicable tariff
│   ├── billing/        pure cost and GST maths
│   ├── sessions/       state machine, start/stop, meter values, consumer
│   ├── invoices/       invoice records and lookup
│   └── jobs/           offline detector
├── migrations/         SQL migrations
├── seed/               fake station data (JSON)
├── docker-compose.yml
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

make up            # start PostgreSQL in Docker
make migrate-up    # create the tables
make seed          # load fake stations, chargers and the demo tariff
make run           # start the API and OCPP gateway
```

In a second terminal, start some simulated chargers. The ids must match the `external_id` values in `seed/stations.json`:

```bash
go run ./cmd/simulator --url ws://localhost:8887 --ids DEL-CP-001,DEL-CP-002 --speed 20
```

### Try the read-only endpoints

```bash
# health
curl -s localhost:8080/health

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

Start a session on a connector that is `available` or `preparing`. The simulator rotates between those states; `GET /api/v1/stations/1` shows the current status. Use the connector id from that response.

```bash
# start (the Idempotency-Key makes retries safe)
curl -s -X POST localhost:8080/api/v1/sessions/start \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-1' \
  -d '{"connector_id":1}' | jq

# while charging: repeat to watch energy and current cost grow
curl -s localhost:8080/api/v1/sessions/1 -H "Authorization: Bearer $TOKEN" | jq

# stop
curl -s -X POST localhost:8080/api/v1/sessions/1/stop \
  -H "Authorization: Bearer $TOKEN" | jq

# final invoice
curl -s localhost:8080/api/v1/sessions/1/invoice \
  -H "Authorization: Bearer $TOKEN" | jq

# history
curl -s 'localhost:8080/api/v1/sessions?limit=10' \
  -H "Authorization: Bearer $TOKEN" | jq
```

| Test | Expected |
|---|---|
| Start with the same `Idempotency-Key` twice | Same session returned, one row |
| Two users start on one connector at the same moment | One `202`, one `409` |
| Start on an offline charger | `409` |
| Stop twice | Second call is rejected cleanly, no double billing |
| Kill the simulator mid-session | Session stays live; a bill is produced when it reconnects or when the stage 7 reaper closes it |
| `make test` | Billing, state and handler tests pass |

### Configuration

Settings come from environment variables (loaded from `.env` in development). Never commit `.env`.

| Variable | Description | Default |
|---|---|---|
| `APP_ENV` | `development` or `production` | `development` |
| `APP_PORT` | API port | `8080` |
| `OCPP_PORT` | OCPP gateway port | `8887` |
| `OCPP_SHARED_SECRET` | Secret chargers use to connect (development) | none |
| `DB_HOST` / `DB_PORT` | Postgres address | `localhost` / `5432` |
| `DB_USER` / `DB_PASSWORD` / `DB_NAME` | Postgres credentials (required) | none |
| `JWT_SECRET` | Secret for signing tokens (required) | none |
| `JWT_TTL_MINUTES` | Token lifetime | `60` |
| `SESSION_HOLD_PAISE` | Amount held when a session starts, in paise | `20000` (₹200) |

### Make commands

| Command | What it does |
|---|---|
| `make up` / `make down` | Start or stop the containers (data is kept) |
| `make run` | Run the API and OCPP gateway |
| `make seed` | Load fake stations, chargers and the demo tariff (safe to run repeatedly) |
| `make sim` | Start two simulated chargers |
| `make test` / `make test-race` | Run tests, with or without the race detector |
| `make migrate-up` / `make migrate-down` | Apply all migrations or roll back the last one |
| `make psql` | Open a `psql` shell in the database container |

To reset the database completely (this deletes all data): `docker compose down -v`.

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/health` | none | Service and database health |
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
| GET | `/api/v1/sessions/{id}/invoice` | user | Invoice for a completed session |

Station search parameters: `lat` and `lng` (required), `radius_km` (default 10, max 100), `connector_type` (`CCS2`, `TYPE2`, `CHADEMO`, `GBT`, `TYPE1`), `vehicle_class` (`car`, `two_three_wheeler`), `limit` (default 20, max 50).

Errors use one shape:

```json
{ "error": { "code": "INVALID_REQUEST", "message": "...", "request_id": "..." } }
```

## OCPP support

Protocol: OCPP 1.6J over WebSocket. Every message is also logged to the `ocpp_messages` table for debugging.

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
| `reserved` | Held for a user |
| `unavailable` | Out of service (also used when a charger goes offline) |
| `faulted` | Error reported by the charger |

## Tariffs and billing

- Money is stored as `BIGINT` **paise** and energy as `BIGINT` **Wh**; there is no floating-point money.
- The tariff is copied into `sessions.tariff_snapshot` when the session starts, so later price changes never alter an old bill.
- Each interval between two meter readings is priced at the rate in force in **IST** when the interval began. Overnight windows (22:00 to 06:00) are supported.
- Energy is summed in paise×Wh and rounded once at the end, so small readings do not drift.
- GST is a separate invoice line (`18%` in the demo tariff; the rate is configuration).
- The seed creates a global demo tariff: ₹18/kWh normally, ₹14/kWh from 22:00 to 06:00, GST 18%.
- A session holds ₹200 by default. Stage 5 uses a no-op wallet; stage 6 replaces it with the ledger.
- Invoice numbers use a simple unique series such as `EV-2026-000123`. Real GST invoicing has stricter numbering rules; this project says so openly.

## Design choices

- **Provider interface.** The rest of the system never knows OCPP exists. Only the gateway and its mapper do.
- **Database enforces the important rules.** A partial unique index guarantees one live session per connector; `CHECK`, `UNIQUE` and foreign keys protect the rest even if the code has a bug.
- **Transactions around money and state.** Connector lock, session insert and hold commit together; bill, capture, completion and invoice commit together.
- **Compare-and-set transitions.** Every session status change names the state it expects, so duplicate or out-of-order charger messages cannot corrupt a session.
- **Idempotency.** Client start requests are unique per `(user, Idempotency-Key)`; meter readings are unique per `(session, timestamp)`; a repeated StopTransaction returns without billing twice.
- **Out-of-order safe.** A status update is applied only if it is newer than the stored one.
- **Pool or transaction.** Repositories take a small `DBTX` interface, so the same code runs inside or outside a transaction.
- **Graceful shutdown.** In-flight requests and WebSocket connections are closed cleanly on exit.

## Tech stack

| Area | Choice |
|---|---|
| Language | Go |
| HTTP framework | Gin |
| Database | PostgreSQL 16 with pgx (plain SQL) |
| Migrations | golang-migrate |
| OCPP | ocpp-go (OCPP 1.6J) |
| Auth | JWT (golang-jwt), bcrypt |
| Containers | Docker, Docker Compose |
| Logging | `log/slog` (structured JSON) |

## Tests

`make test` runs unit tests for JWT handling, auth middleware, the station bounding box, the OCPP mapper, the event bus, the session state machine, billing and GST maths, session handler error mapping, and invoice numbering. Run `go test -race ./...` to check for data races.

## Known limitations

- The OCPP gateway runs inside the API process. Splitting it into its own service is planned.
- The event bus and connected-charger registry are in memory, so they work for a single instance only. Redis is planned for multiple instances.
- Charger authentication uses a shared development secret, not per-charger credentials.
- The wallet is a no-op in stage 5; sessions do not actually verify or capture money yet.
- A session that overshoots its hold between auto-stop and the charger's StopTransaction is charged at most the hold, but the invoice still shows the metered bill, so the two can differ by a few paise until stage 6 adds debt handling.
- Live updates use polling (`GET /sessions/{id}`); SSE arrives in stage 7.
- No CI pipeline or database integration tests yet.
- Charger identity is `external_id` only; a multi-provider deployment will need provider-scoped identities.

## Roadmap

- [x] **Stage 1:** Foundation: config, Postgres in Docker, migrations, `/health`
- [x] **Stage 2:** Auth: signup, login, JWT, roles
- [x] **Stage 3:** Stations, chargers, connectors, fake seed data, near-me search
- [x] **Stage 4:** Provider layer, OCPP gateway, charger simulator, live status
- [x] **Stage 5:** Charging sessions, tariffs, billing, invoices
- [ ] **Stage 6:** Wallet ledger, UPI top-up with signed webhooks (test mode)
- [ ] **Stage 7:** Live updates (SSE), background jobs, Redis, rate limiting
- [ ] **Stage 8:** Integration tests, CI, Docker image, API docs, demo

## What is real and what is simulated

| Part | In this project |
|---|---|
| Station locations and details | Fake seed data |
| Chargers | Simulated, speaking real OCPP 1.6J |
| Billing and invoices | Real maths on simulated energy |
| Wallet and payments | Not built yet; will be simulated when added |

## About

Built by [@ujjwalsh-2209](https://github.com/ujjwalsh-2209) as a learning project to go deeper on backend engineering in Go: concurrency, transactions and protocols. I use AI tools as a tutor and code reviewer while building, and I write and test the code myself.
