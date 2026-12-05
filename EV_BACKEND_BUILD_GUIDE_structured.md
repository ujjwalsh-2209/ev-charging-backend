# EV Charging Backend: Complete Build Guide (From Zero)

This guide takes you from an empty folder to a working EV charging backend in Go. It explains the basics, how every package connects to the others, what every file is for, and the code to write at each stage.

Read it together with `EV_CHARGING_SYSTEM_DESIGN.md` (the "what and why"). This file is the "how, in order".

## Table of contents

- [How to use this guide](#how-to-use-this-guide)
  - [Stage map](#stage-map)
- [Part 1: The basics you need](#part-1-the-basics-you-need)
  - [Backend and API basics](#11-backend-and-api-basics)
  - [Go basics used in this project](#12-go-basics-used-in-this-project)
  - [Database basics](#13-database-basics)
  - [Authentication basics](#14-authentication-basics)
  - [Infrastructure basics](#15-infrastructure-basics)
  - [EV charging basics](#16-ev-charging-basics)
  - [Reliability basics](#17-reliability-basics)
- [Part 2: The big picture and how everything connects](#part-2-the-big-picture-and-how-everything-connects)
  - [System diagram](#21-system-diagram)
  - [The three layers](#22-the-three-layers-same-in-every-feature-package)
  - [What happens on one request](#23-what-happens-on-one-request-example-post-apiv1authlogin)
  - [Package dependency rules](#24-package-dependency-rules)
  - [Key flows and the files they touch](#25-key-flows-and-the-files-they-touch)
- [Part 3: Final folder structure](#part-3-final-folder-structure-every-folder-and-file)
- [Part 4: Stage-by-stage build](#part-4-stage-by-stage-build)
  - [Stage 0: Tools and environment](#stage-0-tools-and-environment-1-2-hours)
  - [Stage 1: Foundation](#stage-1-foundation-5-15-hours)
  - [Stage 2: Auth](#stage-2-auth-15-20-hours)
  - [Stage 3: Stations, chargers, connectors, and search](#stage-3-stations-chargers-connectors-fake-data-search-25-35-hours)
  - [Stage 4: Provider layer, events, OCPP, and simulator](#stage-4-provider-layer-events-ocpp-gateway-simulator-live-status-35-50-hours)
  - [Stage 5: Sessions, tariffs, billing, and invoices](#stage-5-sessions-tariffs-billing-invoices-30-40-hours)
  - [Stage 6: Wallet, UPI payments, and webhooks](#stage-6-wallet-upi-payments-webhooks-25-35-hours)
  - [Stage 7: Live updates, Redis, and background jobs](#stage-7-live-updates-redis-background-jobs-hardening-20-30-hours)
  - [Stage 8: Tests, CI, Docker, docs, and demo](#stage-8-tests-ci-docker-docs-demo-25-35-hours)
- [Part 5: Appendices](#part-5-appendices)
  - [Environment variables](#a-environment-variables-final)
  - [Migrations in order](#b-migrations-in-order)
  - [Final API list](#c-final-api-list)
  - [Error codes](#d-error-codes)
  - [Git habits](#e-git-habits)
  - [Debugging cheat sheet](#f-debugging-cheat-sheet)
  - [Stage checklists](#g-stage-checklists-copy-into-your-readme-and-tick-them)
  - [Weekly rhythm](#h-a-weekly-rhythm-10-to-15-hours-a-week)
  - [Interview preparation](#i-be-able-to-explain-these-interview-preparation)
  - [Learning resources](#j-learning-resources-by-stage)
  - [Final reminder](#k-final-reminder)

---

---

## How to use this guide

1. Work **one stage at a time**. Do not skip ahead.
2. For each stage: read **Concepts**, then create the **files in the order listed**, then run the **checks**, then **commit**.
3. **Type the code yourself.** Do not paste what you can't explain. After each file, explain it aloud in your own words.
4. If a check fails, debug it before moving on. A stage is done only when its checklist passes.
5. Where the guide gives pseudo-steps instead of full code, writing the code is your job. That is where you learn.
6. Try for 30 to 45 minutes before asking anyone (or any AI) for help, and then ask with what you tried.

### Stage map

| Stage | What you build | Hours |
|---|---|---|
| 0 | Tools and environment | 1-2 |
| 1 | Foundation: config, database, migrations, server, `/health` | 5-15 |
| 2 | Auth: signup, login, JWT, roles | 15-20 |
| 3 | Stations, chargers, connectors, fake data, near-me search | 25-35 |
| 4 | Provider layer, events, OCPP gateway, simulator, live status | 35-50 |
| 5 | Sessions, tariffs, billing, invoices | 30-40 |
| 6 | Wallet ledger, UPI payments, webhooks | 25-35 |
| 7 | Redis, live updates (SSE), background jobs, reservations | 20-30 |
| 8 | Tests, CI, Docker image, OpenAPI, README, demo | 25-35 |

---

# PART 1: THE BASICS YOU NEED

## 1.1 Backend and API basics

- A **backend** is a program that runs on a server, stores data, and applies rules. Apps and websites talk to it.
- An **API** is the set of URLs a client can call. A **REST API** uses HTTP: each URL is a resource and the HTTP method is the action.
- **JSON** is the text format used to send data: `{"email": "a@b.com"}`.

| Method | Meaning | Example |
|---|---|---|
| GET | Read | `GET /stations` |
| POST | Create or run an action | `POST /sessions/start` |
| PUT / PATCH | Update | `PUT /tariffs/3` |
| DELETE | Delete | `DELETE /reservations/9` |

| Status code | Meaning |
|---|---|
| 200 / 201 / 202 / 204 | OK / Created / Accepted (work continues) / No content |
| 400 | Bad request (invalid input) |
| 401 | Not logged in or bad token |
| 403 | Logged in but not allowed |
| 404 | Not found |
| 409 | Conflict (duplicate, connector busy) |
| 422 | Valid JSON but fails business rules |
| 429 | Too many requests |
| 500 / 503 | Server error / dependency down |

## 1.2 Go basics used in this project

| Concept | What it is | Where you use it |
|---|---|---|
| **Module** | A project. `go.mod` holds its name (`github.com/ujjwalsh-2209/ev-charging-backend`) and dependencies | Whole repo |
| **Package** | One folder = one package. Import path is module name + folder | Every folder in `internal/` |
| **Exported names** | Names starting with a capital letter are visible to other packages | `NewService`, `User`, `ErrNotFound` |
| **Struct** | A group of fields, like a record | `User`, `Session`, `Config` |
| **Method** | A function attached to a type: `func (s *Service) Login(...)` | Services, repositories, handlers |
| **Constructor** | A function named `NewX` that builds and returns an `X` | `NewService(repo, tokens)` |
| **Pointer** | `*T` is a reference to a value, `&x` takes the address. Used to share and modify one value | Services hold `*Repository` |
| **Interface** | A list of methods. Any type that has them satisfies it, with no `implements` keyword | `ChargerProvider`, `PaymentGateway`, `DBTX` |
| **Error** | A normal return value: `value, err := f()`. Always check `err` | Everywhere |
| **Wrapping errors** | `fmt.Errorf("create user: %w", err)` keeps the original. `errors.Is` and `errors.As` test it | Repository and service errors |
| **Sentinel error** | A package-level error value like `var ErrNotFound = errors.New("not found")` | Mapping errors to HTTP codes |
| **defer** | Runs a call when the function exits | `defer pool.Close()`, `defer tx.Rollback(ctx)` |
| **context.Context** | Carries a cancel signal and deadline through calls | First argument of DB, network and service calls |
| **Goroutine** | A lightweight thread started with `go f()` | One per charger connection, background jobs |
| **Channel** | A pipe between goroutines: `ch <- v`, `v := <-ch` | Event bus, SSE |
| **select** | Waits on several channels at once | Shutdown, event loops |
| **sync.Mutex** | Lock so only one goroutine touches shared data at a time | In-memory charger registry |
| **JSON tags** | `json:"email"` sets the field name in JSON | Request and response structs |
| **Tests** | Files ending `_test.go`, functions `TestXxx(t *testing.T)`; run with `go test ./...` | Billing, auth, wallet |
| **Table-driven test** | A slice of cases looped through one test | Billing maths |

## 1.3 Database basics

- **SQL** is the language for asking the database questions: `SELECT`, `INSERT`, `UPDATE`, `DELETE`, `JOIN`, `WHERE`, `GROUP BY`.
- **Primary key**: unique id of a row. **Foreign key**: a column pointing to another table's primary key.
- **Index**: a lookup structure that makes searches fast.
- **Constraint**: a rule the database enforces (`NOT NULL`, `UNIQUE`, `CHECK`, foreign keys). It protects data even if your code has a bug.
- **Transaction**: a group of statements that either all succeed or all roll back (`BEGIN` ... `COMMIT` or `ROLLBACK`). Needed whenever two changes must stay consistent, such as taking money and finishing a session.
- **ACID**: Atomic (all or nothing), Consistent (rules hold), Isolated (transactions don't see each other half-done), Durable (saved data survives crashes).
- **Row lock**: `SELECT ... FOR UPDATE` locks the row until the transaction ends, so two requests can't change it at once.
- **Migration**: a numbered `.sql` file that changes the schema. Applying them in order builds the same database anywhere.
- **Connection pool**: a set of reusable open connections. Opening one per request is slow.
- **Placeholders**: always write `WHERE id = $1` and pass the value separately. Never build SQL by joining strings (that causes SQL injection).

## 1.4 Authentication basics

- **Password hashing**: store a one-way hash (bcrypt), never the password. To log in, hash the attempt and compare.
- **JWT**: a signed token the server gives after login. The client sends it on later requests (`Authorization: Bearer <token>`). It contains the user id, role and expiry, and the signature proves the server made it.
- **Middleware**: code that runs before a handler. Auth middleware checks the token, then either rejects the request or lets it through with the user id attached.
- **Roles**: `driver`, `operator`, `admin`. Middleware can require a role.

## 1.5 Infrastructure basics

- **Docker image**: a packaged program. **Container**: a running copy. **Volume**: storage that survives container restarts.
- **Docker Compose**: one `docker-compose.yml` that starts several containers (Postgres, Redis).
- **Environment variables**: settings passed from outside the code (`DB_PASSWORD`). A **`.env`** file holds them in development. It is never committed.
- **Makefile**: shortcuts like `make up` and `make run`.

## 1.6 EV charging basics

- **Charger (charge point)**: the machine. Has one or more **connectors** (plugs). One connector charges one car at a time.
- **CPO**: company that runs chargers. **eMSP**: the driver's app and backend (you). **CSMS**: the central system that controls chargers (your OCPP gateway).
- **OCPP**: the standard chat between a charger and a CSMS, as JSON over a **WebSocket** (a long-lived two-way connection). You use version **1.6J**.
- **Units**: energy is measured in **Wh** (watt-hours) by meters and billed in **kWh** (1 kWh = 1000 Wh). Power is in **kW**.
- **Key OCPP messages**: BootNotification (charger says hello), Heartbeat (still alive), StatusNotification (connector state changed), Authorize, StartTransaction, MeterValues (energy readings), StopTransaction, plus RemoteStartTransaction and RemoteStopTransaction sent by you.
- **Session (transaction)**: one charge from start to stop.
- **Tariff**: price rules (per kWh, service fee, idle fee, time-of-day rates).
- **GST**: Indian tax added on top of the charge (rate stored as configuration; currently 18% for public charging services, verify before relying on it).

## 1.7 Reliability basics

- **Idempotency**: doing the same operation twice has the same effect as once. Webhooks, OCPP messages and mobile requests are all retried, so every handler must be idempotent.
- **Race condition**: two actions at once give a wrong result (two users start on one connector). Fixed with locks, constraints and transactions.
- **State machine**: an entity (session, payment) has a fixed list of states and allowed moves between them. Anything else is rejected.
- **Ledger**: an append-only list of money movements. You never edit a row. You add a reversing row.
- **Timeout**: every network or database call has a deadline, so one slow thing can't freeze everything.
- **Money**: store whole **paise** as integers (`int64`). Never use floating point for money.

---

# PART 2: THE BIG PICTURE AND HOW EVERYTHING CONNECTS

## 2.1 System diagram

```
 Client (Postman today, mobile app later)
        | HTTPS (REST, SSE)
        v
 +---------------- Core API (cmd/api) -----------------+
 |  server (router)                                    |
 |    handlers -> services -> repositories -> Postgres |
 |                  |   \                              |
 |                  |    +--> payments (gateway iface) |
 |                  v                                  |
 |             provider interface  <-- events bus      |
 +---------------------|-------------------------------+
                       | commands / events (Redis later)
                       v
 +---------------- OCPP gateway (internal/ocpp) -------+
 |  WebSocket server, OCPP 1.6J handlers               |
 +---------------------|-------------------------------+
                       | OCPP over WebSocket
                       v
              Simulated chargers (cmd/simulator)

 Worker (cmd/worker): offline detector, stuck-session reaper, reconciliation
 Redis: live status cache, pub/sub, rate limits    Postgres: source of truth
```

## 2.2 The three layers (same in every feature package)

```
handler      parse and validate the request, call the service, write the JSON response
   |
service      business rules, transactions, calls to other services
   |
repository   SQL only: one function per query
   |
database     Postgres through pgxpool
```

Rules:
- A handler never runs SQL.
- A repository never contains business rules.
- A service never knows about HTTP (no `gin.Context` in services).
- Dependencies point downward only.

## 2.3 What happens on one request (example: `POST /api/v1/auth/login`)

1. `cmd/api/main.go` started the server built by `internal/server/router.go`.
2. Gin matches the route and runs middleware (logger, recovery, request id).
3. `auth.Handler.Login` parses the JSON body into a struct and validates it.
4. It calls `auth.Service.Login(ctx, email, password)`.
5. The service calls `auth.Repository.GetByEmail`, which runs SQL on the pool.
6. The service checks the bcrypt hash, and asks `TokenManager.Generate` for a JWT.
7. The handler writes `200` and the token as JSON. If anything failed, a domain error such as `ErrInvalidCredentials` is mapped to `401`.

## 2.4 Package dependency rules

Arrows mean "imports". Anything not shown is not allowed.

```
cmd/*            -> internal/server, internal/config, internal/database, internal/<feature>
server           -> every feature's handler and middleware
<feature>/handler    -> <feature>/service, httpx
<feature>/service    -> <feature>/repository, other services via small interfaces
<feature>/repository -> database (DBTX)
sessions/service     -> wallet, billing, tariffs, chargers, provider (interfaces)
provider             -> events (only types)
ocpp                 -> provider, events, chargers (to update status)
payments             -> wallet
billing              -> nothing (pure functions)
```

| Package | Imports | Imported by | One-line job |
|---|---|---|---|
| `config` | stdlib, godotenv | cmd, server | Read settings from environment |
| `database` | pgx | every repository, cmd | Pool, transaction helper, `DBTX` |
| `httpx` | gin | every handler | Error and response format, middleware |
| `auth` | database, httpx | server, other handlers (middleware) | Users, login, JWT |
| `stations` | database, httpx | server | Stations and search |
| `chargers` | database | stations, sessions, ocpp, jobs | Chargers, connectors, status |
| `tariffs` | database | sessions | Price rules |
| `billing` | none | sessions | Pure cost maths |
| `provider` | events | sessions, ocpp | Charger source interface |
| `events` | stdlib | provider, sessions, ocpp, sse | Event types and bus |
| `ocpp` | ocpp-go, provider, chargers | cmd | Talks OCPP to chargers |
| `sessions` | wallet, billing, tariffs, chargers, provider | server, jobs | Charging lifecycle |
| `wallet` | database | sessions, payments, server | Ledger, holds, captures |
| `payments` | wallet, database | server, jobs | Gateway, top-ups, webhooks |
| `invoices` | database | sessions, server | Invoice records |
| `jobs` | chargers, sessions, payments | cmd/worker | Scheduled background tasks |

## 2.5 Key flows and the files they touch

**Start a session**
`sessions/handler.go` -> `sessions/service.go` -> (tx) `wallet/service.go` hold + `chargers/repository.go` lock connector + `sessions/repository.go` insert -> `provider` interface -> `ocpp/server.go` -> charger.

**Charger status update**
charger -> `ocpp/handlers.go` (StatusNotification) -> `ocpp/mapper.go` -> `events` bus -> `chargers/service.go` updates DB and Redis -> SSE to clients.

**Meter value**
charger -> `ocpp/handlers.go` -> event -> `sessions/consumer.go` -> `sessions/repository.go` insert reading -> `billing` running cost -> SSE; if cost >= hold, `sessions/service.go` sends stop.

**Top-up**
`payments/handler.go` creates order -> user pays -> gateway calls `payments/webhook.go` -> verify signature -> `webhook_events` insert -> (tx) payment status + `wallet/service.go` credit.

---

# PART 3: FINAL FOLDER STRUCTURE (EVERY FOLDER AND FILE)

The design document shows a `platform/` grouping. To keep the first stages simple, this guide keeps `config`, `database` and `httpx` directly under `internal/`. Pick one style and stay consistent.

```
ev-charging-backend/
├── cmd/
│   ├── api/main.go              start config, DB, router, HTTP server
│   ├── gateway/main.go          (stage 7) OCPP gateway as its own program
│   ├── worker/main.go           (stage 7) background jobs
│   ├── simulator/main.go        (stage 4) fake chargers
│   └── seed/main.go             (stage 3) load fake stations
├── internal/
│   ├── config/config.go         env settings
│   ├── database/
│   │   ├── database.go          create pgx pool
│   │   ├── dbtx.go              DBTX interface (pool or tx)
│   │   └── tx.go                WithTx helper
│   ├── httpx/
│   │   ├── response.go          error and success JSON helpers
│   │   ├── middleware.go        request id, logging
│   │   └── pagination.go        limit and cursor parsing
│   ├── server/router.go         build Gin router, wire everything
│   ├── auth/
│   │   ├── model.go             User type
│   │   ├── repository.go        users SQL
│   │   ├── service.go           signup, login rules
│   │   ├── jwt.go               token create and verify
│   │   ├── middleware.go        RequireAuth, RequireRole
│   │   └── handler.go           HTTP endpoints
│   ├── stations/                model, repository (search SQL), service, handler
│   ├── chargers/                model, repository (status updates), service, handler
│   ├── tariffs/                 model, repository
│   ├── billing/                 billing.go + billing_test.go (pure maths)
│   ├── provider/
│   │   ├── provider.go          ChargerProvider interface
│   │   └── memory/              in-process fake provider for tests and early dev
│   ├── events/                  event types, in-process bus
│   ├── ocpp/
│   │   ├── server.go            WebSocket + OCPP server
│   │   ├── handlers.go          one function per OCPP message
│   │   ├── mapper.go            OCPP statuses and fields -> your types
│   │   └── registry.go          which charger is connected where
│   ├── sessions/                model, state, repository, service, consumer, handler
│   ├── wallet/                  model, repository, service, handler
│   ├── payments/                gateway.go, mock.go, service, webhook.go, handler
│   ├── invoices/                generator, repository, handler
│   ├── notifications/           sender interface + mock sender
│   ├── jobs/                    runner, offline, reaper, reconcile, ledgercheck
│   └── admin/                   operator and admin endpoints
├── migrations/                  000001_init, 000002_..., each with .up.sql and .down.sql
├── seed/                        stations.json
├── api/openapi.yaml             API spec (stage 8)
├── deployments/docker/Dockerfile
├── docs/                        design doc, this guide, ADRs
├── test/                        integration tests
├── .github/workflows/ci.yml
├── docker-compose.yml
├── Makefile
├── .env.example
└── README.md
```

---

# PART 4: STAGE-BY-STAGE BUILD

Module path used everywhere: `github.com/ujjwalsh-2209/ev-charging-backend`. Replace it if yours differs.

---

## STAGE 0: Tools and environment (1-2 hours)

**Goal:** every tool works before you write code.

Install (Arch-based Omarchy; `--needed` skips what you have):

```bash
sudo pacman -S --needed go git make docker docker-compose docker-buildx jq
sudo systemctl enable --now docker.service
sudo usermod -aG docker $USER      # then reboot or log out and in
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.bashrc && source ~/.bashrc
```

**Checks**

```bash
go version                     # 1.22 or newer
docker run --rm hello-world    # works without sudo
migrate -version
make --version
```

**Practise (30 minutes)**: run a throwaway Postgres and use SQL.

```bash
docker run --name testdb -e POSTGRES_PASSWORD=pass -p 5433:5432 -d postgres:16
docker exec -it testdb psql -U postgres
# create two linked tables, insert rows, JOIN them, try BEGIN ... ROLLBACK
docker rm -f testdb
```

---

## STAGE 1: Foundation (5-15 hours)

**Goal:** an API that starts, connects to Postgres, serves `/health`, and has the first tables.

**Concepts:** modules and packages, environment variables, connection pool, `context`, migrations, graceful shutdown, `defer`.

### 1.1 Create the project

```bash
mkdir -p ev-charging-backend && cd ev-charging-backend
git init -b main
go mod init github.com/ujjwalsh-2209/ev-charging-backend
mkdir -p cmd/api cmd/simulator cmd/seed internal/{config,database,httpx,server,auth,stations,chargers,tariffs,billing,provider,events,ocpp,sessions,wallet,payments,invoices,jobs} migrations seed docs
go get github.com/gin-gonic/gin github.com/jackc/pgx/v5 github.com/joho/godotenv
```

### 1.2 Files, in this order

**1. `.gitignore`**: keeps secrets and build output out of Git.

```
.env
bin/
*.log
```

**2. `.env.example`**: lists every setting (committed). Copy to `.env` and fill it in (not committed). Generate the secret with `openssl rand -hex 32`.

```
APP_ENV=development
APP_PORT=8080
DB_HOST=localhost
DB_PORT=5432
DB_USER=evuser
DB_PASSWORD=change_me
DB_NAME=evcharging
JWT_SECRET=change_me
JWT_TTL_MINUTES=60
```

**3. `docker-compose.yml`**: runs Postgres. The container reads the same `.env` values, which is how the user, password and database get created the first time it starts.

```yaml
services:
  db:
    image: postgres:16
    container_name: ev_db
    restart: unless-stopped
    environment:
      POSTGRES_USER: ${DB_USER}
      POSTGRES_PASSWORD: ${DB_PASSWORD}
      POSTGRES_DB: ${DB_NAME}
    ports:
      - "127.0.0.1:5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${DB_USER} -d ${DB_NAME}"]
      interval: 5s
      timeout: 3s
      retries: 10

volumes:
  pgdata:
```

**4. `Makefile`** (indent with a tab, not spaces)

```make
include .env
export

DB_URL=postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable

.PHONY: up down run test migrate-up migrate-down psql

up:
	docker compose up -d

down:
	docker compose down

run:
	go run ./cmd/api

test:
	go test ./...

migrate-up:
	migrate -path migrations -database "$(DB_URL)" up

migrate-down:
	migrate -path migrations -database "$(DB_URL)" down 1

psql:
	docker compose exec db psql -U $(DB_USER) -d $(DB_NAME)
```

**5. `internal/config/config.go`**: reads settings once at startup and refuses to start if a required one is missing. Everything else receives a `*Config` instead of reading the environment itself.

```go
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Env        string
	Port       string
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	JWTSecret  string
	JWTTTL     time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load() // loads .env if present; in production real env vars are used

	ttlMinutes, err := strconv.Atoi(getEnv("JWT_TTL_MINUTES", "60"))
	if err != nil || ttlMinutes <= 0 {
		return nil, fmt.Errorf("JWT_TTL_MINUTES must be a positive integer")
	}

	cfg := &Config{
		Env:        getEnv("APP_ENV", "development"),
		Port:       getEnv("APP_PORT", "8080"),
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBName:     os.Getenv("DB_NAME"),
		JWTSecret:  os.Getenv("JWT_SECRET"),
		JWTTTL:     time.Duration(ttlMinutes) * time.Minute,
	}

	var missing []string
	if cfg.DBUser == "" {
		missing = append(missing, "DB_USER")
	}
	if cfg.DBPassword == "" {
		missing = append(missing, "DB_PASSWORD")
	}
	if cfg.DBName == "" {
		missing = append(missing, "DB_NAME")
	}
	if cfg.JWTSecret == "" {
		missing = append(missing, "JWT_SECRET")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func (c *Config) DatabaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     net.JoinHostPort(c.DBHost, c.DBPort),
		Path:     c.DBName,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

**6. `internal/database/database.go`**: creates the connection pool and pings it. Every repository uses this pool.

```go
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
```

**7. `internal/database/dbtx.go`**: one small interface that both the pool and a transaction satisfy. A repository that takes a `DBTX` works the same inside or outside a transaction. This is how you later make wallet and session changes atomic.

```go
package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}
```

**8. `internal/database/tx.go`**: runs a function inside a transaction. If the function returns an error, everything rolls back.

```go
package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // harmless after a successful commit

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

**9. `internal/httpx/response.go`**: one error format for the whole API.

```go
package httpx

import "github.com/gin-gonic/gin"

func Error(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": gin.H{
			"code":       code,
			"message":    message,
			"request_id": c.GetString("request_id"),
		},
	})
}
```

**10. `internal/httpx/middleware.go`**: gives every request an id, so one request can be followed through the logs.

```go
package httpx

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gin-gonic/gin"
)

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}
```

**11. `migrations/000001_init_schema.up.sql` and `.down.sql`**: create them with `migrate create -ext sql -dir migrations -seq init_schema`.

`up`:

```sql
CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT        NOT NULL,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'driver' CHECK (role IN ('driver', 'operator', 'admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE providers (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL UNIQUE,
    type       TEXT        NOT NULL CHECK (type IN ('own_ocpp', 'simulator', 'partner')),
    is_active  BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE stations (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT             NOT NULL,
    address       TEXT             NOT NULL,
    city          TEXT             NOT NULL,
    state         TEXT             NOT NULL,
    latitude      DOUBLE PRECISION NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude     DOUBLE PRECISION NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    operator_name TEXT             NOT NULL,
    amenities     TEXT[]           NOT NULL DEFAULT '{}',
    created_at    TIMESTAMPTZ      NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ      NOT NULL DEFAULT now()
);
CREATE INDEX idx_stations_location ON stations (latitude, longitude);
CREATE INDEX idx_stations_city ON stations (city);

CREATE TABLE chargers (
    id                BIGSERIAL PRIMARY KEY,
    station_id        BIGINT        NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
    provider_id       BIGINT        NOT NULL REFERENCES providers (id),
    external_id       TEXT          NOT NULL,
    max_power_kw      NUMERIC(6, 2) NOT NULL CHECK (max_power_kw > 0),
    status            TEXT          NOT NULL DEFAULT 'offline' CHECK (status IN ('online', 'offline')),
    last_heartbeat_at TIMESTAMPTZ,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    UNIQUE (provider_id, external_id)
);
CREATE INDEX idx_chargers_station ON chargers (station_id);

CREATE TABLE connectors (
    id               BIGSERIAL PRIMARY KEY,
    charger_id       BIGINT        NOT NULL REFERENCES chargers (id) ON DELETE CASCADE,
    connector_number INT           NOT NULL CHECK (connector_number > 0),
    connector_type   TEXT          NOT NULL CHECK (connector_type IN ('CCS2', 'TYPE2', 'CHADEMO', 'GBT', 'TYPE1')),
    power_kw         NUMERIC(6, 2) NOT NULL CHECK (power_kw > 0),
    status           TEXT          NOT NULL DEFAULT 'unavailable' CHECK (status IN (
        'available', 'preparing', 'charging', 'suspended_ev', 'suspended_evse',
        'finishing', 'reserved', 'unavailable', 'faulted')),
    last_status_at   TIMESTAMPTZ,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT now(),
    UNIQUE (charger_id, connector_number)
);
CREATE INDEX idx_connectors_charger ON connectors (charger_id);
```

`down` (reverse order):

```sql
DROP TABLE IF EXISTS connectors;
DROP TABLE IF EXISTS chargers;
DROP TABLE IF EXISTS stations;
DROP TABLE IF EXISTS providers;
DROP TABLE IF EXISTS users;
```

Note: the `users.role` default is `driver` (the first draft said `user`). If you already ran the old migration, run `make migrate-down`, edit the file, then `make migrate-up` (you have no data yet, so this is safe).

**12. `internal/server/router.go`** (first version): builds the Gin engine. Every feature is wired in here later.

```go
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

func NewRouter(cfg *config.Config, db *pgxpool.Pool) *gin.Engine {
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(httpx.RequestID(), gin.Logger(), gin.Recovery())

	r.GET("/health", healthHandler(db))
	return r
}

func healthHandler(db *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "database": "down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "up"})
	}
}
```

**13. `cmd/api/main.go`**: the entry point. It only wires things together: config, database, router, server, shutdown.

```go
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.NewRouter(cfg, pool),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
```

Why `run()`: it returns errors instead of calling `os.Exit` in the middle, so `defer` calls (like `pool.Close()`) always run.

### 1.3 Checks

```bash
make up                 # wait until: docker compose ps shows "healthy"
make migrate-up
make psql               # \dt  should list 5 tables + schema_migrations ; \q to quit
make run
curl -s localhost:8080/health | jq     # {"database":"up","status":"ok"}
```

Stop the DB (`docker compose stop db`) and call `/health` again: it must return 503. Press Ctrl+C on the API: you must see the `shutting down` log.

### 1.4 Common mistakes
- Changing `DB_PASSWORD` after the first start: Postgres keeps the old one in the volume. Reset with `docker compose down -v` (deletes data).
- Makefile lines indented with spaces instead of a tab.
- Port 5432 already used by another Postgres.
- Committing `.env`.

**Commit:** `git add . && git commit -m "feat: project foundation, postgres, config, health"`

---

## STAGE 2: Auth (15-20 hours)

**Goal:** signup, login, JWT, protected route `/me`, roles.

**Concepts:** bcrypt, JWT claims and expiry, Gin middleware and context, sentinel errors, `errors.Is/As`, Postgres error codes, table-driven tests.

**New dependencies**

```bash
go get github.com/golang-jwt/jwt/v5 golang.org/x/crypto
```

### 2.1 Files, in this order

**1. `internal/auth/model.go`**: the shape of a user. `json:"-"` keeps the password hash out of every JSON response.

```go
package auth

import "time"

type User struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}
```

**2. `internal/auth/jwt.go`**: creates and checks tokens. It knows nothing about HTTP or the database. The service uses it to issue tokens and the middleware uses it to verify them.

```go
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var ErrInvalidToken = errors.New("invalid token")

type Claims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

func (t *TokenManager) Generate(userID int64, role string) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
}

func (t *TokenManager) Verify(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(*jwt.Token) (any, error) {
		return t.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return nil, ErrInvalidToken
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
```

`jwt.WithValidMethods` rejects tokens signed with any other algorithm, which blocks a classic JWT attack. Expired tokens fail inside `ParseWithClaims`.

**3. `internal/auth/repository.go`**: only SQL. It takes a `DBTX`, so it works with the pool now and with a transaction later.

```go
package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already registered")
)

type Repository struct {
	db database.DBTX
}

func NewRepository(db database.DBTX) *Repository {
	return &Repository{db: db}
}

const userColumns = `id, name, email, password_hash, role, created_at`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) Create(ctx context.Context, name, email, passwordHash string) (*User, error) {
	row := r.db.QueryRow(ctx,
		`INSERT INTO users (name, email, password_hash) VALUES ($1, $2, $3) RETURNING `+userColumns,
		name, email, passwordHash)
	u, err := scanUser(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return nil, ErrEmailTaken
		}
		return nil, fmt.Errorf("insert user: %w", err)
	}
	return u, nil
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (*User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return u, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}
```

The only string joining is the fixed column list (a constant you wrote). User values always go through `$1`, `$2`.

**4. `internal/auth/service.go`**: the rules. It hashes passwords, checks credentials, and issues tokens. No HTTP here.

```go
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

var ErrInvalidCredentials = errors.New("invalid credentials")

// Compared against when the email is unknown, so response time does not reveal which emails exist.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcryptCost)

type Service struct {
	repo   *Repository
	tokens *TokenManager
}

func NewService(repo *Repository, tokens *TokenManager) *Service {
	return &Service{repo: repo, tokens: tokens}
}

type SignupInput struct {
	Name     string
	Email    string
	Password string
}

func (s *Service) Signup(ctx context.Context, in SignupInput) (*User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	return s.repo.Create(ctx, strings.TrimSpace(in.Name), normalizeEmail(in.Email), string(hash))
}

func (s *Service) Login(ctx context.Context, email, password string) (string, *User, error) {
	user, err := s.repo.GetByEmail(ctx, normalizeEmail(email))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return "", nil, ErrInvalidCredentials
		}
		return "", nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return "", nil, ErrInvalidCredentials
	}
	token, err := s.tokens.Generate(user.ID, user.Role)
	if err != nil {
		return "", nil, fmt.Errorf("generate token: %w", err)
	}
	return token, user, nil
}

func (s *Service) GetUser(ctx context.Context, id int64) (*User, error) {
	return s.repo.GetByID(ctx, id)
}

func normalizeEmail(e string) string {
	return strings.ToLower(strings.TrimSpace(e))
}
```

**5. `internal/auth/middleware.go`**: checks the `Authorization: Bearer <token>` header, puts the user id and role into the Gin context, and offers a role check. Every protected feature uses this.

```go
package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

const (
	ctxUserID = "userID"
	ctxRole   = "role"
)

func RequireAuth(tokens *TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			httpx.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or malformed Authorization header")
			return
		}
		claims, err := tokens.Verify(parts[1])
		if err != nil {
			httpx.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired token")
			return
		}
		c.Set(ctxUserID, claims.UserID)
		c.Set(ctxRole, claims.Role)
		c.Next()
	}
}

func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(c *gin.Context) {
		if !allowed[c.GetString(ctxRole)] {
			httpx.Error(c, http.StatusForbidden, "FORBIDDEN", "you do not have access to this resource")
			return
		}
		c.Next()
	}
}

// UserID returns the logged-in user's id. Only call it on routes behind RequireAuth.
func UserID(c *gin.Context) int64 {
	return c.GetInt64(ctxUserID)
}
```

**6. `internal/auth/handler.go`**: turns HTTP into service calls, and service errors into status codes.

```go
package auth

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type signupRequest struct {
	Name     string `json:"name" binding:"required,min=2,max=100"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"` // bcrypt reads at most 72 bytes
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Signup(c *gin.Context) {
	var req signupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	user, err := h.svc.Signup(c.Request.Context(), SignupInput{Name: req.Name, Email: req.Email, Password: req.Password})
	if err != nil {
		if errors.Is(err, ErrEmailTaken) {
			httpx.Error(c, http.StatusConflict, "EMAIL_TAKEN", "email already registered")
			return
		}
		slog.Error("signup failed", "error", err)
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	token, user, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.Error(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "email or password is incorrect")
			return
		}
		slog.Error("login failed", "error", err)
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": user})
}

func (h *Handler) Me(c *gin.Context) {
	user, err := h.svc.GetUser(c.Request.Context(), UserID(c))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "user not found")
			return
		}
		slog.Error("get user failed", "error", err)
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
```

**7. Update `internal/server/router.go`**: this is where the layers are connected: repository -> service -> handler -> routes.

```go
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

func NewRouter(cfg *config.Config, db *pgxpool.Pool) *gin.Engine {
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(httpx.RequestID(), gin.Logger(), gin.Recovery())

	r.GET("/health", healthHandler(db))

	// auth wiring: repository -> service -> handler
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	authHandler := auth.NewHandler(auth.NewService(auth.NewRepository(db), tokens))

	v1 := r.Group("/api/v1")
	v1.POST("/auth/signup", authHandler.Signup)
	v1.POST("/auth/login", authHandler.Login)

	protected := v1.Group("")
	protected.Use(auth.RequireAuth(tokens))
	protected.GET("/me", authHandler.Me)

	return r
}

func healthHandler(db *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "database": "down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "up"})
	}
}
```

**8. `internal/auth/jwt_test.go`**: your first tests. Run with `make test`.

```go
package auth

import (
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	tm := NewTokenManager("test-secret", time.Minute)
	tok, err := tm.Generate(42, "driver")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tm.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 42 || claims.Role != "driver" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestTokenRejected(t *testing.T) {
	good := NewTokenManager("secret-a", time.Minute)
	tests := []struct {
		name  string
		token func() string
	}{
		{"expired", func() string { tok, _ := NewTokenManager("secret-a", -time.Minute).Generate(1, "driver"); return tok }},
		{"wrong secret", func() string { tok, _ := NewTokenManager("secret-b", time.Minute).Generate(1, "driver"); return tok }},
		{"garbage", func() string { return "not.a.token" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := good.Verify(tt.token()); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
```

### 2.2 Checks

```bash
make run
curl -s -X POST localhost:8080/api/v1/auth/signup -H 'Content-Type: application/json' \
  -d '{"name":"Asha","email":"asha@example.com","password":"Passw0rd!"}' | jq

TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"asha@example.com","password":"Passw0rd!"}' | jq -r .token)

curl -s localhost:8080/api/v1/me -H "Authorization: Bearer $TOKEN" | jq
curl -s localhost:8080/api/v1/me | jq           # 401
```

| Case | Expected |
|---|---|
| Signup twice with the same email | 409 `EMAIL_TAKEN` |
| Password shorter than 8 | 400 |
| Wrong password and unknown email | Both 401 with the same message |
| `/me` without token or with a bad token | 401 |
| `make test` | passes |

**Make an admin:** run `make psql`, then `UPDATE users SET role='admin' WHERE email='asha@example.com';` Log in again to get a token containing the new role.

### 2.3 Common mistakes
- Returning the password hash in JSON (the `json:"-"` tag prevents it).
- Telling the client which of email or password was wrong.
- Logging passwords or tokens.
- Putting SQL in the handler.
- Forgetting that a role change only appears in a **new** token.

**Commit:** `git commit -am "feat: auth with jwt and roles"`

---

## STAGE 3: Stations, chargers, connectors, fake data, search (25-35 hours)

**Goal:** `GET /api/v1/stations?lat=..&lng=..` returns nearby stations (with how many connectors are free), and `GET /api/v1/stations/:id` returns one station with its chargers and live connector status. Data comes from a seed file of fake stations.

**Concepts:** `JOIN`, `LEFT JOIN LATERAL`, aggregates with `FILTER`, distance on a sphere (haversine), bounding box pre-filter, query-string validation, upsert (`ON CONFLICT`), transactions, JSON files, idempotent scripts.

**How it connects:** `stations` reads the tables created in stage 1 and uses the `Charger` and `Connector` types from `chargers`. Later stages (OCPP, sessions) update the same rows, so the status you see here becomes live in stage 4.

### 3.1 Files, in this order

**1. Migration `000002_catalog_extras`**: small additions. `up`:

```sql
ALTER TABLE stations ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE stations ADD COLUMN pincode TEXT NOT NULL DEFAULT '';
ALTER TABLE stations ADD CONSTRAINT uniq_station_name_city UNIQUE (name, city);

ALTER TABLE connectors
    ADD COLUMN vehicle_class TEXT NOT NULL DEFAULT 'car'
    CHECK (vehicle_class IN ('car', 'two_three_wheeler'));
```

`down`:

```sql
ALTER TABLE connectors DROP COLUMN vehicle_class;
ALTER TABLE stations DROP CONSTRAINT uniq_station_name_city;
ALTER TABLE stations DROP COLUMN pincode;
ALTER TABLE stations DROP COLUMN is_active;
```

The unique `(name, city)` constraint lets the seed script be re-run safely.

**2. `internal/chargers/model.go`**: the types shared by stations, OCPP and sessions.

```go
package chargers

const (
	StatusAvailable    = "available"
	StatusPreparing    = "preparing"
	StatusCharging     = "charging"
	StatusSuspendedEV  = "suspended_ev"
	StatusSuspendedEVSE = "suspended_evse"
	StatusFinishing    = "finishing"
	StatusReserved     = "reserved"
	StatusUnavailable  = "unavailable"
	StatusFaulted      = "faulted"
)

type Connector struct {
	ID           int64   `json:"id"`
	Number       int     `json:"number"`
	Type         string  `json:"type"`
	PowerKW      float64 `json:"power_kw"`
	VehicleClass string  `json:"vehicle_class"`
	Status       string  `json:"status"`
}

type Charger struct {
	ID         int64       `json:"id"`
	ExternalID string      `json:"external_id"`
	MaxPowerKW float64     `json:"max_power_kw"`
	Status     string      `json:"status"`
	Connectors []Connector `json:"connectors"`
}
```

**3. `internal/stations/model.go`**

```go
package stations

import "github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"

type Station struct {
	ID           int64             `json:"id"`
	Name         string            `json:"name"`
	Address      string            `json:"address"`
	City         string            `json:"city"`
	State        string            `json:"state"`
	Pincode      string            `json:"pincode"`
	Latitude     float64           `json:"latitude"`
	Longitude    float64           `json:"longitude"`
	OperatorName string            `json:"operator_name"`
	Amenities    []string          `json:"amenities"`
	Chargers     []chargers.Charger `json:"chargers"`
}

type Summary struct {
	ID                  int64   `json:"id"`
	Name                string  `json:"name"`
	Address             string  `json:"address"`
	City                string  `json:"city"`
	State               string  `json:"state"`
	Latitude            float64 `json:"latitude"`
	Longitude           float64 `json:"longitude"`
	OperatorName        string  `json:"operator_name"`
	DistanceKm          float64 `json:"distance_km"`
	TotalConnectors     int     `json:"total_connectors"`
	AvailableConnectors int     `json:"available_connectors"`
}

type SearchParams struct {
	Lat           float64
	Lng           float64
	RadiusKm      float64
	ConnectorType string // empty means any
	Limit         int
}
```

**4. `internal/stations/geo.go`**: a pure function (no database), so it is easy to test. It makes a rectangle around the user so the database can use the `latitude, longitude` index before doing the exact distance maths.

```go
package stations

import "math"

type BoundingBox struct {
	MinLat, MaxLat, MinLng, MaxLng float64
}

// NewBoundingBox returns a rectangle that contains every point within radiusKm of (lat, lng).
// It ignores the 180th-meridian wrap, which does not matter for India.
func NewBoundingBox(lat, lng, radiusKm float64) BoundingBox {
	const kmPerDegree = 111.0
	latDelta := radiusKm / kmPerDegree
	lngDelta := 180.0
	if cosLat := math.Cos(lat * math.Pi / 180); cosLat > 0.01 {
		lngDelta = math.Min(180, radiusKm/(kmPerDegree*cosLat))
	}
	return BoundingBox{
		MinLat: lat - latDelta, MaxLat: lat + latDelta,
		MinLng: lng - lngDelta, MaxLng: lng + lngDelta,
	}
}
```

Test it in `geo_test.go`: a point about 5 km north of Delhi's centre must be inside the box for a 10 km radius, and a point 50 km away must be outside.

**5. `internal/stations/repository.go`**: SQL only. The search query has two steps: the inner query filters by the box and computes distance (haversine formula); the outer part keeps those within the real radius and counts connectors.

```go
package stations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

var ErrNotFound = errors.New("station not found")

type Repository struct {
	db database.DBTX
}

func NewRepository(db database.DBTX) *Repository { return &Repository{db: db} }

const searchSQL = `
SELECT t.id, t.name, t.address, t.city, t.state, t.latitude, t.longitude, t.operator_name,
       t.distance_km, COALESCE(c.total, 0), COALESCE(c.available, 0)
FROM (
    SELECT s.id, s.name, s.address, s.city, s.state, s.latitude, s.longitude, s.operator_name,
           6371 * acos(LEAST(1,
               cos(radians($1::float8)) * cos(radians(s.latitude)) * cos(radians(s.longitude) - radians($2::float8))
             + sin(radians($1::float8)) * sin(radians(s.latitude)))) AS distance_km
    FROM stations s
    WHERE s.is_active
      AND s.latitude  BETWEEN $3::float8 AND $4::float8
      AND s.longitude BETWEEN $5::float8 AND $6::float8
) t
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE co.status = 'available') AS available
    FROM chargers ch
    JOIN connectors co ON co.charger_id = ch.id
    WHERE ch.station_id = t.id AND ($7::text = '' OR co.connector_type = $7::text)
) c ON TRUE
WHERE t.distance_km <= $8::float8
  AND ($7::text = '' OR COALESCE(c.total, 0) > 0)
ORDER BY t.distance_km
LIMIT $9`

func (r *Repository) Search(ctx context.Context, p SearchParams, box BoundingBox) ([]Summary, error) {
	rows, err := r.db.Query(ctx, searchSQL,
		p.Lat, p.Lng, box.MinLat, box.MaxLat, box.MinLng, box.MaxLng, p.ConnectorType, p.RadiusKm, p.Limit)
	if err != nil {
		return nil, fmt.Errorf("search stations: %w", err)
	}
	defer rows.Close()

	out := []Summary{}
	for rows.Next() {
		var s Summary
		if err := rows.Scan(&s.ID, &s.Name, &s.Address, &s.City, &s.State, &s.Latitude, &s.Longitude,
			&s.OperatorName, &s.DistanceKm, &s.TotalConnectors, &s.AvailableConnectors); err != nil {
			return nil, fmt.Errorf("scan station: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*Station, error) {
	s := Station{Amenities: []string{}, Chargers: []chargers.Charger{}}
	err := r.db.QueryRow(ctx, `
		SELECT id, name, address, city, state, pincode, latitude, longitude, operator_name, amenities
		FROM stations WHERE id = $1 AND is_active`, id).
		Scan(&s.ID, &s.Name, &s.Address, &s.City, &s.State, &s.Pincode, &s.Latitude, &s.Longitude, &s.OperatorName, &s.Amenities)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get station: %w", err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT ch.id, ch.external_id, ch.max_power_kw::float8, ch.status,
		       co.id, co.connector_number, co.connector_type, co.power_kw::float8, co.vehicle_class, co.status
		FROM chargers ch
		JOIN connectors co ON co.charger_id = ch.id
		WHERE ch.station_id = $1
		ORDER BY ch.id, co.connector_number`, id)
	if err != nil {
		return nil, fmt.Errorf("get chargers: %w", err)
	}
	defer rows.Close()

	index := map[int64]int{} // charger id -> position in s.Chargers
	for rows.Next() {
		var ch chargers.Charger
		var co chargers.Connector
		if err := rows.Scan(&ch.ID, &ch.ExternalID, &ch.MaxPowerKW, &ch.Status,
			&co.ID, &co.Number, &co.Type, &co.PowerKW, &co.VehicleClass, &co.Status); err != nil {
			return nil, fmt.Errorf("scan charger: %w", err)
		}
		pos, seen := index[ch.ID]
		if !seen {
			ch.Connectors = []chargers.Connector{}
			s.Chargers = append(s.Chargers, ch)
			pos = len(s.Chargers) - 1
			index[ch.ID] = pos
		}
		s.Chargers[pos].Connectors = append(s.Chargers[pos].Connectors, co)
	}
	return &s, rows.Err()
}
```

**6. `internal/stations/service.go`**: defaults and limits, then the repository call. Business rules live here: default radius 10 km, maximum 100 km, default limit 20, maximum 50.

```go
package stations

import "context"

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Search(ctx context.Context, p SearchParams) ([]Summary, error) {
	if p.RadiusKm <= 0 {
		p.RadiusKm = 10
	}
	if p.RadiusKm > 100 {
		p.RadiusKm = 100
	}
	if p.Limit <= 0 {
		p.Limit = 20
	}
	if p.Limit > 50 {
		p.Limit = 50
	}
	return s.repo.Search(ctx, p, NewBoundingBox(p.Lat, p.Lng, p.RadiusKm))
}

func (s *Service) Get(ctx context.Context, id int64) (*Station, error) {
	return s.repo.GetByID(ctx, id)
}
```

**7. `internal/stations/handler.go`**: validates the query string with struct tags (pointers so that "missing" is different from `0`).

```go
package stations

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type searchQuery struct {
	Lat           *float64 `form:"lat" binding:"required,gte=-90,lte=90"`
	Lng           *float64 `form:"lng" binding:"required,gte=-180,lte=180"`
	RadiusKm      *float64 `form:"radius_km" binding:"omitempty,gt=0,lte=100"`
	ConnectorType string   `form:"connector_type" binding:"omitempty,oneof=CCS2 TYPE2 CHADEMO GBT TYPE1"`
	Limit         int      `form:"limit" binding:"omitempty,min=1,max=50"`
}

func (h *Handler) Search(c *gin.Context) {
	var q searchQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "lat and lng are required and must be valid")
		return
	}
	p := SearchParams{Lat: *q.Lat, Lng: *q.Lng, ConnectorType: q.ConnectorType, Limit: q.Limit}
	if q.RadiusKm != nil {
		p.RadiusKm = *q.RadiusKm
	}
	list, err := h.svc.Search(c.Request.Context(), p)
	if err != nil {
		slog.Error("station search failed", "error", err)
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"stations": list})
}

func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid station id")
		return
	}
	st, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "station not found")
			return
		}
		slog.Error("get station failed", "error", err)
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"station": st})
}
```

**8. Wire it in `router.go`** (add after the auth wiring; these routes are public):

```go
stationHandler := stations.NewHandler(stations.NewService(stations.NewRepository(db)))
v1.GET("/stations", stationHandler.Search)
v1.GET("/stations/:id", stationHandler.Get)
```

**9. `seed/stations.json`**: fake data you write yourself. Make about 20 stations across several cities (for example Mathura, Agra, Noida, New Delhi, Gurugram, Bengaluru, Mumbai). Use made-up names and approximate coordinates and say they are fake in the README. Format:

```json
{
  "provider": { "name": "Simulator Network", "type": "simulator" },
  "stations": [
    {
      "name": "Demo Hub Connaught Place",
      "address": "Block A, Connaught Place",
      "city": "New Delhi",
      "state": "Delhi",
      "pincode": "110001",
      "latitude": 28.6315,
      "longitude": 77.2167,
      "operator_name": "DemoCharge",
      "amenities": ["cafe", "restroom"],
      "chargers": [
        {
          "external_id": "DEL-CP-001",
          "max_power_kw": 60,
          "connectors": [
            { "number": 1, "type": "CCS2", "power_kw": 60, "vehicle_class": "car" },
            { "number": 2, "type": "CHADEMO", "power_kw": 50, "vehicle_class": "car" }
          ]
        },
        {
          "external_id": "DEL-CP-002",
          "max_power_kw": 7.4,
          "connectors": [
            { "number": 1, "type": "TYPE2", "power_kw": 7.4, "vehicle_class": "car" }
          ]
        }
      ]
    }
  ]
}
```

Include a few chargers with `"vehicle_class": "two_three_wheeler"` and low power (for example 3.3 kW) because two- and three-wheelers are common in India.

**10. `cmd/seed/main.go`**: reads the JSON and inserts everything in one transaction. It is safe to run many times because of `ON CONFLICT`. New connectors start `available` and new chargers `online`, so search shows something useful before the simulator exists (stage 4 will correct stale ones).

```go
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

type seedFile struct {
	Provider struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"provider"`
	Stations []seedStation `json:"stations"`
}

type seedStation struct {
	Name         string        `json:"name"`
	Address      string        `json:"address"`
	City         string        `json:"city"`
	State        string        `json:"state"`
	Pincode      string        `json:"pincode"`
	Latitude     float64       `json:"latitude"`
	Longitude    float64       `json:"longitude"`
	OperatorName string        `json:"operator_name"`
	Amenities    []string      `json:"amenities"`
	Chargers     []seedCharger `json:"chargers"`
}

type seedCharger struct {
	ExternalID string          `json:"external_id"`
	MaxPowerKW float64         `json:"max_power_kw"`
	Connectors []seedConnector `json:"connectors"`
}

type seedConnector struct {
	Number       int     `json:"number"`
	Type         string  `json:"type"`
	PowerKW      float64 `json:"power_kw"`
	VehicleClass string  `json:"vehicle_class"`
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	path := flag.String("file", "seed/stations.json", "path to the seed file")
	flag.Parse()

	data, err := os.ReadFile(*path)
	if err != nil {
		return fmt.Errorf("read seed file: %w", err)
	}
	var sf seedFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return fmt.Errorf("parse seed file: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()

	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var providerID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO providers (name, type) VALUES ($1, $2)
			ON CONFLICT (name) DO UPDATE SET type = EXCLUDED.type
			RETURNING id`, sf.Provider.Name, sf.Provider.Type).Scan(&providerID); err != nil {
			return fmt.Errorf("upsert provider: %w", err)
		}

		for _, st := range sf.Stations {
			var stationID int64
			if err := tx.QueryRow(ctx, `
				INSERT INTO stations (name, address, city, state, pincode, latitude, longitude, operator_name, amenities)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (name, city) DO UPDATE SET
				    address = EXCLUDED.address, state = EXCLUDED.state, pincode = EXCLUDED.pincode,
				    latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude,
				    operator_name = EXCLUDED.operator_name, amenities = EXCLUDED.amenities, updated_at = now()
				RETURNING id`,
				st.Name, st.Address, st.City, st.State, st.Pincode, st.Latitude, st.Longitude, st.OperatorName, st.Amenities,
			).Scan(&stationID); err != nil {
				return fmt.Errorf("upsert station %q: %w", st.Name, err)
			}

			for _, ch := range st.Chargers {
				var chargerID int64
				if err := tx.QueryRow(ctx, `
					INSERT INTO chargers (station_id, provider_id, external_id, max_power_kw, status, last_heartbeat_at)
					VALUES ($1, $2, $3, $4, 'online', now())
					ON CONFLICT (provider_id, external_id) DO UPDATE SET
					    station_id = EXCLUDED.station_id, max_power_kw = EXCLUDED.max_power_kw, updated_at = now()
					RETURNING id`,
					stationID, providerID, ch.ExternalID, ch.MaxPowerKW,
				).Scan(&chargerID); err != nil {
					return fmt.Errorf("upsert charger %q: %w", ch.ExternalID, err)
				}

				for _, co := range ch.Connectors {
					if _, err := tx.Exec(ctx, `
						INSERT INTO connectors (charger_id, connector_number, connector_type, power_kw, vehicle_class, status, last_status_at)
						VALUES ($1, $2, $3, $4, $5, 'available', now())
						ON CONFLICT (charger_id, connector_number) DO UPDATE SET
						    connector_type = EXCLUDED.connector_type, power_kw = EXCLUDED.power_kw,
						    vehicle_class = EXCLUDED.vehicle_class`,
						chargerID, co.Number, co.Type, co.PowerKW, co.VehicleClass,
					); err != nil {
						return fmt.Errorf("upsert connector %s/%d: %w", ch.ExternalID, co.Number, err)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	log.Printf("seeded %d stations", len(sf.Stations))
	return nil
}
```

Add `go run ./cmd/seed` as `make seed` in the Makefile.

### 3.2 Checks

```bash
make migrate-up && make seed && make run
curl -s 'localhost:8080/api/v1/stations?lat=28.61&lng=77.21&radius_km=15' | jq
curl -s 'localhost:8080/api/v1/stations?lat=28.61&lng=77.21&connector_type=CCS2' | jq
curl -s localhost:8080/api/v1/stations/1 | jq
curl -s 'localhost:8080/api/v1/stations?lat=abc'        # 400
curl -s localhost:8080/api/v1/stations/99999            # 404
make seed                                                # run twice: no duplicates
```

### 3.3 Common mistakes
- Forgetting `rows.Close()` or `rows.Err()`.
- Scanning `NUMERIC` without `::float8` (use the cast shown).
- Building SQL with string formatting. Always use `$n` placeholders.
- Returning `null` instead of `[]` for an empty list (initialise slices with `[]T{}`).

**Commit:** `git commit -am "feat: stations, chargers, seed and search"`

---

## STAGE 4: Provider layer, events, OCPP gateway, simulator, live status (35-50 hours)

**Goal:** fake chargers connect to your backend over OCPP and their status changes appear live in the database and in the stations API. Chargers that stop sending heartbeats become offline.

**Concepts:** interfaces, goroutines, channels and `select`, mutexes, WebSockets, the OCPP 1.6J message format, timeouts and heartbeats, idempotent updates.

**How it connects:**
```
simulator --OCPP/WebSocket--> ocpp (server, handlers) --> chargers.Service --> Postgres
                                         |
                                         +--> events.Bus --> (later) SSE, sessions consumer
sessions (stage 5) --> provider.ChargerProvider --> ocpp (sends RemoteStart/Stop)
```

**Learn first (a few hours each):** (1) Run the `ocpp-go` library's example central system and example charge point side by side and watch the messages. (2) Write a tiny program with 3 goroutines, a channel and a mutex. (3) Read the OCPP 1.6 sections for BootNotification, Heartbeat and StatusNotification.

**OCPP message shape (JSON array):**
- Call (request): `[2, "<uniqueId>", "<Action>", {payload}]`
- CallResult (success): `[3, "<uniqueId>", {payload}]`
- CallError: `[4, "<uniqueId>", "<errorCode>", "<description>", {details}]`

The library builds and parses these for you, but you should recognise them in the logs.

### 4.1 Files, in this order

**1. Migration `000003_status_history_and_ocpp_log`**. `up`:

```sql
CREATE TABLE connector_status_history (
    id           BIGSERIAL PRIMARY KEY,
    connector_id BIGINT      NOT NULL REFERENCES connectors (id) ON DELETE CASCADE,
    status       TEXT        NOT NULL,
    error_code   TEXT        NOT NULL DEFAULT '',
    recorded_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_status_history_connector ON connector_status_history (connector_id, recorded_at DESC);

CREATE TABLE ocpp_messages (
    id          BIGSERIAL PRIMARY KEY,
    charger_ext TEXT        NOT NULL,
    direction   TEXT        NOT NULL CHECK (direction IN ('in', 'out')),
    action      TEXT        NOT NULL,
    payload     JSONB       NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ocpp_messages_charger ON ocpp_messages (charger_ext, received_at DESC);
```

`down`: `DROP TABLE ocpp_messages; DROP TABLE connector_status_history;`

**2. `internal/events/events.go`**: the common vocabulary. Providers produce these, other packages consume them, and nobody outside `ocpp` needs to know OCPP exists.

```go
package events

import "time"

type Type string

const (
	ChargerOnline          Type = "charger.online"
	ChargerOffline         Type = "charger.offline"
	ConnectorStatusChanged Type = "connector.status_changed"
	MeterValue             Type = "session.meter_value"
	FaultReported          Type = "charger.fault"
)

// Event is intentionally one flat struct; each Type uses only the fields it needs.
type Event struct {
	Type              Type
	ChargerExternalID string
	ConnectorNumber   int
	Status            string // internal connector status, for ConnectorStatusChanged
	ErrorCode         string
	TransactionID     int64 // OCPP transaction id, for MeterValue
	EnergyWh          int64 // cumulative meter reading
	PowerW            int64
	At                time.Time
}
```

Design rule for this project: **informational** events (status, heartbeat, meter values) go over the bus, where dropping one is harmless. **Critical** facts (StartTransaction, StopTransaction) are handed to the sessions service directly, with the error returned to the charger so it retries (stage 5).

**3. `internal/events/bus.go`**: a small in-process publish and subscribe. One goroutine publishes, any number of consumers each read their own channel.

```go
package events

import (
	"log/slog"
	"sync"
)

type Bus struct {
	mu   sync.RWMutex
	subs []chan Event
}

func NewBus() *Bus { return &Bus{} }

func (b *Bus) Subscribe(buffer int) <-chan Event {
	ch := make(chan Event, buffer)
	b.mu.Lock()
	b.subs = append(b.subs, ch)
	b.mu.Unlock()
	return ch
}

// Publish never blocks: a slow consumer loses events instead of stalling the gateway.
func (b *Bus) Publish(e Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- e:
		default:
			slog.Warn("event dropped, subscriber too slow", "type", e.Type)
		}
	}
}
```

**4. `internal/provider/provider.go`**: the contract between your core and any charger source.

```go
package provider

import "context"

type StartRequest struct {
	ChargerExternalID string
	ConnectorNumber   int
	IDTag             string // identifies this session to the charger
}

type StopRequest struct {
	ChargerExternalID string
	TransactionID     int64
}

type ChargerProvider interface {
	Name() string
	StartSession(ctx context.Context, req StartRequest) error
	StopSession(ctx context.Context, req StopRequest) error
}
```

The sessions service (stage 5) depends only on this interface. Your OCPP gateway implements it; a future partner adapter would implement it too.

**5. `internal/chargers/repository.go` and `service.go`**: the status updates. Key SQL:

Mark a charger online (BootNotification) and update its heartbeat:

```sql
UPDATE chargers SET status = 'online', last_heartbeat_at = $2, updated_at = now()
WHERE external_id = $1
RETURNING id;
```

Update a connector status **only if the message is newer** than what is stored (messages can arrive late or out of order):

```sql
UPDATE connectors co
SET status = $3, last_status_at = $4
FROM chargers ch
WHERE co.charger_id = ch.id AND ch.external_id = $1 AND co.connector_number = $2
  AND (co.last_status_at IS NULL OR co.last_status_at <= $4)
RETURNING co.id;
```

Then insert a row into `connector_status_history` with the returned `co.id`. Do both in one transaction in the service (`database.WithTx`).

Mark stale chargers offline, but do not disturb connectors that are in the middle of charging:

```sql
UPDATE chargers SET status = 'offline', updated_at = now()
WHERE status = 'online' AND last_heartbeat_at < $1
RETURNING id, external_id;

UPDATE connectors SET status = 'unavailable', last_status_at = now()
WHERE charger_id = ANY($1)
  AND status NOT IN ('charging', 'suspended_ev', 'suspended_evse', 'finishing');
```

Service methods to write: `ChargerBooted(ctx, externalID, at)`, `Heartbeat(ctx, externalID, at)`, `ConnectorStatus(ctx, externalID, connector int, status, errorCode string, at)`, `MarkStaleOffline(ctx, olderThan time.Time) (int, error)`. Each returns an error if the charger is unknown, and the OCPP BootNotification handler then answers `Rejected`.

**6. `internal/ocpp/mapper.go`**: converts OCPP's names to yours in one place.

```go
package ocpp

import "github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"

func MapStatus(ocppStatus string) string {
	switch ocppStatus {
	case "Available":
		return chargers.StatusAvailable
	case "Preparing":
		return chargers.StatusPreparing
	case "Charging":
		return chargers.StatusCharging
	case "SuspendedEV":
		return chargers.StatusSuspendedEV
	case "SuspendedEVSE":
		return chargers.StatusSuspendedEVSE
	case "Finishing":
		return chargers.StatusFinishing
	case "Reserved":
		return chargers.StatusReserved
	case "Faulted":
		return chargers.StatusFaulted
	default: // "Unavailable" and anything unknown
		return chargers.StatusUnavailable
	}
}
```

Write a table-driven test with every OCPP status and one unknown value.

**7. `internal/ocpp/registry.go`**: which chargers are connected right now (in memory for now; Redis in stage 7 when you run several gateways).

```go
package ocpp

import "sync"

type Registry struct {
	mu        sync.RWMutex
	connected map[string]bool
}

func NewRegistry() *Registry { return &Registry{connected: map[string]bool{}} }

func (r *Registry) Add(id string)    { r.mu.Lock(); r.connected[id] = true; r.mu.Unlock() }
func (r *Registry) Remove(id string) { r.mu.Lock(); delete(r.connected, id); r.mu.Unlock() }
func (r *Registry) Has(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.connected[id]
}
```

**8. `internal/ocpp/server.go` and `handlers.go`**: the gateway. Use the `lorenzodonini/ocpp-go` library (`go get github.com/lorenzodonini/ocpp-go`). Its method names and types change between versions, so build this file by following the library's own central system example and checking its documentation on pkg.go.dev. The design is yours:

| OCPP message from charger | What your handler does | Reply |
|---|---|---|
| BootNotification | `chargers.ChargerBooted`; publish `ChargerOnline`; reject unknown chargers | Accepted, current time, heartbeat interval (for example 30 s) |
| Heartbeat | `chargers.Heartbeat` | Current time |
| StatusNotification | `MapStatus`, then `chargers.ConnectorStatus`; publish `ConnectorStatusChanged` | Empty confirmation |
| Authorize | Accept if the idTag belongs to a pending session (stage 5) | Accepted or Invalid |
| StartTransaction | Call `sessions` directly (stage 5), return a transaction id | Accepted with id |
| MeterValues | Convert to `MeterValue` events, publish on the bus | Empty confirmation |
| StopTransaction | Call `sessions` directly (stage 5) | Empty confirmation |

Skeleton (fill in using the library's API):

```go
package ocpp

type Server struct {
	chargers *chargers.Service
	bus      *events.Bus
	registry *Registry
	port     int
}

func NewServer(ch *chargers.Service, bus *events.Bus, reg *Registry, port int) *Server { /* ... */ }

// Run starts the WebSocket listener and blocks until ctx is cancelled.
func (s *Server) Run(ctx context.Context) error { /* create library central system, set handlers, start */ }
```

Rules for this file:
- Check the charger's credentials when it connects (HTTP basic auth over the WebSocket upgrade), at least with a shared dev secret from `.env`.
- Log every message to `ocpp_messages` (a small helper; do it asynchronously so it never slows the reply).
- Keep handlers fast. Anything slow goes to a goroutine.
- When `ctx` is cancelled, stop accepting connections and close existing ones.
- `Server` also implements `provider.ChargerProvider` (`StartSession` sends RemoteStartTransaction, `StopSession` sends RemoteStopTransaction), which you finish in stage 5.

**9. `cmd/simulator/main.go`**: N fake chargers, each in its own goroutine, using the library's charge point client. Flags: `--url ws://localhost:8887` (the gateway address), `--ids DEL-CP-001,DEL-CP-002,...` (must match `external_id` values from the seed file), `--speed 20` (time multiplier so a charge finishes in minutes).

Each simulated connector runs this loop:

```
Available --(plug in after random delay)--> Preparing
Preparing --(RemoteStart accepted)--> Charging (send MeterValues every few seconds)
Charging  --(RemoteStop or battery full)--> Finishing
Finishing --(unplug after delay)--> Available
any state --(random chance)--> Faulted --(recovers)--> Available
```

On start the charger sends BootNotification, then a Heartbeat every interval and a StatusNotification for each connector. Make the power curve a pure function so you can test it:

```go
// powerAt returns charging power in watts, t seconds after the session started (already scaled by --speed).
func powerAt(maxW, t float64) float64 {
	const (
		rampSeconds  = 30.0  // time to reach full power
		taperStart   = 600.0 // after this the car slows down
		taperSeconds = 300.0
	)
	switch {
	case t < rampSeconds:
		return maxW * t / rampSeconds
	case t < taperStart:
		return maxW
	default:
		p := maxW * math.Exp(-(t-taperStart)/taperSeconds)
		return math.Max(p, maxW*0.1)
	}
}
```

Energy is the running sum of `power * seconds / 3600` in Wh. Report it as a cumulative meter reading (as real meters do).

Add these failure behaviours one at a time once the basics work: drop the connection and reconnect, go silent (no heartbeat), send a message twice, send a status out of order, and queue messages while offline and send them after reconnecting.

**10. `internal/jobs/offline.go`**: a background loop. It shows the standard ticker plus `select` pattern you will reuse for every job.

```go
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
)

func RunOfflineDetector(ctx context.Context, svc *chargers.Service, every, staleAfter time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := svc.MarkStaleOffline(ctx, time.Now().Add(-staleAfter))
			if err != nil {
				slog.Error("offline detector failed", "error", err)
				continue
			}
			if n > 0 {
				slog.Info("chargers marked offline", "count", n)
			}
		}
	}
}
```

**11. Update `cmd/api/main.go`**: create the bus, registry, chargers service and OCPP server; start `ocppServer.Run(ctx)` and `jobs.RunOfflineDetector(ctx, ...)` in goroutines using the same shutdown context as the HTTP server; add `OCPP_PORT` and `OCPP_SHARED_SECRET` to the config and `.env.example`. (In stage 7 you can move the gateway to `cmd/gateway`.)

### 4.2 Checks

```bash
make up && make migrate-up && make seed
make run                                            # terminal 1: API + OCPP gateway
go run ./cmd/simulator --url ws://localhost:8887 --ids DEL-CP-001,DEL-CP-002 --speed 20   # terminal 2
make psql
  SELECT external_id, status, last_heartbeat_at FROM chargers;
  SELECT status, count(*) FROM connectors GROUP BY status;
  SELECT * FROM connector_status_history ORDER BY id DESC LIMIT 10;
  SELECT charger_ext, action FROM ocpp_messages ORDER BY id DESC LIMIT 10;
```

- Stop the simulator: after your stale timeout (for example 90 s) the chargers become `offline` and their connectors `unavailable`.
- Start two simulators with the same id: decide what the gateway should do (reject the second one is the safest) and write it down.
- `GET /api/v1/stations/1` shows the current statuses.

### 4.3 Common mistakes
- Sharing a map between goroutines without a lock (data race). Run `go test -race ./...` and `go run -race`.
- Blocking in a handler. The charger times out and retries.
- Ignoring `ctx` cancellation, so shutdown hangs.
- Trusting the order of messages. That is why the status update has the timestamp condition.
- Letting the bus carry money-related events. It is lossy by design.

**Commit:** `git commit -am "feat: provider interface, events, ocpp gateway, simulator, live status"`

---

## STAGE 5: Sessions, tariffs, billing, invoices (30-40 hours)

**Goal:** a driver starts a charge on a simulated charger, sees energy and cost grow, stops it, and gets a correct bill and invoice. Two people can never start on the same connector.

**Concepts:** state machines, compare-and-set updates, database transactions, row locks (`FOR UPDATE`), partial unique indexes, idempotency keys, JSON snapshots, integer money maths, pure functions and table-driven tests, interfaces for dependencies that don't exist yet.

**Order problem and its fix:** sessions need a wallet hold, but the wallet is built in stage 6. Solve it with an interface. Define `Wallet` inside the `sessions` package and give it a do-nothing implementation now. In stage 6 you swap in the real wallet without changing the sessions logic.

**How it connects:**
```
POST /sessions/start --> sessions.Handler --> sessions.Service
     sessions.Service --(tx)--> connector lock + session insert + Wallet.Hold
     sessions.Service --> provider.StartSession --> ocpp --> charger
charger StartTransaction --> ocpp handler --> sessions.Service.StartTransaction  (direct call)
charger MeterValues --> bus --> sessions.Consumer --> sessions.Service.RecordMeterValue
charger StopTransaction --> ocpp handler --> sessions.Service.StopTransaction
     --(tx)--> billing.Calculate + Wallet.Capture + invoice insert + status completed
```

### 5.1 Files, in this order

**1. Migration `000004_tariffs_sessions`**. `up`:

```sql
CREATE TABLE tariffs (
    id                          BIGSERIAL PRIMARY KEY,
    name                        TEXT        NOT NULL,
    scope                       TEXT        NOT NULL CHECK (scope IN ('global', 'station', 'charger')),
    scope_id                    BIGINT,
    default_price_per_kwh_paise BIGINT      NOT NULL CHECK (default_price_per_kwh_paise > 0),
    service_fee_paise           BIGINT      NOT NULL DEFAULT 0,
    idle_fee_per_min_paise      BIGINT      NOT NULL DEFAULT 0,
    idle_grace_min              INT         NOT NULL DEFAULT 0,
    gst_percent                 INT         NOT NULL DEFAULT 18 CHECK (gst_percent BETWEEN 0 AND 100),
    valid_from                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    valid_to                    TIMESTAMPTZ
);

CREATE TABLE tariff_rules (
    id                  BIGSERIAL PRIMARY KEY,
    tariff_id           BIGINT NOT NULL REFERENCES tariffs (id) ON DELETE CASCADE,
    start_minute        INT    NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
    end_minute          INT    NOT NULL CHECK (end_minute BETWEEN 1 AND 1440),
    price_per_kwh_paise BIGINT NOT NULL CHECK (price_per_kwh_paise > 0)
);

CREATE TABLE sessions (
    id                BIGSERIAL PRIMARY KEY,
    user_id           BIGINT      NOT NULL REFERENCES users (id),
    connector_id      BIGINT      NOT NULL REFERENCES connectors (id),
    status            TEXT        NOT NULL CHECK (status IN ('pending', 'starting', 'active', 'stopping', 'completed', 'failed')),
    id_tag            TEXT        NOT NULL UNIQUE,
    idempotency_key   TEXT        NOT NULL,
    start_meter_wh    BIGINT,
    stop_meter_wh     BIGINT,
    energy_wh         BIGINT      NOT NULL DEFAULT 0,
    tariff_snapshot   JSONB       NOT NULL,
    hold_amount_paise BIGINT      NOT NULL CHECK (hold_amount_paise >= 0),
    amount_paise      BIGINT      NOT NULL DEFAULT 0,
    started_at        TIMESTAMPTZ,
    ended_at          TIMESTAMPTZ,
    stop_reason       TEXT        NOT NULL DEFAULT '',
    failure_reason    TEXT        NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, idempotency_key)
);

-- The database itself guarantees one live session per connector.
CREATE UNIQUE INDEX uniq_active_session_per_connector
    ON sessions (connector_id) WHERE status IN ('pending', 'starting', 'active', 'stopping');
CREATE INDEX idx_sessions_user ON sessions (user_id, created_at DESC);

CREATE TABLE meter_values (
    id          BIGSERIAL PRIMARY KEY,
    session_id  BIGINT      NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    recorded_at TIMESTAMPTZ NOT NULL,
    energy_wh   BIGINT      NOT NULL,
    power_w     BIGINT      NOT NULL DEFAULT 0,
    UNIQUE (session_id, recorded_at)
);

CREATE SEQUENCE invoice_seq;

CREATE TABLE invoices (
    id             BIGSERIAL PRIMARY KEY,
    invoice_number TEXT        NOT NULL UNIQUE,
    session_id     BIGINT      NOT NULL UNIQUE REFERENCES sessions (id),
    user_id        BIGINT      NOT NULL REFERENCES users (id),
    subtotal_paise BIGINT      NOT NULL,
    tax_paise      BIGINT      NOT NULL,
    total_paise    BIGINT      NOT NULL,
    line_items     JSONB       NOT NULL,
    issued_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

`down`: drop `invoices`, `invoice_seq`, `meter_values`, `sessions`, `tariff_rules`, `tariffs` (in that order).

The transaction id sent to chargers is simply `sessions.id`.

Add a default tariff once (run in `make psql`, or add it to your seed program):

```sql
INSERT INTO tariffs (name, scope, default_price_per_kwh_paise, service_fee_paise, gst_percent)
VALUES ('Default demo tariff', 'global', 1800, 0, 18) RETURNING id;
-- use the returned id: cheaper at night, 22:00 (minute 1320) to 06:00 (minute 360)
INSERT INTO tariff_rules (tariff_id, start_minute, end_minute, price_per_kwh_paise) VALUES (1, 1320, 360, 1400);
```

**2. `internal/billing/billing.go`**: pure maths with no database and no HTTP. It is the most important code to test. All money is `int64` paise. Time-of-day rates use IST.

```go
package billing

import (
	"fmt"
	"time"
)

// India has no daylight saving, so a fixed offset is exact and needs no timezone database.
var ist = time.FixedZone("IST", 5*3600+30*60)

type Rule struct {
	StartMinute      int   `json:"start_minute"` // minutes after midnight IST, inclusive
	EndMinute        int   `json:"end_minute"`   // exclusive; may be smaller than StartMinute for overnight windows
	PricePerKWhPaise int64 `json:"price_per_kwh_paise"`
}

type Tariff struct {
	DefaultPricePerKWhPaise int64  `json:"default_price_per_kwh_paise"`
	Rules                   []Rule `json:"rules"`
	ServiceFeePaise         int64  `json:"service_fee_paise"`
	IdleFeePerMinPaise      int64  `json:"idle_fee_per_min_paise"`
	IdleGraceMin            int    `json:"idle_grace_min"`
	GSTPercent              int64  `json:"gst_percent"`
}

type Reading struct {
	At       time.Time
	EnergyWh int64 // cumulative meter value
}

type Line struct {
	Description string `json:"description"`
	AmountPaise int64  `json:"amount_paise"`
}

type Bill struct {
	Lines         []Line `json:"lines"`
	EnergyWh      int64  `json:"energy_wh"`
	SubtotalPaise int64  `json:"subtotal_paise"`
	TaxPaise      int64  `json:"tax_paise"`
	TotalPaise    int64  `json:"total_paise"`
}

type Input struct {
	Tariff      Tariff
	Readings    []Reading // ordered by time; first is the meter at session start
	IdleMinutes int       // minutes still plugged in after charging stopped
}

func priceAt(t Tariff, at time.Time) int64 {
	local := at.In(ist)
	minute := local.Hour()*60 + local.Minute()
	for _, r := range t.Rules {
		inside := false
		if r.StartMinute <= r.EndMinute {
			inside = minute >= r.StartMinute && minute < r.EndMinute
		} else { // overnight window such as 22:00 to 06:00
			inside = minute >= r.StartMinute || minute < r.EndMinute
		}
		if inside {
			return r.PricePerKWhPaise
		}
	}
	return t.DefaultPricePerKWhPaise
}

// EnergyCharge prices every interval between two readings at the rate in force when the interval began.
// It sums in paise*Wh and rounds once at the end, so there is no per-interval rounding drift.
func EnergyCharge(t Tariff, readings []Reading) (paise, wh int64) {
	var paiseWh int64
	for i := 1; i < len(readings); i++ {
		delta := readings[i].EnergyWh - readings[i-1].EnergyWh
		if delta <= 0 { // duplicate or reset: ignore
			continue
		}
		paiseWh += delta * priceAt(t, readings[i-1].At)
		wh += delta
	}
	return (paiseWh + 500) / 1000, wh // round half up from paise*Wh to paise per kWh
}

func Calculate(in Input) Bill {
	energyPaise, wh := EnergyCharge(in.Tariff, in.Readings)
	lines := []Line{{Description: "Energy charge", AmountPaise: energyPaise}}
	subtotal := energyPaise

	if in.Tariff.ServiceFeePaise > 0 {
		lines = append(lines, Line{"Service fee", in.Tariff.ServiceFeePaise})
		subtotal += in.Tariff.ServiceFeePaise
	}
	if idle := in.IdleMinutes - in.Tariff.IdleGraceMin; idle > 0 && in.Tariff.IdleFeePerMinPaise > 0 {
		fee := int64(idle) * in.Tariff.IdleFeePerMinPaise
		lines = append(lines, Line{"Idle fee", fee})
		subtotal += fee
	}

	tax := (subtotal*in.Tariff.GSTPercent + 50) / 100 // round half up
	lines = append(lines, Line{fmt.Sprintf("GST @ %d%%", in.Tariff.GSTPercent), tax})

	return Bill{Lines: lines, EnergyWh: wh, SubtotalPaise: subtotal, TaxPaise: tax, TotalPaise: subtotal + tax}
}
```

Write `billing_test.go` as a table-driven test. Cases to include:

| Case | Setup | Expect |
|---|---|---|
| Flat rate | 20 000 Wh at 2000 paise/kWh, GST 18% | energy 40000, GST 7200, total 47200 |
| Night rate | readings fully inside 22:00 to 06:00 IST | uses the night price |
| Crossing a boundary | one interval before 22:00, one after | each priced at its own rate |
| Duplicate reading | same `EnergyWh` twice | no extra energy |
| Meter reset | energy goes down | negative delta ignored |
| Rounding | tiny deltas, such as 1 Wh | one rounding at the end |
| Service and idle fee | grace 10 min, idle 15 min | idle fee for 5 minutes |
| Zero energy | one reading only | energy 0, total is only fees plus GST |

Build `time.Time` values in tests with `time.Date(..., ist)` so you control the IST hour.

**3. `internal/tariffs/` (model.go, repository.go)**: loads the tariff that applies. Specific beats general: charger tariff, then station tariff, then the global one.

```sql
SELECT id, default_price_per_kwh_paise, service_fee_paise, idle_fee_per_min_paise, idle_grace_min, gst_percent
FROM tariffs
WHERE ((scope = 'charger' AND scope_id = $1) OR (scope = 'station' AND scope_id = $2) OR scope = 'global')
  AND valid_from <= now() AND (valid_to IS NULL OR valid_to > now())
ORDER BY CASE scope WHEN 'charger' THEN 1 WHEN 'station' THEN 2 ELSE 3 END
LIMIT 1;
```

Then `SELECT start_minute, end_minute, price_per_kwh_paise FROM tariff_rules WHERE tariff_id = $1`. Return a `billing.Tariff`. If none is found, return an error and fail the start.

**4. `internal/sessions/state.go`**: the allowed moves. Everything else is rejected.

```go
package sessions

type Status string

const (
	StatusPending   Status = "pending"
	StatusStarting  Status = "starting"
	StatusActive    Status = "active"
	StatusStopping  Status = "stopping"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

var allowed = map[Status][]Status{
	StatusPending:  {StatusStarting, StatusFailed},
	StatusStarting: {StatusActive, StatusFailed},
	StatusActive:   {StatusStopping, StatusCompleted, StatusFailed},
	StatusStopping: {StatusCompleted, StatusFailed},
}

func CanTransition(from, to Status) bool {
	for _, s := range allowed[from] {
		if s == to {
			return true
		}
	}
	return false
}

func (s Status) IsLive() bool {
	return s == StatusPending || s == StatusStarting || s == StatusActive || s == StatusStopping
}
```

Test every allowed and every forbidden pair (for example `completed -> active` must be false).

**5. `internal/sessions/model.go`**: the `Session` struct (ids, status, connector id, energy, amount, timestamps, tariff snapshot as `billing.Tariff`), plus the errors the handler maps to HTTP codes:

```go
var (
	ErrNotFound             = errors.New("session not found")
	ErrConnectorBusy        = errors.New("connector already in use")
	ErrConnectorUnavailable = errors.New("connector not available for charging")
	ErrInsufficientBalance  = errors.New("insufficient wallet balance")
	ErrInvalidState         = errors.New("operation not allowed in this session state")
	ErrProviderFailed       = errors.New("charger did not accept the command")
)
```

(The wallet package will return its own `ErrInsufficientBalance`. Map it to the sessions one in the service, or define it once in a tiny shared package. Decide and keep it consistent.)

**6. `internal/sessions/repository.go`**: SQL only. Write these functions (each takes a `DBTX`, so the service can call them inside a transaction):

| Function | SQL idea |
|---|---|
| `LockConnector(ctx, id)` | `SELECT co.status, co.connector_number, ch.id, ch.external_id, ch.status, ch.station_id FROM connectors co JOIN chargers ch ON ch.id = co.charger_id WHERE co.id = $1 FOR UPDATE OF co` |
| `Insert(ctx, s)` | `INSERT INTO sessions (...) VALUES (...) RETURNING id`. If Postgres code `23505` on `uniq_active_session_per_connector`, return `ErrConnectorBusy`. If it is on `(user_id, idempotency_key)`, load and return the existing session |
| `Transition(ctx, id, from, to)` | `UPDATE sessions SET status=$3, updated_at=now() WHERE id=$1 AND status=$2` and return `ErrInvalidState` if 0 rows changed. This compare-and-set is how you avoid two requests moving a session at once |
| `GetByID`, `GetForUpdate`, `ListByUser` | plain selects (`FOR UPDATE` on the second) |
| `GetByIDTag(ctx, tag)` | find the session an OCPP message belongs to |
| `MarkActive(ctx, id, meterStart, at)` | `UPDATE ... SET status='active', start_meter_wh=$2, started_at=$3 WHERE id=$1 AND status IN ('starting','pending')` |
| `InsertMeterValue(ctx, id, at, wh, w)` | `INSERT ... ON CONFLICT (session_id, recorded_at) DO NOTHING` |
| `ListMeterValues(ctx, id)` | ordered by `recorded_at` |
| `Complete(ctx, id, stopMeter, energy, amount, reason, at)` | final update to `completed` |
| `Fail(ctx, id, reason)` | update to `failed` |

**7. `internal/sessions/service.go`**: the heart of the project. Dependencies are passed in through the constructor, mostly as small interfaces:

```go
type Wallet interface {
	Hold(ctx context.Context, tx pgx.Tx, userID, sessionID, amountPaise int64) error
	Capture(ctx context.Context, tx pgx.Tx, userID, sessionID, holdPaise, finalPaise int64) error
	Release(ctx context.Context, tx pgx.Tx, userID, sessionID, holdPaise int64) error
}

type TariffSource interface {
	Find(ctx context.Context, chargerID, stationID int64) (billing.Tariff, error)
}

type Hub interface { // live updates; a no-op until stage 7
	Publish(sessionID int64, data any)
}

type Service struct {
	pool     *pgxpool.Pool
	repo     *Repository
	wallet   Wallet
	tariffs  TariffSource
	provider provider.ChargerProvider
	hub      Hub
	holdPaise int64 // from config, for example 20000 (Rs 200)
}
```

For stage 5 only, add a stub that satisfies `Wallet` and does nothing (`type freeWallet struct{}` with three empty methods). Stage 6 replaces it.

**`Start(ctx, userID, connectorID, idemKey)`** in order:

1. Load the connector context outside the transaction for the tariff (charger id, station id).
2. Find the tariff and keep it (it becomes `tariff_snapshot`).
3. Create an `id_tag` (a random string such as `S-` plus 12 hex characters). It identifies this session to the charger.
4. `database.WithTx`:
   1. `LockConnector` (`FOR UPDATE`). If the charger is not `online`, or the connector status is not `available` or `preparing`, return `ErrConnectorUnavailable`.
   2. `Insert` the session as `pending` (the unique index returns `ErrConnectorBusy` if someone beat you to it; the idempotency key returns the existing session on a retry).
   3. `Wallet.Hold(tx, userID, sessionID, holdPaise)`. It fails with insufficient balance if the user can't cover it, and the whole transaction rolls back.
5. After the commit, `Transition(pending -> starting)`, then call `provider.StartSession(ctx with a 10 s timeout)`.
6. If the provider call fails, run a second transaction: `Transition(starting -> failed)` and `Wallet.Release`. Return `ErrProviderFailed`.
7. Return the session (the handler answers `202 Accepted`; the session becomes `active` when the charger confirms).

**`StartTransaction(ctx, chargerExtID, connector int, idTag string, meterStartWh int64, at time.Time) (int64, error)`** (called by the OCPP handler):

1. `GetByIDTag`. If unknown, return an error (the charger will get `Invalid`).
2. If the session is already `active` with the same tag, return its id again (idempotent, because chargers resend).
3. `MarkActive`, and return `session.id` as the transaction id.

**`RecordMeterValue(ctx, sessionID, at, energyWh, powerW)`** (called by the bus consumer):

1. Insert the reading (duplicates are ignored).
2. Load all readings and compute the running cost with `billing.Calculate`.
3. `hub.Publish(sessionID, {energy_wh, power_w, cost_paise, ...})`.
4. If the running total reaches about 95% of the hold, call `Stop` internally (auto-stop), so the user can never run past what is held.

**`Stop(ctx, userID, sessionID)`**: owner check (return `ErrNotFound` for another user's session, so ids can't be probed), `Transition(active -> stopping)`, then `provider.StopSession`. The charger then sends StopTransaction.

**`StopTransaction(ctx, transactionID, meterStopWh int64, reason string, at time.Time) error`**:

1. In one transaction, `GetForUpdate`. If the session is already `completed` or `failed`, return nil (idempotent).
2. Load the readings, append the final reading (`meterStopWh` at `at`), compute `billing.Calculate`.
3. Cap the amount at the hold if it somehow exceeds it.
4. `Wallet.Capture(hold, amount)`. If the amount is 0, call `Wallet.Release` instead.
5. `Complete` the session and insert the invoice (see below).
6. Commit. After that, publish the final update.

**Invoice** (in `internal/invoices/`): inside the same transaction as completion, get `nextval('invoice_seq')`, build the number such as `EV-2026-000123`, and insert one row with the bill's lines as JSON. (Real GST invoices have strict numbering rules. For this project a simple unique series is fine, and the README should say so.)

**8. `internal/sessions/consumer.go`**: reads `MeterValue` events from the bus and calls `RecordMeterValue`.

```go
func (s *Service) RunConsumer(ctx context.Context, ch <-chan events.Event) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-ch:
			if e.Type != events.MeterValue {
				continue
			}
			if err := s.RecordMeterValue(ctx, e.TransactionID, e.At, e.EnergyWh, e.PowerW); err != nil {
				slog.Error("record meter value", "session", e.TransactionID, "error", err)
			}
		}
	}
}
```

**9. `internal/sessions/handler.go`**: endpoints. All behind `auth.RequireAuth`.

| Endpoint | Behaviour |
|---|---|
| `POST /api/v1/sessions/start` body `{"connector_id": 1}` and header `Idempotency-Key` (required) | `202` with the session |
| `POST /api/v1/sessions/:id/stop` | `202` |
| `GET /api/v1/sessions/:id` | session with energy, cost so far, status |
| `GET /api/v1/sessions` | history, newest first |
| `GET /api/v1/sessions/:id/invoice` | invoice JSON |

Error mapping: `ErrConnectorBusy` and `ErrConnectorUnavailable` to `409`, `ErrInsufficientBalance` to `422` with code `INSUFFICIENT_BALANCE`, `ErrNotFound` to `404`, `ErrInvalidState` to `409`, `ErrProviderFailed` to `502`, anything else to `500`.

**10. Finish the OCPP side.** In `ocpp`: implement `provider.ChargerProvider` on your server (`StartSession` sends RemoteStartTransaction with the idTag and connector number; `StopSession` sends RemoteStopTransaction with the transaction id). Wait for the charger's answer with a timeout. In the handlers: `Authorize` accepts an idTag only if a session with that tag exists in `starting` state; `StartTransaction` calls `sessions.Service.StartTransaction`; `MeterValues` publishes `MeterValue` events (with `TransactionID`, `EnergyWh` and `PowerW`); `StopTransaction` calls `sessions.Service.StopTransaction`. To avoid an import cycle (`sessions` imports `provider`, and `ocpp` imports `sessions`), give `ocpp` a small interface of its own with just those two methods.

**11. Router wiring and `main.go`**: build the tariff repository, sessions service (with the OCPP server as provider and the stub wallet), the handler, and routes. Start `sessions.RunConsumer` as a goroutine with `bus.Subscribe(256)`.

**12. Simulator additions**: handle RemoteStartTransaction (reply Accepted when the connector is `Preparing` or `Available`, then send StartTransaction with the idTag and a meter start value, then StatusNotification `Charging`); send MeterValues on a timer using `powerAt`; handle RemoteStopTransaction (send StopTransaction with the final meter and StatusNotification `Finishing`, then `Available` after a delay).

### 5.2 Checks

```bash
# terminals: make run  |  simulator running
curl -s -X POST localhost:8080/api/v1/sessions/start \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: demo-1' -d '{"connector_id": 1}' | jq
curl -s localhost:8080/api/v1/sessions/1 -H "Authorization: Bearer $TOKEN" | jq   # repeat: energy rises
curl -s -X POST localhost:8080/api/v1/sessions/1/stop -H "Authorization: Bearer $TOKEN"
curl -s localhost:8080/api/v1/sessions/1/invoice -H "Authorization: Bearer $TOKEN" | jq
```

| Test | Expected |
|---|---|
| Start with the same `Idempotency-Key` twice | Same session returned, one session row |
| Two users start on one connector at the same moment (`curl ... &` twice) | One `202`, one `409` |
| Start on an offline charger | `409` |
| Stop twice | Second call is rejected cleanly, no double billing |
| Kill the simulator mid-session | Session stays active; a bill is produced when it reconnects or when the reaper closes it (stage 7) |
| `make test` | Billing and state tests pass |

### 5.3 Common mistakes
- Using `float64` for money or energy.
- Checking "is the connector free?" and inserting in two separate steps without a lock or unique index (race).
- Doing the provider call inside the database transaction (a slow charger would hold locks).
- Letting the bus carry StartTransaction or StopTransaction.
- Computing the bill from wall-clock time instead of meter values.

**Commit:** `git commit -am "feat: sessions, tariffs, billing, invoices"`

---

## STAGE 6: Wallet, UPI payments, webhooks (25-35 hours)

**Goal:** a driver tops up the wallet through a (test-mode) UPI order, and sessions pay from it using holds. A webhook that arrives twice credits once. Wallet balance always equals the sum of the ledger.

**Concepts:** ledger accounting, row locks, idempotency keys, HMAC signatures, raw request bodies, webhooks and retries, reconciliation, race-condition tests.

**Simulated, not real:** this is a demonstration ledger, not a licensed wallet. Use the gateway's **test mode** (or the mock gateway below). Check the current RBI rules before ever handling real users' money.

**How it connects:**
```
POST /wallet/topup --> payments.Service --> gateway.CreateOrder --> payments row (pending)
user pays (test mode) --> gateway --> POST /payments/webhook
   --> verify signature --> (tx) webhook_events insert + payment update + wallet.Topup
sessions.Service --(tx)--> wallet.Hold / Capture / Release
```

### 6.1 Files, in this order

**1. Migration `000005_wallet_payments`**. `up` (note the order: `payments` before `wallet_ledger`):

```sql
CREATE TABLE payments (
    id                 BIGSERIAL PRIMARY KEY,
    user_id            BIGINT      NOT NULL REFERENCES users (id),
    gateway            TEXT        NOT NULL,
    gateway_order_id   TEXT        UNIQUE,
    gateway_payment_id TEXT,
    idempotency_key    TEXT        NOT NULL,
    amount_paise       BIGINT      NOT NULL CHECK (amount_paise > 0),
    status             TEXT        NOT NULL CHECK (status IN ('created', 'pending', 'succeeded', 'failed', 'refunded')),
    method             TEXT        NOT NULL DEFAULT 'upi',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, idempotency_key)
);

CREATE TABLE wallets (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT      NOT NULL UNIQUE REFERENCES users (id),
    balance_paise BIGINT      NOT NULL DEFAULT 0,
    held_paise    BIGINT      NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT wallet_non_negative CHECK (balance_paise >= 0 AND held_paise >= 0 AND held_paise <= balance_paise)
);

CREATE TABLE wallet_ledger (
    id                  BIGSERIAL PRIMARY KEY,
    wallet_id           BIGINT      NOT NULL REFERENCES wallets (id),
    entry_type          TEXT        NOT NULL CHECK (entry_type IN ('topup', 'hold', 'capture', 'hold_release', 'refund', 'adjustment')),
    amount_paise        BIGINT      NOT NULL CHECK (amount_paise > 0),
    balance_after_paise BIGINT      NOT NULL,
    held_after_paise    BIGINT      NOT NULL,
    session_id          BIGINT REFERENCES sessions (id),
    payment_id          BIGINT REFERENCES payments (id),
    idempotency_key     TEXT        NOT NULL UNIQUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ledger_wallet ON wallet_ledger (wallet_id, id DESC);

CREATE TABLE webhook_events (
    id           BIGSERIAL PRIMARY KEY,
    gateway      TEXT        NOT NULL,
    event_id     TEXT        NOT NULL,
    type         TEXT        NOT NULL,
    payload      JSONB       NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (gateway, event_id)
);
```

`down`: drop `webhook_events`, `wallet_ledger`, `wallets`, `payments`.

**Wallet rules (write them as a comment at the top of `wallet/service.go`):**

| Ledger entry | Effect on `balance` | Effect on `held` |
|---|---|---|
| `topup` | + amount | none |
| `hold` | none | + amount (needs `balance - held >= amount`) |
| `capture` (final charge F, hold H) | - F | - H |
| `hold_release` (hold H) | none | - H |
| `refund` | + amount | none |

`available = balance - held`. A row is **never** edited. Mistakes are fixed with a reversing row.

**2. `internal/wallet/service.go`**: every change goes through one function that locks the wallet row, skips repeats by idempotency key, checks the rules, writes the ledger row, and updates the totals.

```go
package wallet

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrInsufficientBalance = errors.New("insufficient wallet balance")

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type entry struct {
	Type      string
	Amount    int64
	DBalance  int64 // change to balance
	DHeld     int64 // change to held
	SessionID *int64
	PaymentID *int64
	Key       string
}

// apply must be called inside a transaction. It reports whether anything changed.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, userID int64, e entry) (bool, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return false, fmt.Errorf("ensure wallet: %w", err)
	}

	var walletID, balance, held int64
	err := tx.QueryRow(ctx,
		`SELECT id, balance_paise, held_paise FROM wallets WHERE user_id = $1 FOR UPDATE`, userID).
		Scan(&walletID, &balance, &held)
	if err != nil {
		return false, fmt.Errorf("lock wallet: %w", err)
	}

	// The row lock makes this check race-free for the same wallet.
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM wallet_ledger WHERE idempotency_key = $1)`, e.Key).Scan(&exists); err != nil {
		return false, fmt.Errorf("check idempotency key: %w", err)
	}
	if exists {
		return false, nil // already applied: do nothing
	}

	newBalance, newHeld := balance+e.DBalance, held+e.DHeld
	if newBalance < 0 || newHeld < 0 || newHeld > newBalance {
		return false, ErrInsufficientBalance
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_ledger
		  (wallet_id, entry_type, amount_paise, balance_after_paise, held_after_paise, session_id, payment_id, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		walletID, e.Type, e.Amount, newBalance, newHeld, e.SessionID, e.PaymentID, e.Key); err != nil {
		return false, fmt.Errorf("insert ledger: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE wallets SET balance_paise = $2, held_paise = $3, updated_at = now() WHERE id = $1`,
		walletID, newBalance, newHeld); err != nil {
		return false, fmt.Errorf("update wallet: %w", err)
	}
	return true, nil
}

func (s *Service) Topup(ctx context.Context, tx pgx.Tx, userID, paymentID, amount int64) error {
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "topup", Amount: amount, DBalance: amount, PaymentID: &paymentID,
		Key: fmt.Sprintf("topup:payment:%d", paymentID),
	})
	return err
}

func (s *Service) Hold(ctx context.Context, tx pgx.Tx, userID, sessionID, amount int64) error {
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "hold", Amount: amount, DHeld: amount, SessionID: &sessionID,
		Key: fmt.Sprintf("hold:session:%d", sessionID),
	})
	return err
}

// Capture takes the final charge from the balance and frees the whole hold.
func (s *Service) Capture(ctx context.Context, tx pgx.Tx, userID, sessionID, hold, final int64) error {
	if final > hold {
		final = hold // the session logic should prevent this; never take more than was held
	}
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "capture", Amount: final, DBalance: -final, DHeld: -hold, SessionID: &sessionID,
		Key: fmt.Sprintf("capture:session:%d", sessionID),
	})
	return err
}

func (s *Service) Release(ctx context.Context, tx pgx.Tx, userID, sessionID, hold int64) error {
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "hold_release", Amount: hold, DHeld: -hold, SessionID: &sessionID,
		Key: fmt.Sprintf("release:session:%d", sessionID),
	})
	return err
}
```

`Capture` with `final == 0` must call `Release` instead, because ledger amounts must be positive (handle this in the sessions service, as written in stage 5). `*wallet.Service` now satisfies the `sessions.Wallet` interface, so swap it in where you used the stub.

Also write in the wallet package: `Get(ctx, userID)` (balance, held, `available = balance - held`) and `List(ctx, userID, limit, beforeID)` (ledger rows, newest first, paged by id).

**3. `internal/payments/gateway.go`**: the gateway behind an interface, so test mode, the mock and any future gateway are interchangeable.

```go
package payments

import (
	"context"
	"net/http"
)

type Order struct {
	GatewayOrderID string `json:"gateway_order_id"`
	AmountPaise    int64  `json:"amount_paise"`
	Currency       string `json:"currency"`
	CheckoutURL    string `json:"checkout_url,omitempty"`
}

type WebhookEvent struct {
	EventID          string
	Type             string // "payment.succeeded" or "payment.failed"
	GatewayOrderID   string
	GatewayPaymentID string
	AmountPaise      int64
}

type Gateway interface {
	Name() string
	CreateOrder(ctx context.Context, amountPaise int64, receipt string) (Order, error)
	VerifyWebhook(headers http.Header, body []byte) (WebhookEvent, error)
}
```

**4. `internal/payments/signature.go`**: HMAC verification, the standard way gateways prove a webhook is genuine. Use a constant-time compare.

```go
package payments

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func SignHMAC(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func VerifyHMAC(secret, body []byte, signatureHex string) bool {
	got, err := hex.DecodeString(signatureHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), got)
}
```

For a real gateway, copy its documented signature scheme exactly (header name, what is signed, encoding). Schemes differ.

**5. `internal/payments/mock.go`**: a gateway you control, so the whole flow works with no account. `CreateOrder` returns `mock_order_<random hex>`. `VerifyWebhook` checks the `X-Signature` header with `VerifyHMAC` and the `MOCK_WEBHOOK_SECRET` from config, then decodes a JSON body such as `{"event_id":"evt_1","type":"payment.succeeded","order_id":"mock_order_ab12","payment_id":"pay_1","amount_paise":50000}`. Return a typed error (`ErrBadSignature`) when the signature is wrong.

Add a **dev-only endpoint** (registered only when `APP_ENV=development`): `POST /api/v1/dev/payments/:order_id/pay` builds that JSON for the order, signs it, and sends it to your own webhook handler. It plays the part of the user paying in the gateway's UI.

**6. `internal/payments/service.go`**:

`CreateTopUp(ctx, userID, amountPaise, idemKey)`:
1. Validate the amount (for example between 1000 and 5 000 000 paise).
2. Insert a `payments` row with status `created`. On a repeat of the same `(user_id, idempotency_key)`, return the existing payment instead of creating a second order.
3. Call `gateway.CreateOrder`. On failure, set the payment to `failed`.
4. Save `gateway_order_id`, set `pending`, and return the order to the client.

`HandleWebhook(ctx, headers, body)`:

```go
func (s *Service) HandleWebhook(ctx context.Context, headers http.Header, body []byte) error {
	ev, err := s.gateway.VerifyWebhook(headers, body) // bad signature -> ErrBadSignature
	if err != nil {
		return err
	}

	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Insert first. If this event id was seen before, change nothing and report success.
		tag, err := tx.Exec(ctx, `
			INSERT INTO webhook_events (gateway, event_id, type, payload) VALUES ($1, $2, $3, $4)
			ON CONFLICT (gateway, event_id) DO NOTHING`,
			s.gateway.Name(), ev.EventID, ev.Type, body)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // duplicate delivery
		}

		var paymentID, userID, amount int64
		var status string
		err = tx.QueryRow(ctx, `
			SELECT id, user_id, amount_paise, status FROM payments
			WHERE gateway_order_id = $1 FOR UPDATE`, ev.GatewayOrderID).
			Scan(&paymentID, &userID, &amount, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			slog.Warn("webhook for unknown order", "order", ev.GatewayOrderID)
			return nil // nothing to retry; investigate from the logs
		}
		if err != nil {
			return err
		}

		switch ev.Type {
		case "payment.succeeded":
			if status == "succeeded" {
				return nil
			}
			if amount != ev.AmountPaise {
				return fmt.Errorf("amount mismatch for payment %d: expected %d got %d", paymentID, amount, ev.AmountPaise)
			}
			if _, err := tx.Exec(ctx,
				`UPDATE payments SET status = 'succeeded', gateway_payment_id = $2, updated_at = now() WHERE id = $1`,
				paymentID, ev.GatewayPaymentID); err != nil {
				return err
			}
			return s.wallet.Topup(ctx, tx, userID, paymentID, amount)
		case "payment.failed":
			_, err := tx.Exec(ctx, `UPDATE payments SET status = 'failed', updated_at = now() WHERE id = $1 AND status <> 'succeeded'`, paymentID)
			return err
		}
		return nil
	})
}
```

Because the dedupe insert and the credit are in the same transaction, a crash can't record the event without crediting, or credit without recording it. The wallet's own idempotency key (`topup:payment:<id>`) is a second safety net.

**7. `internal/payments/handler.go`**:

| Endpoint | Behaviour |
|---|---|
| `POST /api/v1/wallet/topup` (auth, `Idempotency-Key`) body `{"amount_paise": 50000}` | `201` with the order and payment |
| `POST /api/v1/payments/webhook` (no JWT) | Read the **raw body** with `io.ReadAll(c.Request.Body)` before any JSON parsing (the signature covers the exact bytes). Bad signature: `401`. Success or duplicate: `200`. Transient database error: `500`, so the gateway retries |

**8. `internal/wallet/handler.go`**: `GET /api/v1/wallet` (balance, held, available) and `GET /api/v1/wallet/transactions?limit=20&before_id=..`.

**9. Wiring:** create `wallet.NewService(pool)`, pass it to `sessions` in place of the stub and to `payments`. Add `PAYMENT_GATEWAY=mock`, `MOCK_WEBHOOK_SECRET` and `SESSION_HOLD_PAISE` to config and `.env.example`.

**10. Ledger integrity check** (a job, stage 7): the wallet totals must equal the ledger.

```sql
SELECT w.id
FROM wallets w
WHERE w.balance_paise <> COALESCE((
    SELECT SUM(CASE entry_type
                 WHEN 'topup'   THEN amount_paise
                 WHEN 'refund'  THEN amount_paise
                 WHEN 'capture' THEN -amount_paise
                 WHEN 'adjustment' THEN amount_paise
                 ELSE 0 END)
    FROM wallet_ledger l WHERE l.wallet_id = w.id), 0);
```

Any row returned is a bug. Alert on it.

### 6.2 Tests (write these, they are the point of the stage)

| Test | What it proves |
|---|---|
| Hold, capture, release happy paths | Totals and ledger match the rules table |
| Hold more than available | `ErrInsufficientBalance`, nothing written |
| Same hold key applied twice | Second call does nothing |
| 10 goroutines each try to hold 40% of the balance | At most 2 succeed, balance never negative |
| Duplicate webhook delivered 5 times, also in parallel | Wallet credited exactly once |
| Webhook with a wrong signature | Rejected, wallet unchanged |
| Webhook with a different amount than the order | Rejected, wallet unchanged |
| After any run, ledger sum equals balance | The integrity query returns no rows |

Run these against a real Postgres (see stage 8).

### 6.3 Checks

```bash
curl -s -X POST localhost:8080/api/v1/wallet/topup -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: topup-1' -d '{"amount_paise": 50000}' | jq
# take gateway_order_id from the response
curl -s -X POST localhost:8080/api/v1/dev/payments/<ORDER_ID>/pay          # call it twice
curl -s localhost:8080/api/v1/wallet -H "Authorization: Bearer $TOKEN" | jq   # balance 50000 once
```

Then run a full charge: top up, start a session (hold appears in `held_paise`), stop it, and check that `balance` dropped by the invoice total, `held` is back to 0, and `/wallet/transactions` shows `topup`, `hold`, `capture`.

### 6.4 Common mistakes
- Updating the balance without writing a ledger row, or the reverse.
- Reading the balance, then writing it back (lost update). Always lock the row.
- Crediting the wallet from the "payment succeeded" client callback instead of the verified webhook.
- Parsing the webhook JSON before verifying the signature over the raw bytes.
- Returning `200` to a webhook that failed to save, so the gateway never retries.

**Commit:** `git commit -am "feat: wallet ledger, upi top-up, webhooks"`

---

## STAGE 7: Live updates, Redis, background jobs, hardening (20-30 hours)

**Goal:** a client can watch a session update live, stuck sessions fix themselves, abusive clients are rate limited, and the system keeps working when parts restart.

**Concepts:** server-sent events (SSE), pub/sub, fan-out, goroutine lifecycle, advisory locks, rate limiting, readiness vs liveness, graceful shutdown.

**How it connects:**
```
sessions.Service.RecordMeterValue --> Hub.Publish --> SSE handler --> client
chargers.Service (status change)  --> Hub (station topic) --> SSE
cmd/worker --> jobs.Runner --> offline detector, session reaper, payment reconciliation, ledger check
Redis: rate limits, (later) charger->gateway map and command pub/sub
```

### 7.1 Files, in this order

**1. Add Redis to `docker-compose.yml`** and a client:

```yaml
  redis:
    image: redis:7
    container_name: ev_redis
    restart: unless-stopped
    ports:
      - "127.0.0.1:6379:6379"
```

```bash
go get github.com/redis/go-redis/v9
```

Add `REDIS_ADDR=localhost:6379` to the config. Create `internal/redisx/redisx.go` with `Connect(ctx, addr)` that builds a client and pings it.

**2. `internal/sessions/hub.go`**: the in-process hub that implements the `Hub` interface from stage 5. Each SSE connection subscribes to one session's topic.

```go
package sessions

import (
	"encoding/json"
	"sync"
)

type MemoryHub struct {
	mu   sync.RWMutex
	subs map[int64]map[chan []byte]struct{}
}

func NewMemoryHub() *MemoryHub { return &MemoryHub{subs: map[int64]map[chan []byte]struct{}{}} }

func (h *MemoryHub) Subscribe(sessionID int64) (<-chan []byte, func()) {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	if h.subs[sessionID] == nil {
		h.subs[sessionID] = map[chan []byte]struct{}{}
	}
	h.subs[sessionID][ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		delete(h.subs[sessionID], ch)
		h.mu.Unlock()
	}
	return ch, cancel
}

func (h *MemoryHub) Publish(sessionID int64, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[sessionID] {
		select {
		case ch <- b:
		default: // slow client: drop this update, the next one replaces it
		}
	}
}
```

This works inside one process. When you run several API instances, replace `Publish` with a Redis `PUBLISH` on channel `session:<id>` and have each instance subscribe and feed its local hub. The SSE handler does not change.

**3. SSE endpoint** `GET /api/v1/sessions/:id/stream` in `sessions/handler.go`. Check the user owns the session first, send the current state at once, then stream updates, and send a comment line every 15 seconds so proxies keep the connection open.

```go
func (h *Handler) Stream(c *gin.Context) {
	// 1. parse id, load session, check owner (return 404 if not the user's)
	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "streaming not supported")
		return
	}

	updates, cancel := h.hub.Subscribe(sessionID)
	defer cancel()

	// 2. write the current snapshot first: fmt.Fprintf(w, "data: %s\n\n", snapshotJSON); flusher.Flush()

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-c.Request.Context().Done(): // client disconnected
			return
		case b := <-updates:
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}
```

Test it with `curl -N -H "Authorization: Bearer $TOKEN" localhost:8080/api/v1/sessions/1/stream` while a simulated charge runs.

**4. Rate limiting** `internal/httpx/ratelimit.go`: a fixed-window counter in Redis. Apply a strict limit to `/auth/login` and `/auth/signup` (by IP), and a looser one to everything else (by user id).

```go
func RateLimit(rdb *redis.Client, limit int64, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		bucket := time.Now().Unix() / int64(window.Seconds())
		key := fmt.Sprintf("rl:%s:%d", keyFn(c), bucket)

		n, err := rdb.Incr(ctx, key).Result()
		if err != nil { // Redis down: let the request through rather than block everyone
			c.Next()
			return
		}
		if n == 1 {
			rdb.Expire(ctx, key, window)
		}
		if n > limit {
			c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
			Error(c, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests, slow down")
			return
		}
		c.Next()
	}
}
```

**5. `internal/jobs/runner.go`**: runs each job on a schedule, and uses a Postgres **advisory lock** so that if you run two workers, only one executes a given job at a time.

```go
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Job struct {
	Name   string
	LockID int64 // unique per job
	Every  time.Duration
	Run    func(ctx context.Context) error
}

func RunAll(ctx context.Context, pool *pgxpool.Pool, jobs []Job) {
	for _, j := range jobs {
		go loop(ctx, pool, j)
	}
	<-ctx.Done()
}

func loop(ctx context.Context, pool *pgxpool.Pool, j Job) {
	t := time.NewTicker(j.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			runLocked(ctx, pool, j)
		}
	}
}

func runLocked(ctx context.Context, pool *pgxpool.Pool, j Job) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()

	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, j.LockID).Scan(&got); err != nil || !got {
		return // another worker is running this job
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, j.LockID)

	if err := j.Run(ctx); err != nil {
		slog.Error("job failed", "job", j.Name, "error", err)
	}
}
```

**6. The jobs** (one file each in `internal/jobs/`):

| Job | Every | What it does |
|---|---|---|
| `offline.go` (from stage 4) | 30 s | Chargers with no heartbeat for 90 s become `offline`; idle connectors `unavailable` |
| `reaper.go` | 30 s | (a) sessions `pending` or `starting` for over 60 s: mark `failed` and release the hold. (b) sessions `active` or `stopping` with no meter value for 10 minutes: close them using the last reading, bill, capture |
| `reconcile.go` | 5 min | Payments `pending` for over 15 min: ask the gateway for the order status (add `GetOrderStatus` to the `Gateway` interface) and apply the same idempotent credit path |
| `ledgercheck.go` | 1 h | Run the integrity query from stage 6; log an error for every mismatch |
| `cleanup.go` | 1 day | Delete old `ocpp_messages` and expired tokens |

Reaper queries:

```sql
-- stuck starts
SELECT id FROM sessions WHERE status IN ('pending', 'starting') AND created_at < now() - interval '60 seconds';

-- silent active sessions
SELECT s.id FROM sessions s
WHERE s.status IN ('active', 'stopping')
  AND COALESCE((SELECT max(recorded_at) FROM meter_values m WHERE m.session_id = s.id), s.started_at, s.created_at)
      < now() - interval '10 minutes';
```

The reaper calls service methods (`FailStuckStart(id)` and `ForceClose(id, "timeout")`), never raw SQL on money. `ForceClose` reuses the same completion code as `StopTransaction`.

**7. `cmd/worker/main.go`**: loads config, connects to the database (and the gateway client if needed), builds the same services, and calls `jobs.RunAll`. Remove the offline detector from `cmd/api`. (Running jobs in the API process is fine for a first version; the worker is the cleaner shape.)

**8. Readiness check**: add `GET /ready` that pings Postgres and Redis. `/health` says "the process is alive"; `/ready` says "it can serve traffic".

**9. Split the gateway (optional, when you are comfortable).** Move the OCPP server to `cmd/gateway/main.go`. Then the API can no longer call it directly, so:
- The API publishes commands (`start`, `stop`) to a Redis channel `gw:cmd:<chargerExternalID>`.
- Each gateway instance, when a charger connects, stores `charger -> instance` in Redis with a TTL refreshed by heartbeats, and subscribes to commands for its chargers.
- The `provider` implementation used by the API becomes a small Redis client that publishes the command and waits for a reply with a timeout.
- Events from chargers (status, meter values) are published by the gateway to Redis, and the API consumes them.

Do this only after everything else works. It is an architecture upgrade, not a feature.

**10. Reservations (optional "should have").** Table `reservations(id, user_id, connector_id, starts_at, expires_at, status, fee_paise)`; a partial unique index so a connector can't have overlapping live reservations; a job that expires reservations; `POST /reservations` that also sends ReserveNow or just blocks `Start` for other users. Add idle and no-show fees through the existing billing lines.

**11. Notifications (mock).** `notifications.Sender` interface with a `LogSender` that writes to the log. Send "session started", "session complete" and "low balance". For reliability, write a row to an `outbox_events` table in the same transaction as the state change and let a job send and mark it, so a crash can't lose the message.

### 7.2 Checks
- Start a charge and watch `curl -N .../stream` update every few seconds. Disconnect with Ctrl+C: the server must not leak the goroutine.
- Kill the simulator mid-session: within about 10 minutes the reaper closes and bills it.
- Hammer `/auth/login` with a loop: you get `429` after the limit.
- Stop Redis: the API still serves requests (rate limiting fails open) and `/ready` reports not ready.
- Run two workers: logs show each job running in only one of them.

**Commit:** `git commit -am "feat: live updates, redis, workers, hardening"`

---

## STAGE 8: Tests, CI, Docker, docs, demo (25-35 hours)

**Goal:** anyone can clone the repo, run one command, and see a correct, tested system.

### 8.1 Test layout

| Kind | Where | Needs |
|---|---|---|
| Unit | next to the code, `*_test.go` | nothing (billing, state machine, mapper, geo, jwt, powerAt) |
| Integration | files with `//go:build integration` | a real Postgres |
| End to end | `test/e2e_test.go` | running API + simulator, or an in-process router |

Run unit tests with `make test` and integration tests with `make test-integration`.

**Test database (simple approach):** create a separate database in the same Postgres container, migrate it, and point the tests at it.

```make
test-integration:
	docker compose exec -T db psql -U $(DB_USER) -d postgres -c "DROP DATABASE IF EXISTS evtest" -c "CREATE DATABASE evtest"
	migrate -path migrations -database "postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/evtest?sslmode=disable" up
	TEST_DATABASE_URL="postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/evtest?sslmode=disable" go test -race -tags integration ./...
```

Helper in `internal/testutil/db.go`:

```go
func NewPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	_, err = pool.Exec(context.Background(),
		`TRUNCATE users, providers, stations, chargers, connectors, tariffs, tariff_rules, sessions, meter_values,
		 invoices, payments, wallets, wallet_ledger, webhook_events RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}
```

(You can upgrade later to `testcontainers-go`, which starts a throwaway Postgres for each test run. Check its current docs, as the API changes between versions.)

### 8.2 The tests that matter most

| Area | Test |
|---|---|
| Billing | The table from stage 5, including rounding and time-of-day boundaries |
| State machine | Every allowed and forbidden transition |
| Auth | Signup, duplicate email, login, wrong password, expired token, role check |
| Search | Nearby station found, far station excluded, connector filter, empty result is `[]` |
| Sessions | Start success; busy connector; insufficient balance releases nothing; same idempotency key; stop twice |
| Concurrency | 20 goroutines start on one connector: exactly one succeeds |
| Wallet | Table in stage 6 plus 10 parallel holds |
| Webhooks | Duplicate, parallel duplicate, bad signature, wrong amount |
| OCPP | Simulator against the gateway: boot, status, start, meter, stop, resend of StartTransaction and StopTransaction |
| Jobs | Reaper closes a silent session; offline detector marks a charger offline |
| Invariants | After every integration test: ledger sum equals balance, no negative wallet, no connector with two live sessions |

Run everything with `-race`. A data race found by the race detector is a real bug.

### 8.3 CI: `.github/workflows/ci.yml`

```yaml
name: ci
on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16
        env:
          POSTGRES_USER: ev
          POSTGRES_PASSWORD: ev
          POSTGRES_DB: evtest
        ports: ["5432:5432"]
        options: >-
          --health-cmd "pg_isready -U ev"
          --health-interval 5s --health-timeout 3s --health-retries 10
    env:
      TEST_DATABASE_URL: postgres://ev:ev@localhost:5432/evtest?sslmode=disable
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
      - run: migrate -path migrations -database "$TEST_DATABASE_URL" up
      - run: go vet ./...
      - run: go test -race -tags integration ./...
```

Add a status badge to the README. Also install `golangci-lint` locally and run it before pushing.

### 8.4 Dockerfile and full-stack compose

`deployments/docker/Dockerfile` (use the Go version from your `go.mod`):

```dockerfile
FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -o /out/simulator ./cmd/simulator \
 && CGO_ENABLED=0 go build -o /out/seed ./cmd/seed

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/ /app/
COPY migrations /migrations
COPY seed /seed
USER nonroot
ENTRYPOINT ["/app/api"]
```

Extend `docker-compose.yml` with `api`, `worker` and `simulator` services (same image, different `command`), `depends_on` with `condition: service_healthy` for `db` and `redis`, and a one-shot `migrate` service using the `migrate/migrate` image. Goal: `docker compose up` brings up everything, `docker compose run --rm seed` loads the fake data.

### 8.5 Observability

- Log fields: `request_id`, `user_id`, `session_id`, `charger_id` on every relevant line.
- Metrics with `github.com/prometheus/client_golang`: expose `GET /metrics` (`gin.WrapH(promhttp.Handler())`) with counters and gauges such as `sessions_started_total`, `sessions_failed_total`, `chargers_connected`, `webhooks_received_total{result}`, `ledger_mismatch_total`, and the default HTTP latency histogram.
- Optional: Prometheus plus Grafana containers in a separate compose file to chart them.

### 8.6 Documentation to finish

| File | Contents |
|---|---|
| `README.md` | What it is, what is simulated, architecture picture, quick start (`docker compose up`), demo steps, endpoints table, tech stack, CI badge |
| `api/openapi.yaml` | Every endpoint with request, response and error examples. View it with Swagger Editor or Redoc |
| `docs/EV_CHARGING_SYSTEM_DESIGN.md` | The design (already written) |
| `docs/adr/0001-....md` | One short page per big decision: ledger design, provider interface, money as paise, OCPP in the gateway |
| `scripts/demo.sh` | A script that signs up, tops up, searches, starts, streams, stops and prints the invoice |

### 8.7 Demo recording (2 to 3 minutes)

1. Show `docker compose up` and the simulator log with chargers connecting.
2. Search stations near a point and show live connector status.
3. Top up the wallet through the test gateway (show the webhook arriving twice and crediting once).
4. Start a session, show the live stream, then stop it.
5. Show the invoice and the wallet ledger.
6. Kill the simulator mid-session and show the reaper closing and billing it.

### 8.8 Optional load test

A `k6` script that opens many station searches and, separately, runs 200 simulated chargers. Record requests per second, p95 latency, and any errors. Put the numbers in the README with your machine's specs.

**Commit:** `git commit -am "chore: tests, ci, docker, docs"`

---

# PART 5: APPENDICES

## A. Environment variables (final)

| Variable | Used by | Example / default |
|---|---|---|
| `APP_ENV` | all | `development` or `production` |
| `APP_PORT` | api | `8080` |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | all | local values; `DB_USER`, `DB_PASSWORD`, `DB_NAME` required |
| `JWT_SECRET` | api | long random string (required) |
| `JWT_TTL_MINUTES` | api | `60` |
| `OCPP_PORT` | gateway | `8887` |
| `OCPP_SHARED_SECRET` | gateway, simulator | dev secret for charger auth |
| `REDIS_ADDR` | api, worker | `localhost:6379` |
| `SESSION_HOLD_PAISE` | api | `20000` |
| `PAYMENT_GATEWAY` | api | `mock` |
| `MOCK_WEBHOOK_SECRET` | api | dev secret |
| `GATEWAY_API_KEY`, `GATEWAY_WEBHOOK_SECRET` | api | real test-mode gateway values (never committed) |

## B. Migrations in order

| # | Name | Creates |
|---|---|---|
| 1 | `init_schema` | users, providers, stations, chargers, connectors |
| 2 | `catalog_extras` | station active flag and pincode, unique station name per city, connector vehicle class |
| 3 | `status_history_and_ocpp_log` | connector_status_history, ocpp_messages |
| 4 | `tariffs_sessions` | tariffs, tariff_rules, sessions, meter_values, invoice sequence, invoices |
| 5 | `wallet_payments` | payments, wallets, wallet_ledger, webhook_events |
| 6+ | as needed | reservations, outbox_events, notifications, audit_logs, refresh tokens |

Rules: never edit a migration that has been applied on a shared database. Add a new one. Always write the `down` file.

## C. Final API list

| Method | Path | Auth | Stage |
|---|---|---|---|
| GET | `/health`, `/ready`, `/metrics` | none | 1, 7, 8 |
| POST | `/api/v1/auth/signup`, `/api/v1/auth/login` | none | 2 |
| GET | `/api/v1/me` | user | 2 |
| GET | `/api/v1/stations`, `/api/v1/stations/:id` | none | 3 |
| POST | `/api/v1/sessions/start` | user | 5 |
| POST | `/api/v1/sessions/:id/stop` | user | 5 |
| GET | `/api/v1/sessions`, `/api/v1/sessions/:id`, `/api/v1/sessions/:id/invoice` | user | 5 |
| GET | `/api/v1/sessions/:id/stream` | user | 7 |
| GET | `/api/v1/wallet`, `/api/v1/wallet/transactions` | user | 6 |
| POST | `/api/v1/wallet/topup` | user | 6 |
| POST | `/api/v1/payments/webhook` | signature | 6 |
| POST | `/api/v1/dev/payments/:order_id/pay` | dev only | 6 |
| POST | `/api/v1/admin/stations`, `/chargers`, `/tariffs` | admin | after 5 |
| POST | `/api/v1/admin/sessions/:id/force-stop` | admin | after 7 |

## D. Error codes

`INVALID_REQUEST` (400), `UNAUTHORIZED` (401), `INVALID_CREDENTIALS` (401), `FORBIDDEN` (403), `NOT_FOUND` (404), `EMAIL_TAKEN` (409), `CONNECTOR_BUSY` (409), `CONNECTOR_UNAVAILABLE` (409), `INVALID_STATE` (409), `INSUFFICIENT_BALANCE` (422), `RATE_LIMITED` (429), `INTERNAL` (500), `PROVIDER_FAILED` (502).

## E. Git habits

- Branch per stage: `stage-3-stations`. Merge to `main` when the checks pass.
- Small commits with clear messages: `feat:`, `fix:`, `test:`, `docs:`, `chore:`.
- Never commit `.env`, binaries or secrets. If a secret is committed, rotate it, because deleting the commit is not enough.
- Open a pull request to yourself and read the diff before merging. You will catch mistakes.

## F. Debugging cheat sheet

```bash
docker compose ps                         # what is running
docker compose logs -f db                 # database logs
make psql                                 # then:
  \dt                                     # list tables
  \d sessions                             # table columns and indexes
  SELECT id, status, connector_id FROM sessions ORDER BY id DESC LIMIT 5;
  SELECT * FROM wallet_ledger ORDER BY id DESC LIMIT 10;
  SELECT external_id, status, last_heartbeat_at FROM chargers;
go test -race ./...                       # find data races
go vet ./...                              # common mistakes
curl -i ...                               # -i shows status code and headers
```

When a request fails: (1) read the status code and error `code`, (2) find its `request_id` in the logs, (3) reproduce with `curl`, (4) look at the rows in `psql`, (5) write a failing test, (6) fix, (7) keep the test.

## G. Stage checklists (copy into your README and tick them)

- [ ] **0** Tools work: `go`, `docker`, `migrate`, `make`
- [ ] **1** `make up`, `make migrate-up`, `make run`, `/health` ok, 503 when DB is down, graceful shutdown works
- [ ] **2** Signup, login, `/me`, 401 and 409 cases, JWT tests pass
- [ ] **3** Seed runs twice without duplicates, search by location and connector type, station detail
- [ ] **4** Simulated chargers appear online, statuses change live, silent chargers go offline, mapper test passes
- [ ] **5** Full simulated charge with a correct invoice, one live session per connector, billing tests pass
- [ ] **6** Top-up credits once, session pays from the wallet, ledger equals balance, concurrency tests pass
- [ ] **7** SSE stream, reaper, rate limit, `/ready`
- [ ] **8** CI green, `docker compose up` works from a clean clone, README and OpenAPI done, demo recorded

## H. A weekly rhythm (10 to 15 hours a week)

| Day | Focus |
|---|---|
| 2 weekdays | 1.5 hours each: read the stage, do the throwaway exercise for its new concept |
| 2 weekdays | 1.5 hours each: DSA and SQL practice (do not drop this) |
| Weekend | 5 to 8 hours: build the stage's files, run the checks, commit |
| Sunday evening | 30 minutes: update the README checklist, write down what you learned and what blocked you |

## I. Be able to explain these (interview preparation)

1. Why three layers (handler, service, repository) and what each may not do.
2. Why money is stored as integer paise and energy as Wh.
3. How you prevent two users from starting on one connector (lock plus partial unique index).
4. How a hold, capture and release work, and why the ledger is append-only.
5. How a duplicate webhook is handled (signature, dedupe table, idempotency keys, one transaction).
6. How the system behaves when a charger goes offline mid-session, and what the reaper does.
7. Why StartTransaction and StopTransaction bypass the lossy event bus.
8. How the provider interface lets a real operator be added later.
9. What a transaction is, what `FOR UPDATE` does, and what a race condition is.
10. What you would change to scale to many chargers (gateway split, Redis routing, read replicas, queue).
11. What is simulated, and what regulation (RBI for wallets, GST for invoices, DPDP for data) you would need to handle before a real launch.

## J. Learning resources by stage

| Stage | Look up |
|---|---|
| 0-1 | Docker "Get started", Go Tour, `database/sql` and `pgx` docs, Twelve-Factor App (config) |
| 2 | OWASP password storage cheat sheet, golang-jwt docs, Gin binding and validation docs |
| 3 | PostgreSQL tutorial on joins and indexes, "haversine formula" |
| 4 | Go concurrency (goroutines, channels, `select`, `sync`), OCPP 1.6 specification, `ocpp-go` examples |
| 5 | "State machine design", Postgres `SELECT FOR UPDATE`, partial indexes |
| 6 | "Double-entry ledger", "idempotency keys", your gateway's test-mode and webhook docs |
| 7 | Server-sent events (MDN), Redis `INCR` and pub/sub, Postgres advisory locks |
| 8 | GitHub Actions docs, OpenAPI basics, Prometheus client for Go |

## K. Final reminder

You do not need to build everything. A project that stops cleanly after stage 6 (auth, stations, fake chargers over OCPP, sessions, billing, wallet, UPI test top-up) with tests, a README and a demo is already strong. Stages 7 and 8 make it excellent. Finish each stage completely, keep the project runnable, and be able to explain every file in your own words.
