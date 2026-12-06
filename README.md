# EV Charging Backend

A Go backend for an all-in-one EV charging platform for India. Search charging stations and see **live connector status**, with simulated chargers that connect over **OCPP 1.6J**.

![Architecture after stages 1 to 4](docs/architecture.png)

> **Status:** work in progress, built in public one stage at a time. Stages 1 to 4 are done. Sessions, billing, wallet and UPI payments come next (see the [roadmap](#roadmap)).
>
> **Everything external is simulated.** Chargers are simulated (they speak real OCPP 1.6J over WebSocket), station data is fake, and no real chargers or real money are involved.

## Contents

[Why](#why-this-project) · [Features](#features-stages-1-to-4) · [Architecture](#architecture) · [Quick start](#quick-start) · [API](#api) · [OCPP](#ocpp-support) · [Design choices](#design-choices) · [Limitations](#known-limitations) · [Roadmap](#roadmap)

## Why this project

EV drivers in India often need a separate app for each charging network. This project explores the backend of one app that lists chargers from many operators and shows their live status in one place.

The backend is built around a `ChargerProvider` interface and an OCPP gateway, so a new charger source can be added without changing the rest of the system. Today the source is a simulator. Real operators could be added later, either by pointing their chargers at the gateway or by writing an adapter for a partner API.

## Features (stages 1 to 4)

- **Foundation:** configuration from environment variables, PostgreSQL in Docker, SQL migrations, structured JSON logs, health check, graceful shutdown
- **Auth:** signup and login with bcrypt, JWT access tokens, protected routes, user and admin roles
- **Stations:** stations, chargers and connectors with fake seed data (several Indian cities, including two- and three-wheeler connectors); near-me search by location, radius and connector type
- **Live status:** an OCPP 1.6J gateway receives BootNotification, Heartbeat and StatusNotification and keeps connector status up to date, with a status history
- **Simulator:** a program that runs many fake chargers, plugs and unplugs cars, injects faults and goes offline
- **Offline detection:** chargers that stop sending heartbeats are marked offline automatically
- **Out-of-order safe:** a status update is applied only if it is newer than the stored one

## Architecture

```
 Client (curl / Postman)
        |
        | REST
        v
 +---------------------- Core API (Go, Gin) -----------------------+
 |  auth | stations | chargers (status)                            |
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

How a live status update travels:

```
simulated charger --StatusNotification--> OCPP gateway --> chargers service
      --> PostgreSQL (connector status + history) --> GET /api/v1/stations/{id}
```

Every feature follows the same layers: **handler** (HTTP) -> **service** (business rules) -> **repository** (SQL). Handlers never run SQL, and repositories never hold business rules.

### Project structure

```
.
├── cmd/
│   ├── api/            API and OCPP gateway entry point
│   ├── simulator/      fake chargers
│   └── seed/           loads fake stations and chargers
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
│   └── jobs/           offline detector
├── migrations/         SQL migrations
├── seed/               fake station data (JSON)
├── docker-compose.yml
├── Makefile
└── .env.example
```

## Quick start

### Prerequisites

- Go 1.22 or newer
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
make seed          # load fake stations, chargers and connectors
make run           # start the API and OCPP gateway
```

In a second terminal, start some simulated chargers. The ids must match the `external_id` values in `seed/stations.json`:

```bash
go run ./cmd/simulator --url ws://localhost:8887 --ids DEL-CP-001,DEL-CP-002 --speed 20
```

### Try it

```bash
# health
curl -s localhost:8080/health

# stations near New Delhi, then one station with live connector status
curl -s 'localhost:8080/api/v1/stations?lat=28.61&lng=77.21&radius_km=15'
curl -s localhost:8080/api/v1/stations/1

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

### Make commands

| Command | What it does |
|---|---|
| `make up` / `make down` | Start or stop the containers (data is kept) |
| `make run` | Run the API and OCPP gateway |
| `make seed` | Load the fake stations (safe to run repeatedly) |
| `make test` | Run the tests |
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

Station search parameters: `lat` and `lng` (required), `radius_km` (default 10, max 100), `connector_type` (`CCS2`, `TYPE2`, `CHADEMO`, `GBT`, `TYPE1`), `limit` (default 20, max 50).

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

## Design choices

- **Provider interface.** The rest of the system never knows OCPP exists. Only the gateway and its mapper do.
- **Out-of-order safe.** A status update is applied only if it is newer than the stored one.
- **Pool or transaction.** Repositories take a small `DBTX` interface, so the same code runs inside or outside a transaction.
- **Database enforces rules.** `CHECK`, `UNIQUE` and foreign key constraints protect the data even if the code has a bug.
- **Idempotent seeding.** The seed script uses upserts, so running it again creates no duplicates.
- **Graceful shutdown.** In-flight requests and connections are closed cleanly on exit.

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

`make test` runs the unit tests, including JWT handling, the bounding-box maths used by station search, and the OCPP status mapper. Run `go test -race ./...` to check for data races.

## Known limitations

- The OCPP gateway runs inside the API process. Splitting it into its own service is planned.
- The event bus and connected-charger registry are in memory, so they work for a single instance only. Redis is planned for multiple instances.
- Charger authentication uses a shared development secret, not per-charger credentials.
- No charging sessions, billing, wallet or payments yet.
- No CI pipeline or integration tests yet.

## Roadmap

- [x] **Stage 1:** Foundation: config, Postgres in Docker, migrations, `/health`
- [x] **Stage 2:** Auth: signup, login, JWT, roles
- [x] **Stage 3:** Stations, chargers, connectors, fake seed data, near-me search
- [x] **Stage 4:** Provider layer, OCPP gateway, charger simulator, live status
- [ ] **Stage 5:** Charging sessions, tariffs, billing, invoices
- [ ] **Stage 6:** Wallet ledger, UPI top-up with signed webhooks (test mode)
- [ ] **Stage 7:** Live updates (SSE), background jobs, Redis, rate limiting
- [ ] **Stage 8:** Integration tests, CI, Docker image, API docs, demo

## What is real and what is simulated

| Part | In this project |
|---|---|
| Station locations and details | Fake seed data |
| Chargers | Simulated, speaking real OCPP 1.6J |
| Payments, wallet, billing | Not built yet; will be simulated when added |

## About

Built by [@ujjwalsh-2209](https://github.com/ujjwalsh-2209) as a learning project to go deeper on backend engineering in Go: concurrency, transactions and protocols. I use AI tools as a tutor and code reviewer while building, and I write and test the code myself.
