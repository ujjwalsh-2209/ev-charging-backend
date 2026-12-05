# EV Charging Platform Backend: System Design

Version 1.0, December 2026. Author: @ujjwalsh-2209.

This document explains what is being built, why, and how. It covers scope, architecture, data model, core flows, folder structure, tech stack, build order and risks. It is written as a senior engineer would write a design document for a small team, so every decision has a reason.

---

## 1. What we are building

An **all-in-one EV charging backend for India**. One API lets a driver:

- discover charging stations and chargers from different operators in one place,
- see **live connector status** (available, plugged in, charging, faulted, offline),
- **start and stop** a charging session remotely,
- watch live energy and cost during the session,
- **pay** from an in-app wallet or by **UPI**,
- get an invoice and a session history.

The backend is built so that **real operators can be integrated later** (their chargers over OCPP, or their partner APIs). Until then, everything runs against **simulated chargers and fake station data** that behave like real ones.

### What is real and what is simulated

| Part | In this project |
|---|---|
| Station locations and details | Fake seed data (realistic, across Indian cities) |
| Chargers | Simulator speaking **OCPP 1.6J** over WebSocket |
| Payments | UPI payment gateway in **test mode**, plus a mock gateway for tests |
| Wallet | Internal ledger for demonstration; not a licensed wallet |
| SMS and notifications | Mock provider that logs messages |

### Goals

1. A correct, end-to-end flow: find a charger, start, charge, stop, pay, invoice.
2. Money and sessions are always consistent: never charge twice, never lose a session.
3. Charger sources are pluggable behind one interface.
4. The system is observable and testable, and runs with one command.

### Non-goals (for now)

Mobile app and web frontend, real operator integrations, real money movement, battery swapping, roaming settlement between companies, vehicle-to-grid, and smart-charging load management.

---

## 2. Actors and use cases

| Actor | Main actions |
|---|---|
| **Driver** | Sign up with phone OTP, search stations, start and stop a session, top up wallet, view history and invoices, report an issue, rate a charger |
| **Operator (CPO) admin** | Manage stations, chargers and tariffs, view sessions and revenue, see charger health |
| **Platform admin** | Manage providers and users, force-stop sessions, issue refunds, view audit logs |
| **Charger** (machine) | Connects over OCPP, reports status and meter values, accepts start and stop |
| **Payment gateway** | Sends signed webhooks when payments succeed, fail or are refunded |

---

## 3. Requirements

### 3.1 Functional

**MVP (must have)**

- Auth: signup, login, JWT access tokens, roles (driver, operator, admin).
- Stations, chargers, connectors with fake seed data.
- Near-me search by latitude, longitude, radius and connector type.
- Provider interface with a simulator adapter and an OCPP 1.6J gateway.
- Live connector status and charger online or offline detection.
- Sessions: start, stop, meter values, state machine, billing.
- Tariffs, including time-of-day pricing and GST as separate invoice lines.
- Wallet ledger with holds, captures and refunds.
- UPI top-up with signed, idempotent webhooks.
- Invoices per session and session history.

**Should have**

- Phone number OTP login.
- Reservations with a no-show fee.
- Idle (overstay) fee.
- Auto-stop at a target amount or energy.
- Notifications (SMS or push, mocked).
- Refund flow for failed starts.
- Background jobs for stuck sessions, offline chargers and payment reconciliation.
- Live updates to clients over server-sent events.

**Later**

- Ratings and issue reports, favourites, saved vehicles.
- Operator revenue share and settlement reports.
- OCPI adapter for partner networks.
- DPDP tooling: export and delete a user's data.
- Charger health analytics.

### 3.2 Non-functional

| Area | Target (design goals for a portfolio-scale system) |
|---|---|
| Consistency | No double charge, no negative wallet, no two active sessions on one connector |
| Idempotency | Every webhook, OCPP message and client payment call can be safely repeated |
| Latency | API p95 under 200 ms for reads; session start acknowledged under 5 s |
| Scale | Design for thousands of connected simulated chargers by scaling the gateway horizontally |
| Availability | Stateless API; gateway restarts do not lose sessions |
| Security | TLS, hashed passwords, signed webhooks, per-charger credentials, rate limiting |
| Privacy | Collect minimal personal data, record consent, support export and deletion (India's DPDP Act) |
| Observability | Structured logs, metrics, traces, health endpoints, raw OCPP message log |
| India | INR in paise, times stored in UTC and shown in IST, GST on invoices, phone-first identity |

---

## 4. Domain glossary

- **Charge point (charger)**: the physical machine. Has one or more connectors.
- **Connector (EVSE socket)**: one plug. Charges one vehicle at a time.
- **CPO**: charge point operator, the company that runs chargers.
- **eMSP**: the driver-facing app and backend. This project is an eMSP plus a small CPO for simulated chargers.
- **CSMS**: the central system that controls chargers. In this project it is the OCPP gateway.
- **OCPP**: protocol between a charger and a CSMS, JSON over WebSocket. We implement **1.6J**.
- **OCPI**: protocol between companies, used later for partner networks.
- **Session (transaction)**: one charging event from start to stop.
- **Hold**: money reserved in the wallet before charging, released or captured afterwards.
- **Ledger**: append-only record of every money movement.

---

## 5. High-level architecture

```
                    Clients
         (mobile app later, Postman, curl)
                       |
                       | HTTPS (REST + SSE)
                       v
              +------------------+
              |  Load balancer   |   TLS, rate limit
              +------------------+
                       |
                       v
   +--------------------------------------------+
   |               Core API (Go)                |
   |  auth | stations | sessions | billing      |
   |  wallet | payments | invoices | admin      |
   +--------------------------------------------+
        |            |              |
        |            |              +----------------------+
        |            |                                     |
        v            v                                     v
  +-----------+  +-----------+                    +-------------------+
  | PostgreSQL|  |   Redis   |                    |  Payment gateway  |
  | source of |  | live state|                    |  (UPI, test mode) |
  |   truth   |  | pub/sub   |<--- webhooks ----- +-------------------+
  +-----------+  +-----------+
        ^            ^
        |            |  commands (pub/sub) and events
        |            v
   +--------------------------------------------+
   |        ChargerProvider interface           |
   |  +-----------+ +-----------+ +-----------+ |
   |  | Simulator | | Own OCPP  | |  Partner  | |
   |  |  adapter  | |  gateway  | |  adapter  | |
   |  +-----------+ +-----------+ +-----------+ |
   +--------------------------------------------+
                       ^
                       | OCPP 1.6J over WebSocket
                       |
              Simulated chargers (cmd/simulator)
              Real chargers (future)

   Worker (cmd/worker): background jobs
   (stuck sessions, offline chargers, reconciliation, notifications)
```

### Component responsibilities

| Component | Responsibility | Does not do |
|---|---|---|
| **Core API** | HTTP endpoints, business rules, billing, wallet, payments | Hold charger WebSocket connections |
| **OCPP gateway** | Hold charger WebSockets, translate OCPP to internal events, send commands to chargers | Business rules like pricing or wallet checks |
| **Provider interface** | One contract for all charger sources | Know about wallets or users |
| **Worker** | Scheduled and queued background jobs | Serve client requests |
| **PostgreSQL** | Durable truth: users, stations, sessions, ledger | Live, fast-changing status caching |
| **Redis** | Live status cache, pub/sub, locks, rate limits, charger-to-gateway map | Be the only copy of anything important |

### Deployment shape

Start as a **modular monolith**: one codebase, one Go module, clear internal packages. Run it as up to three binaries from the same repo:

1. `api`, for the HTTP API.
2. `gateway`, for the OCPP WebSocket server (initially it can run inside `api`, then be split out).
3. `worker`, for background jobs.

The gateway is separated because WebSocket connections are long-lived and stateful, so it scales differently from a stateless API. Microservices are not needed and would only add operational cost.

---

## 6. Key design decisions

| # | Decision | Reason |
|---|---|---|
| 1 | Modular monolith with a separate gateway process | Simple to build and test, and the one part that scales differently is isolated |
| 2 | `ChargerProvider` interface with normalized events | Real operators can be added without changing billing, wallet or API code |
| 3 | PostgreSQL as the source of truth | Strong transactions and constraints, which money and sessions need |
| 4 | `pgx` with plain SQL, no ORM | Explicit transactions and locks, and you learn what runs |
| 5 | Money as `BIGINT` paise, energy as `BIGINT` Wh | No floating point errors; meters report in Wh |
| 6 | Append-only wallet ledger plus a locked wallet row | Auditable history, and safe concurrent updates |
| 7 | Holds before charging | Guarantees the user can pay, and handles failed starts cleanly |
| 8 | Tariff snapshot stored on each session | Price changes never alter past sessions |
| 9 | Idempotency everywhere | OCPP, webhooks and mobile networks all retry |
| 10 | Billing from meter values, not wall-clock time | Correct even if the network drops |
| 11 | Redis for live state and fan-out | Fast reads and cross-instance messaging, but never the only copy |
| 12 | Server-sent events for live updates | Simpler than WebSocket for one-way updates; polling works as a first version |
| 13 | Outbox pattern for events | State change and event are saved in one transaction, so nothing is lost |
| 14 | A partial unique index for "one active session per connector" | The database enforces it, even if the code has a bug |

---

## 7. Data model

All ids are `BIGSERIAL` internally. Public-facing ids (sessions, invoices) also get a random UUID so ids can't be guessed. All timestamps are `TIMESTAMPTZ` in UTC.

### 7.1 Tables

**Identity and access**

- `users`: id, phone (unique), email (nullable), name, password_hash (nullable), role (driver, operator, admin), is_active, created_at
- `otp_requests`: id, phone, code_hash, expires_at, attempts, consumed_at
- `refresh_tokens`: id, user_id, token_hash, expires_at, revoked_at
- `consents`: id, user_id, purpose, version, granted_at, withdrawn_at (for DPDP)

**Catalogue**

- `providers`: id, name, type (`simulator`, `own_ocpp`, `partner`), is_active, config (JSONB)
- `operators`: id, name, gstin (nullable), contact
- `stations`: id, operator_id, name, address, city, state, pincode, latitude, longitude, amenities, opening_hours (JSONB), is_active
- `chargers`: id, station_id, provider_id, external_id (OCPP charge point id), vendor, model, max_power_kw, firmware, status (`online`, `offline`), last_heartbeat_at, auth_secret_hash
- `connectors`: id, charger_id, connector_number, connector_type, power_kw, vehicle_class (`car`, `two_three_wheeler`), status, last_status_at
- `connector_status_history`: id, connector_id, status, error_code, recorded_at

**Pricing**

- `tariffs`: id, scope (`global`, `operator`, `station`, `charger`), scope_id, currency (`INR`), service_fee_paise, idle_fee_per_min_paise, idle_grace_min, gst_percent, valid_from, valid_to
- `tariff_rules`: id, tariff_id, start_time, end_time (IST local time), price_per_kwh_paise (supports time-of-day pricing)

**Sessions**

- `sessions`: id, public_id (UUID), user_id, connector_id, status, id_tag, ocpp_transaction_id, start_meter_wh, stop_meter_wh, energy_wh, tariff_snapshot (JSONB), hold_amount_paise, amount_paise, started_at, ended_at, stop_reason, failure_reason
- `meter_values`: id, session_id, recorded_at, energy_wh, power_w, soc_percent (nullable). Unique on (session_id, recorded_at) to drop duplicates.
- `reservations`: id, user_id, connector_id, starts_at, expires_at, status, fee_paise

**Money**

- `wallets`: id, user_id (unique), balance_paise, held_paise, updated_at. Check: balance >= 0 and held >= 0 and held <= balance.
- `wallet_ledger` (append-only): id, wallet_id, entry_type (`topup`, `hold`, `hold_release`, `capture`, `refund`, `adjustment`), amount_paise, balance_after_paise, session_id (nullable), payment_id (nullable), idempotency_key (unique), created_at
- `payments`: id, user_id, gateway, gateway_order_id (unique), gateway_payment_id, amount_paise, status (`created`, `pending`, `succeeded`, `failed`, `refunded`), method (`upi`), created_at
- `webhook_events`: id, gateway, event_id (unique), type, payload (JSONB), processed_at. The unique `event_id` makes webhooks idempotent.
- `invoices`: id, invoice_number (unique), session_id (unique), user_id, subtotal_paise, tax_paise, total_paise, line_items (JSONB), issued_at

**Platform**

- `ocpp_messages`: id, charger_id, direction (`in`, `out`), action, payload (JSONB), received_at (raw log for debugging)
- `outbox_events`: id, aggregate, event_type, payload (JSONB), created_at, published_at
- `notifications`: id, user_id, channel, template, payload, status, sent_at
- `audit_logs`: id, actor_id, action, entity, entity_id, details (JSONB), created_at
- `issue_reports` and `reviews` (later)
- `idempotency_keys`: key, user_id, request_hash, response (JSONB), created_at (for client calls)

### 7.2 Relationships

```
operators 1---* stations 1---* chargers 1---* connectors
providers 1---* chargers
users 1---1 wallets 1---* wallet_ledger
users 1---* sessions *---1 connectors
sessions 1---* meter_values
sessions 1---1 invoices
users 1---* payments
tariffs 1---* tariff_rules
```

### 7.3 Constraints that protect correctness

```sql
-- At most one live session per connector, enforced by the database
CREATE UNIQUE INDEX uniq_active_session_per_connector
ON sessions (connector_id)
WHERE status IN ('pending', 'starting', 'active', 'stopping');

-- Wallet can never go negative or hold more than it has
ALTER TABLE wallets
  ADD CONSTRAINT wallet_non_negative CHECK (balance_paise >= 0 AND held_paise >= 0 AND held_paise <= balance_paise);

-- Duplicate ledger writes are rejected
ALTER TABLE wallet_ledger ADD CONSTRAINT uniq_ledger_key UNIQUE (idempotency_key);
```

---

## 8. State machines

### Connector status (from OCPP 1.6)

`available`, `preparing` (car plugged in), `charging`, `suspended_ev`, `suspended_evse`, `finishing`, `reserved`, `unavailable`, `faulted`.

A charger whose heartbeat is older than a threshold (for example 3 missed intervals) is marked `offline`, and its connectors are treated as `unavailable` for new sessions.

### Session status

```
pending ---> starting ---> active ---> stopping ---> completed
   |            |            |             |
   +------------+------------+-------------+--> failed
```

| Status | Meaning |
|---|---|
| `pending` | Created, wallet hold placed, command not yet sent |
| `starting` | Start command sent, waiting for the charger |
| `active` | Charger confirmed, energy flowing |
| `stopping` | Stop requested, waiting for the final meter value |
| `completed` | Final bill captured, invoice issued |
| `failed` | Charger rejected or timed out, hold released |

### Payment status

`created` -> `pending` -> `succeeded` or `failed`, and `succeeded` -> `refunded`.

---

## 9. Core flows

### 9.1 Start a session

```
Driver        Core API                 Postgres          Gateway         Charger
  | POST /sessions/start  (Idempotency-Key)
  |------------->|
  |              | BEGIN
  |              | lock wallet row; check available balance >= minimum hold
  |              | lock connector row; check status in (available, preparing)
  |              | insert session (pending); insert ledger HOLD; update wallet
  |              | COMMIT
  |              |-- command: RemoteStartTransaction(idTag, connector) -->|
  |              |                                                       |---> RemoteStart
  |              |                                                       |<--- Accepted
  |              |<-- event: starting --------------------------------- |
  |              |                                                       |<--- StartTransaction
  |              |<-- event: SessionStarted(txId, meterStart) ---------- |
  |              | session -> active
  |<-- 202 + session id; live updates over SSE
```

If the charger rejects or does not answer within a timeout, the session becomes `failed` and the hold is released in the same transaction as the status change.

### 9.2 During charging

1. The charger sends `MeterValues` every few seconds.
2. The gateway turns each message into a `MeterValue` event.
3. The Core API inserts the reading (duplicates are ignored), computes the running cost from the tariff snapshot, and publishes it to Redis.
4. SSE streams the update to the driver.
5. If the running cost reaches the held amount, or the user's target, the API sends a stop command (auto-stop).

### 9.3 Stop and bill

1. The driver calls `POST /sessions/:id/stop`, or the charger stops by itself (full battery, unplugged, fault).
2. `StopTransaction` arrives with the final meter value.
3. In **one database transaction**: compute the final energy, apply the tariff snapshot and GST, capture the amount from the hold, release the rest, mark the session `completed`, create the invoice, and write an outbox event.
4. A worker sends the notification.

### 9.4 UPI top-up

1. `POST /wallet/topup` creates a `payments` row and a gateway order, and returns the order details to the client.
2. The user pays through UPI in the gateway's checkout.
3. The gateway sends a webhook. The API **verifies the signature**, inserts into `webhook_events` (unique on `event_id`), and if it is new, credits the wallet with a ledger `topup` entry. A repeated webhook hits the unique key and does nothing.
4. A daily reconciliation job compares `payments` with the gateway's records and fixes any gaps.

### 9.5 Charger goes offline

1. Each charger sends `Heartbeat` every N seconds.
2. A worker marks chargers with stale heartbeats as `offline` and publishes a status event.
3. Sessions on that charger are not ended right away. If it reconnects, the charger sends its queued messages (OCPP chargers buffer transactions). If it does not return within a timeout, the reaper job closes the session using the last meter value.

---

## 10. The provider layer

This is what makes real operators pluggable.

```go
// internal/provider/provider.go
type ChargerProvider interface {
    Name() string
    StartSession(ctx context.Context, req StartRequest) error
    StopSession(ctx context.Context, req StopRequest) error
}

// The provider pushes normalized events into the core.
type EventSink interface {
    Publish(ctx context.Context, e Event) error
}
```

Normalized events: `ChargerOnline`, `ChargerOffline`, `ConnectorStatusChanged`, `SessionStarted`, `MeterValue`, `SessionStopped`, `FaultReported`.

| Adapter | Used for |
|---|---|
| `simulator` | Fake chargers used today; same OCPP path as real ones |
| `ocpp` | Real or simulated chargers that connect to our gateway |
| `partner` | Another company's network through OCPI or a REST API (future) |

Rule: **nothing outside `internal/provider` and `internal/ocpp` knows OCPP exists.** The wallet, billing and API code only see the interface and the events.

### How real operators plug in later

1. **They point their chargers at us.** The operator changes the charger's backend URL to our gateway, gives each charger credentials, and it works with no new code.
2. **They give us API access.** We write a new adapter that converts their API to our events and commands.

Both need a business agreement, which is why the simulator is used for now.

---

## 11. OCPP gateway design (1.6J)

**Messages from the charger:** BootNotification, Heartbeat, StatusNotification, Authorize, StartTransaction, MeterValues, StopTransaction.

**Messages to the charger:** RemoteStartTransaction, RemoteStopTransaction, (later) ChangeConfiguration and Reset.

Design rules:

- **Charger identity.** The charge point id is in the WebSocket URL path. Each charger has a secret checked at connection time (HTTP basic auth over TLS).
- **Registry.** The gateway stores `charger_id -> gateway instance` in Redis, with a TTL refreshed by heartbeats.
- **Commands across instances.** The API publishes a command to a Redis channel for the right gateway instance, which writes to the right WebSocket.
- **Idempotent handlers.** StartTransaction and StopTransaction are keyed by charger, connector and transaction id, so a resend changes nothing.
- **Raw logging.** Every message is stored in `ocpp_messages` for debugging.
- **Backpressure.** Per-connection goroutines with bounded buffers, so one slow charger cannot block others.
- **Timeouts.** Every command has a deadline and a clear failure path.
- **Graceful shutdown.** Stop accepting new connections, finish in-flight messages, and close sockets with a proper close frame.

### The simulator

`cmd/simulator` starts N fake chargers from a config file. Each one:

- boots, sends heartbeats, and reports status,
- simulates plug-in and unplug events,
- accepts remote start and stop,
- sends meter values along a realistic power curve (ramp up, plateau, taper),
- can inject faults, go offline, drop the connection, and resend queued messages after reconnecting.

These failure behaviours are what test the system properly.

---

## 12. Billing, tariffs and tax

For each pair of consecutive meter readings, the energy delta is priced at the rate that applies in IST at that moment (time-of-day rules).

```
energy_charge   = sum(delta_kwh * price_per_kwh_paise)
idle_fee        = max(0, minutes_plugged_after_charge - idle_grace) * idle_fee_per_min
service_fee     = tariff.service_fee_paise
subtotal        = energy_charge + idle_fee + service_fee
gst             = round(subtotal * gst_percent / 100)
total           = subtotal + gst
```

Rules:

- The **tariff is copied into `sessions.tariff_snapshot` at session start**, so later price changes do not affect it.
- Rounding happens once, in paise, in one function with unit tests.
- Invoices show each line (energy, service fee, idle fee, GST), a unique invoice number, and the operator's GSTIN if present.
- GST on public charging services is currently 18%, but treat the rate as configuration and verify it before relying on it.

---

## 13. Wallet and payments design

Rules that must always hold:

1. Wallet changes happen only inside a database transaction that locks the wallet row (`SELECT ... FOR UPDATE`).
2. Every change writes a ledger row with a unique idempotency key.
3. `available = balance - held`. A hold needs `available >= amount`.
4. Capture and release always refer to an existing hold for the same session.
5. The ledger is append-only. Mistakes are fixed with a reversing entry, never an update.
6. The sum of ledger entries must equal `wallets.balance_paise`. A nightly check verifies this.

Payment gateway code sits behind an interface:

```go
type PaymentGateway interface {
    CreateOrder(ctx context.Context, req CreateOrderRequest) (Order, error)
    VerifyWebhook(headers http.Header, body []byte) (WebhookEvent, error)
    Refund(ctx context.Context, req RefundRequest) (Refund, error)
}
```

There is a real adapter (test mode) and a mock adapter for automated tests. This also makes it easy to switch gateways.

---

## 14. API design

**Conventions**

- Base path `/api/v1`, JSON only, `snake_case` fields.
- Auth: `Authorization: Bearer <JWT>`, short-lived access token plus refresh token.
- Money in paise as integers, with `currency: "INR"`. Energy in Wh.
- Pagination: `limit` and a `cursor`.
- `Idempotency-Key` header on `POST /sessions/start`, `POST /wallet/topup` and refunds.
- Every response carries a `request_id`.
- Errors use one shape:

```json
{
  "error": {
    "code": "INSUFFICIENT_BALANCE",
    "message": "Wallet balance is too low to start charging.",
    "request_id": "7f3c..."
  }
}
```

**Endpoints**

| Method | Path | Description |
|---|---|---|
| GET | `/health`, `/ready` | Liveness and readiness (readiness checks Postgres and Redis) |
| POST | `/auth/otp/request`, `/auth/otp/verify` | Phone OTP login |
| POST | `/auth/signup`, `/auth/login`, `/auth/refresh`, `/auth/logout` | Account and tokens |
| GET | `/me` | Current user |
| GET | `/stations` | Search near a location, filter by connector type and vehicle class |
| GET | `/stations/{id}` | Station with chargers and live status |
| GET | `/chargers/{id}` | Charger and connectors |
| POST | `/sessions/start` | Start a session (idempotent) |
| POST | `/sessions/{id}/stop` | Stop a session |
| GET | `/sessions/{id}` | Session details and current cost |
| GET | `/sessions/{id}/stream` | Live updates (SSE) |
| GET | `/sessions` | History |
| GET | `/sessions/{id}/invoice` | Invoice |
| GET | `/wallet`, `/wallet/transactions` | Balance and ledger |
| POST | `/wallet/topup` | Create a UPI top-up order |
| POST | `/payments/webhook` | Gateway webhook (signature verified, no JWT) |
| POST | `/reservations`, DELETE `/reservations/{id}` | Reserve a connector |
| POST | `/admin/stations`, `/admin/chargers`, `/admin/tariffs` | Operator and admin management |
| POST | `/admin/sessions/{id}/force-stop`, `/admin/refunds` | Admin actions |
| GET | `/admin/ocpp/messages` | Debug log of charger messages |

The OpenAPI spec lives in `api/openapi.yaml` and is served as Swagger UI.

---

## 15. Security and privacy

- **Passwords and OTPs:** hash with Argon2id or bcrypt. Store only hashes of OTPs and refresh tokens. OTPs expire quickly, with attempt limits and per-phone and per-IP rate limits.
- **JWT:** short-lived access tokens, rotating refresh tokens, secret from the environment, roles checked in middleware.
- **Transport:** TLS everywhere, including charger WebSockets in production.
- **Chargers:** per-charger secret, verified at connect time.
- **Webhooks:** verify the gateway's signature, reject old timestamps, store the event id.
- **Input:** validate all input, use parameterised SQL only, cap request sizes.
- **Secrets:** environment variables or a secrets manager. Never in Git.
- **Authorisation:** every query for a user's data is scoped by `user_id`, to prevent reading other people's sessions.
- **Abuse:** rate limits, wallet and session limits, and a cap on active sessions per user.
- **Audit:** admin actions and money movements go to `audit_logs`.
- **Privacy (DPDP Act):** collect only what is needed, record consent, support data export and deletion, and log any breach. Verify current obligations and timelines before any real launch.

---

## 16. Observability and operations

- **Logs:** structured JSON with `request_id`, `user_id`, `session_id` and `charger_id`.
- **Metrics (Prometheus):** connected chargers, session start success rate, session duration, wallet transaction failures, webhook failures and latency, queue depth, API latency by route.
- **Tracing (OpenTelemetry):** follow one start request across API, Redis and gateway.
- **Health:** `/health` for liveness, `/ready` for dependencies.
- **Alerts (later):** high start failure rate, chargers offline, ledger mismatch, webhook failures.
- **Background jobs (worker):** offline charger detector, stuck session reaper, payment reconciliation, ledger integrity check, outbox publisher, notification sender, OTP and token cleanup.
- **Backups:** use scheduled Postgres backups, and practise restoring one.

---

## 17. Tech stack

| Area | Choice | Notes |
|---|---|---|
| Language | Go 1.22+ | Concurrency suits many WebSocket connections |
| HTTP framework | Gin | Easy for a first Go API; chi is a good alternative |
| Database | PostgreSQL 16 | PostGIS later for geo queries |
| DB access | pgx v5 (`pgxpool`) | Plain SQL; `sqlc` later to generate code |
| Migrations | golang-migrate | Versioned SQL files |
| Cache, pub/sub, locks | Redis 7 (`go-redis`) | Live status, command routing, rate limits |
| Queue and events | Outbox table plus Redis Streams or NATS | Avoid Kafka until needed |
| OCPP | `lorenzodonini/ocpp-go` | OCPP 1.6J |
| WebSocket | Library from `ocpp-go`; `coder/websocket` for any extra | |
| Auth | `golang-jwt`, bcrypt or Argon2id | |
| Validation | `go-playground/validator` | |
| Config | `godotenv` and environment variables | |
| Logging | `log/slog` | |
| Payments | UPI gateway SDK in test mode, behind an interface | |
| API docs | OpenAPI plus Swagger UI (`swaggo` or hand-written) | |
| Testing | `testing`, `testify`, `testcontainers-go` | Real Postgres in tests |
| Load testing | `k6` or `vegeta` | Many simulated chargers and sessions |
| Containers | Docker, Docker Compose | |
| CI | GitHub Actions | Lint, test, build |
| Lint and format | `gofmt`, `golangci-lint` | |
| Metrics and tracing | Prometheus, Grafana, OpenTelemetry | |
| Deployment (later) | Managed Postgres and Redis, containers on a cloud service or Kubernetes | |

---

## 18. Folder structure

```
ev-charging-backend/
├── cmd/
│   ├── api/main.go            HTTP API
│   ├── gateway/main.go        OCPP gateway (can start inside api, then split)
│   ├── worker/main.go         background jobs
│   ├── simulator/main.go      fake chargers
│   └── seed/main.go           load fake stations and chargers
├── internal/
│   ├── platform/
│   │   ├── config/            environment configuration
│   │   ├── database/          pgx pool, transaction helper
│   │   ├── redisx/            Redis client and helpers
│   │   ├── logger/            slog setup
│   │   ├── httpx/             error format, middleware, request id, pagination
│   │   ├── idempotency/       idempotency key store
│   │   └── clock/             time source (easy to fake in tests)
│   ├── auth/                  handler.go service.go repository.go jwt.go otp.go
│   ├── stations/              handler service repository (search)
│   ├── chargers/              chargers and connectors, live status
│   ├── tariffs/               pricing rules
│   ├── sessions/              state machine, start/stop, meter values
│   ├── billing/               cost calculation and GST (pure functions, heavily tested)
│   ├── wallet/                ledger, holds, captures, refunds
│   ├── payments/              PaymentGateway interface, real and mock adapters, webhooks
│   ├── invoices/              invoice generation
│   ├── reservations/
│   ├── notifications/         SMS and push interface, mock sender
│   ├── admin/                 operator and admin endpoints
│   ├── provider/
│   │   ├── provider.go        interface and normalized events
│   │   ├── simulator/         simulator adapter
│   │   ├── ocpp/              adapter for our own gateway
│   │   └── partner/           future OCPI or REST adapter
│   ├── ocpp/
│   │   ├── server.go          WebSocket server
│   │   ├── handlers16.go      OCPP 1.6J message handlers
│   │   └── registry.go        charger to instance map
│   ├── events/                event bus and outbox
│   ├── jobs/                  reaper, offline detector, reconciliation, ledger check
│   └── server/                router wiring and middleware
├── migrations/                numbered .up.sql and .down.sql files
├── seed/                      stations.json, chargers.json, tariffs.json
├── api/openapi.yaml           API specification
├── deployments/
│   ├── docker/Dockerfile      multi-stage build for each binary
│   └── compose/               compose files for dev and integration tests
├── docs/
│   ├── EV_CHARGING_SYSTEM_DESIGN.md   this file
│   └── adr/                   short decision records
├── scripts/                   helper scripts
├── test/                      integration and end-to-end tests
├── .github/workflows/ci.yml
├── docker-compose.yml
├── Makefile
├── .env.example
└── README.md
```

Each feature package follows the same layering:

```
handler     parse request, validate, call service, write response
service     business rules and transactions
repository  SQL only
model       types for that feature
```

Dependency direction is one way: `handler -> service -> repository -> database`. Packages talk to each other through small interfaces, which makes them easy to test and to replace.

---

## 19. Testing strategy

| Level | What is tested |
|---|---|
| Unit | Billing and tariff maths, rounding, GST, state machine transitions, tariff time windows |
| Integration | Repositories and services against a real Postgres (testcontainers) |
| Concurrency | Two users starting on one connector, simultaneous wallet holds, duplicate webhooks |
| OCPP | Simulator against the gateway: boot, status, start, meter, stop, reconnect, resend |
| Failure injection | Charger offline mid-session, gateway restart, gateway timeout, payment webhook out of order |
| End to end | Signup, top up, find a station, charge, stop, invoice, ledger balances |
| Load | Hundreds of simulated chargers and sessions in parallel |
| Property check | After any test run, ledger sum equals wallet balance |

---

## 20. Build plan

| Stage | Build | Done when | Hours |
|---|---|---|---|
| 1 | Setup: repo, Docker Postgres, config, migrations, `/health` | `make up`, `make migrate-up`, `make run` work | 5-15 |
| 2 | Auth and users | Signup, login, `/me` with a token | 15-20 |
| 3 | Stations, chargers, connectors, fake seed data, near-me search | Search returns nearby stations with chargers | 25-35 |
| 4 | Provider interface, OCPP gateway, simulator, live status | Simulated chargers appear online and change status live | 35-50 |
| 5 | Sessions, tariffs and billing | A simulated charge ends with a correct bill and invoice | 30-40 |
| 6 | Wallet ledger, holds, UPI top-up and webhooks | Top-up credits once, session pays from the wallet | 25-35 |
| 7 | Redis, SSE live updates, workers, rate limits, reservations | Live session screen data without polling; stuck sessions auto-close | 20-30 |
| 8 | Tests, CI, OpenAPI, observability, README, demo recording | CI green; anyone can run it with one command | 25-35 |

Total: roughly 180 to 260 hours. At 10 to 15 hours a week, about 4 months.

**Order of work:** finish each stage fully (including its tests) before the next, and keep the project runnable at every stage.

---

## 21. Risks and open questions

| Risk | Mitigation |
|---|---|
| No real operator access | Provider interface and simulator; clear README statement that chargers are simulated |
| Wallet regulation in India | Keep the wallet a demonstration ledger; verify current RBI rules before any real launch |
| OCPP edge cases (resends, buffered offline transactions, drifting meters) | Idempotent handlers, raw message log, failure-injection tests |
| Concurrency bugs on money | Row locks, constraints, transaction helper, concurrency tests |
| Scope creep | Hold the MVP line; "should have" items only after stage 6 works |
| Time pressure from coursework and placements | Each stage is a usable milestone; stop at stage 6 if necessary and still have a complete demo |
| GST and tariff rules change | Keep rates in configuration and test the rounding function |

**Open questions to decide early**

1. Phone OTP login from the start, or email and password first and OTP later?
2. Run the gateway inside the API at first, or as a separate binary from day one?
3. `sqlc` from the start, or plain `pgx` queries until the schema settles?
4. Which UPI gateway test environment to use (Razorpay or Cashfree)?

---

## 22. Definition of done for the whole project

- One command (`docker compose up`) starts the stack, and the README explains the rest.
- A scripted demo shows: sign up, top up through the test gateway, find a station, start a session on a simulated charger, watch live status and cost, stop, and receive an invoice.
- Tests cover billing, wallet and webhook idempotency, and CI passes.
- The design document, OpenAPI spec and README are up to date.
- The README states clearly what is simulated.
