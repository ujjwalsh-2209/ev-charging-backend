# Testing the EV charging backend with Postman

This folder contains a ready-to-run Postman collection and environment covering the whole product: health, auth, station discovery, the wallet ledger, mock UPI top-up, signed webhooks, the charging lifecycle, invoices, live updates and the failure paths.

Verified with Newman against local Docker Postgres + Redis and the OCPP simulator:

```text
requests 51 executed · assertions 100 · failures 0
```

Assertion counts vary slightly on reruns because the collection polls asynchronous state (session becomes active, meter values arrive). Every request has tests; none may fail.

---

## 1. Files

| File | Purpose |
|---|---|
| `EV Charging Backend.postman_collection.json` | 48 requests in 5 folders, with tests and variable scripts |
| `EV Charging Local.postman_environment.json` | Local `base_url` and the two demo users |

Import both into Postman. The scripts save tokens and IDs into collection variables, so you never copy values by hand.

---

## 2. Start the backend

### Terminal 1 — database, Redis, API and OCPP gateway

From the repository root:

```bash
cp .env.example .env          # first time only; defaults match docker-compose
make up                       # PostgreSQL + Redis
make migrate-up               # create/upgrade tables (000001–000005)
make seed                     # stations, chargers, connectors, demo tariff
make run                      # API :8080 and OCPP gateway :8887
```

Wait for both lines:

```text
http server starting        port=8080
ocpp gateway listening      port=8887
```

`make seed` inserts chargers as `offline` with `unavailable` connectors. They become available only after a simulator connects and sends `BootNotification` + `StatusNotification`. That makes the offline negative test deterministic.

### Terminal 2 — simulated chargers

```bash
make sim SIM_SPEED=2          # manual clicking: long charging window
# or
make sim SIM_SPEED=20         # automated Newman run: fast
```

Wait for:

```text
charger booted   charger_id=DEL-CP-001
charger booted   charger_id=DEL-CP-002
```

> Connect only `DEL-CP-001` and `DEL-CP-002`. Folder 02 deliberately finds a charger from a station that is **not** simulated, and folder 05 asserts that starting on it returns `409 CONNECTOR_UNAVAILABLE`. If you simulate every charger, that test cannot pass.

Optional third terminal: the split worker shape. With the development default `RUN_JOBS_IN_API=true` the API already runs the jobs, so you do not need this:

```bash
# set RUN_JOBS_IN_API=false in .env first
make worker
```

### Sanity check

```bash
curl -s localhost:8080/health
# {"database":"up","status":"ok"}

curl -s localhost:8080/ready
# {"status":"ready","checks":{"database":"up","redis":"up"}}

curl -s localhost:8080/metrics | grep -E '^http_requests_total|^ledger_mismatch_total'
```

Without Redis, `/ready` reports `redis: "not_configured"` and the API still works: rate limits use the in-memory fallback and SSE uses the in-process hub. If Redis is configured but stopped, `/ready` returns `503` while direct API requests continue with those fallbacks.

---

## 3. Import and run

1. Open Postman.
2. **Import** → **Files** → select both JSON files from `postman/`.
3. Select **EV Charging Local** in the environment dropdown.
4. Confirm `base_url` is `http://localhost:8080`.
5. Select the collection → **Run** → **Run EV Charging Backend — Local**.

Run the folders **in order**. They share state:

1. `01 · Smoke & Auth` — checks `/health`, `/ready`, `/metrics`, creates/logs in two users, saves `token` / `other_token`.
2. `02 · Discovery` — finds a station, charger and connector, waits for the simulator, saves the IDs and an offline connector.
3. `03 · Wallet & payments` — reads the balance, tops up ₹1,000, pays the mock order, proves duplicate delivery credits once, checks the ledger, and exercises the payment error paths.
4. `04 · Happy path: charge and invoice` — starts, replays the start, polls to active, watches meter values, stops, polls to completed, checks the invoice and history.
5. `05 · Negative & edge cases` — missing header, offline connector, bad body, unknown connector, double stop, cross-user access, missing token, wrong password, bad coordinates.

The wallet folder intentionally runs **before** the session start: a session holds ₹200 and start returns `422 INSUFFICIENT_BALANCE` on an empty wallet.

### Command-line run

```bash
make postman
```

or directly:

```bash
npx --yes newman run "postman/EV Charging Backend.postman_collection.json" \
  -e "postman/EV Charging Local.postman_environment.json"
```

Newman is fetched by `npx`; it is not a project dependency.

---

## 4. What each request proves

### Folder 01 — Smoke & Auth

| Request | Expected | What it proves |
|---|---|---|
| Health check | `200`, `status: ok` | Liveness does not touch the database |
| Readiness check | `200`, `checks.database: up` | Readiness verifies dependencies |
| Prometheus metrics | `200`, contains `http_requests_total` | Metrics endpoint is exposed |
| Sign up primary user | `201`, or `409` on a rerun | Validation and duplicate-email handling |
| Log in primary user | `200` with JWT | Password check; saves `token` |
| Get current user | `200`, matching email | Bearer middleware |
| Sign up second user | `201` / `409` | Second account for ownership tests |
| Log in second user | `200`, different user id | Saves `other_token` |

Users: `postman-primary@example.com` and `postman-secondary@example.com`, password `Passw0rd!`.

### Folder 02 — Discovery

| Request | Expected | What it proves |
|---|---|---|
| Search stations near New Delhi | `200`, non-empty | Geo radius + connector type + vehicle class; saves `station_id` |
| Get station detail | `200` with chargers/connectors | Saves `charger_id` and a connector of `DEL-CP-001` |
| Poll connector ready | `200`, charger `online`, connector `available`/`preparing` | Retries up to 30 s for the simulator |
| Get charger detail | `200` with live state | Charger endpoint |
| Find a non-simulated station | `200` | Finds the offline Dwarka station |
| Save an offline connector | `200` | Saves `offline_connector_id` |

### Folder 03 — Wallet & payments

| Request | Expected | What it proves |
|---|---|---|
| Get wallet balance | `200`; `available = balance - held` | Wallet read and invariant; saves `wallet_balance_before` |
| Top up with mock UPI order | `201`, payment `pending`, gateway order returned | `Idempotency-Key` required; saves payment and order ids |
| Replay top-up with same key | `201`, **same** payment id | Order creation is idempotent |
| Pay the mock order | `200`, payment `succeeded` | Development payment endpoint plays the checkout page |
| Get wallet after top-up | `200`, balance increased **exactly once** | Webhook credit path |
| Replay mock payment | `200` | Duplicate delivery is accepted harmlessly |
| Wallet balance after duplicate | unchanged | Dedupe: one credit per event |
| List wallet transactions | `200`, contains `topup` | Append-only ledger is readable |
| Top up without key | `400 IDEMPOTENCY_KEY_REQUIRED` | Header is mandatory |
| Top up below minimum | `400 INVALID_AMOUNT` | Amount bounds are enforced |
| Webhook with bad signature | `401 INVALID_SIGNATURE` | HMAC over the raw body; wallet unchanged |
| Pay an unknown order | `404` | Gateway errors are mapped cleanly |

### Folder 04 — Happy path: charge and invoice

| Request | Expected | What it proves |
|---|---|---|
| Start charging session | `202`, `pending`/`starting` | Start, idempotency, wallet hold, tariff snapshot; saves `session_id` |
| Replay start with same key | `202`, **same** session id | Retry returns the original session |
| Poll until session active | `200`, `active` | Charger confirmed `StartTransaction` |
| Poll until meter values | `200`, `energy_wh > 0`, `current_cost_paise > 0` | OCPP `MeterValues` reach billing |
| Read live session again | `200`, energy/cost never decrease | Live running bill |
| Second user uses the busy connector | `409 CONNECTOR_BUSY` or `CONNECTOR_UNAVAILABLE` | One active session per connector |
| Stop charging session | `202`, `stopping`/`completed` | Remote stop accepted |
| Poll until completed | `200`, `completed`, `energy_wh > 0`, `amount_paise > 0` | Charger sent `StopTransaction`; hold captured |
| Get final invoice | `200` | Invoice exists, numbering and totals are consistent |
| List my sessions | `200`, contains the completed session | Owner-scoped history |

Sample completed session (values vary):

```json
{
  "session": {
    "id": 9,
    "connector_id": 1,
    "status": "completed",
    "energy_wh": 55,
    "hold_amount_paise": 20000,
    "amount_paise": 117,
    "current_cost_paise": 117,
    "stop_reason": "Remote",
    "tariff_snapshot": {
      "default_price_per_kwh_paise": 1800,
      "rules": [{ "start_minute": 1320, "end_minute": 360, "price_per_kwh_paise": 1400 }],
      "gst_percent": 18
    }
  }
}
```

Sample invoice:

```json
{
  "invoice": {
    "invoice_number": "EV-2026-000006",
    "session_id": 9,
    "subtotal_paise": 99,
    "tax_paise": 18,
    "total_paise": 117,
    "line_items": [
      { "description": "Energy charge", "amount_paise": 99 },
      { "description": "GST @ 18%", "amount_paise": 18 }
    ]
  }
}
```

The collection asserts:

- `invoice_number` matches `EV-YYYY-NNNNNN`;
- `subtotal_paise + tax_paise == total_paise`;
- the sum of line items equals `total_paise`;
- `invoice.total_paise == session.amount_paise`, so the invoice and the ledger capture agree.

### Folder 05 — Negative & edge cases

| Request | Expected | What it proves |
|---|---|---|
| Start without `Idempotency-Key` | `400 IDEMPOTENCY_KEY_REQUIRED` | Header is mandatory |
| Start on offline connector | `409 CONNECTOR_UNAVAILABLE` | Offline chargers are rejected |
| Start with invalid body | `400 INVALID_REQUEST` | Body validation |
| Start on connector 999999 | `404 NOT_FOUND` | Safe lookup |
| Stop the same session twice | `409 INVALID_STATE` | No double stop or double billing |
| Second user reads my session | `404 NOT_FOUND` | Owner scoping |
| Second user reads my invoice | `404 NOT_FOUND` | Owner scoping |
| Protected route without token | `401 UNAUTHORIZED` | Auth middleware |
| Login with wrong password | `401 INVALID_CREDENTIALS` | Credential check |
| Search with invalid latitude | `400 INVALID_REQUEST` | Query validation |

### `CONNECTOR_BUSY` vs `CONNECTOR_UNAVAILABLE`

Both are `409` and both are correct:

- a connector already marked `charging` is rejected as `CONNECTOR_UNAVAILABLE` before insert;
- `CONNECTOR_BUSY` comes from the unique index that catches a genuine simultaneous race.

The contract is "`409` while the connector is not free", so both are accepted.

---

## 5. Async timing

A session is not active when `POST /sessions/start` returns:

```text
POST /sessions/start
  → row inserted as pending, then starting
  → 202 returned to Postman
  → backend sends OCPP RemoteStartTransaction
  → simulator sends StartTransaction
  → backend marks the row active; OCPP transaction id = session id

MeterValues every simulated 10 s
  → energy_wh and current_cost_paise grow, SSE updates are fanned out

POST /sessions/{id}/stop
  → row moves to stopping, 202 returned
  → RemoteStopTransaction → simulator sends StopTransaction
  → backend bills (capped at the hold), captures, creates the invoice,
    and marks the row completed in one transaction
```

At `SIM_SPEED=2` a charging cycle lasts up to 90 real seconds with meter values every 5 seconds. At `SIM_SPEED=20` it is 9 seconds and 0.5 seconds. The poll requests retry once per second, so both work.

The invoice does **not** exist until the session is `completed`; before that `/invoice` returns `404`. The backend also auto-stops near 95% of the hold (₹200 → ₹190). If that happens before you press Stop, the stop test returns `409 INVALID_STATE`; that is expected.

---

## 6. Live updates (SSE)

The Collection Runner cannot keep a stream open, so test this with `curl` while a session is active:

```bash
TOKEN=...   # from "Log in primary user"
SESSION_ID=...

curl -N localhost:8080/api/v1/sessions/$SESSION_ID/stream \
  -H "Authorization: Bearer $TOKEN"
```

Expected, one event per line pair:

```text
data: {"session":{...},"type":"snapshot"}

data: {"session_id":2,"status":"active","energy_wh":166,"power_w":40021,"cost_paise":353,"at":"..."}
```

What to check:

- the first event is a `snapshot` of the session;
- meter events arrive while charging;
- Ctrl+C closes the stream without a backend goroutine leak (the hub drops the subscriber on request-context cancellation);
- a second user's token for the same session returns `404`;
- with two API instances and `REDIS_ADDR` set, events published by one instance reach subscribers on the other.

---

## 7. Running individual requests manually

1. Send the eight requests in folder 01; the scripts save `token` and `other_token`.
2. Send folder 02; it waits for the simulator and saves the IDs.
3. Send folder 03 in order. It saves `wallet_order_id` and credits ₹1,000.
4. Send **Start charging session**.
5. Send **Poll until session active** until `active`. Automatic retry only runs in the Collection Runner; in the GUI, click **Send** again.
6. Send **Poll until meter values arrive** until `energy_wh > 0`.
7. Optionally watch SSE with `curl`.
8. Send **Stop charging session**.
9. Send **Poll until session completed** until `completed`.
10. Send **Get final invoice** and **List my sessions**.

At `SIM_SPEED=2` the simulator ends the cycle after 90 seconds. Use `SIM_SPEED=1` for a 3-minute window.

---

## 8. Variables the scripts manage

| Variable | Set by | Meaning |
|---|---|---|
| `base_url` | environment | `http://localhost:8080` |
| `token` / `other_token` | logins | Bearer tokens for the two users |
| `station_id` / `charger_id` / `connector_id` | discovery | Session target |
| `offline_station_id` / `offline_connector_id` | discovery | Non-simulated charger |
| `wallet_balance_before` | wallet read | Baseline for the credit assertion |
| `wallet_balance_after_pay` | wallet read | Baseline for the duplicate-credit assertion |
| `wallet_payment_id` / `wallet_order_id` | top-up | Mock payment and gateway order |
| `topup_key` | top-up pre-request | Fresh `Idempotency-Key`, replayed by the next request |
| `session_id` | start | Session under test |
| `idem_key` | start pre-request | Fresh key, replayed by the retry request |
| `final_amount_paise` | completion poll | Compared with the invoice total |
| `invoice_number` | invoice | e.g. `EV-2026-000006` |

---

## 9. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| Start returns `422 INSUFFICIENT_BALANCE` | Run folder 03 first, or top up manually. Sessions hold ₹200. |
| Top-up returns `400 IDEMPOTENCY_KEY_REQUIRED` | The pre-request script did not run. Use the Collection Runner or send the header. |
| Top-up returns `400 INVALID_AMOUNT` | Minimum is 1000 paise (₹10), maximum 5000000 paise (₹50,000). |
| Webhook returns `401 INVALID_SIGNATURE` after you changed a secret | Expected for the bad-signature test; make sure `MOCK_WEBHOOK_SECRET` matches between API and the payload signer. |
| Dev pay returns `404` | `APP_ENV` is not `development`; the route is only registered there. |
| `Poll connector ready` times out | Simulator is not running or `OCPP_SHARED_SECRET` differs. Check both logs and `GET /api/v1/stations/1`. |
| Start returns `409 CONNECTOR_UNAVAILABLE` | Charger is offline or the connector is busy/faulted. Wait for the simulator to cycle back. |
| Session stays `starting` | The simulator did not answer `RemoteStartTransaction`. Check OCPP logs; a stuck session holds the connector. |
| Invoice returns `404` after stop | Session is still `stopping`. Wait for `completed`. |
| Offline test fails | Every charger is simulated. Run only `DEL-CP-001,DEL-CP-002`. |
| `429 RATE_LIMITED` while clicking fast | Login/signup allow 10/min per IP. Wait a minute; behind a proxy set `TRUSTED_PROXIES`. |
| Everything `401` after a long break | JWT lifetime is 60 minutes. Re-run folder 01. |

### Inspect the database

```bash
make psql
```

```sql
SELECT balance_paise, held_paise, balance_paise - held_paise AS available FROM wallets;

SELECT entry_type, amount_paise, balance_after_paise, held_after_paise, session_id, payment_id
FROM wallet_ledger ORDER BY id;

SELECT id, status, energy_wh, amount_paise, stop_reason FROM sessions ORDER BY id DESC LIMIT 5;

SELECT invoice_number, session_id, subtotal_paise, tax_paise, total_paise
FROM invoices ORDER BY id DESC LIMIT 5;

SELECT event_id, type, status FROM webhook_events ORDER BY id DESC LIMIT 5;
```

The ledger invariants to confirm:

- `wallets.balance_paise = SUM(wallet_ledger.amount_paise)`;
- `wallets.held_paise = SUM(hold) - SUM(capture) - SUM(hold_release)`;
- each session has at most one `hold`, one `capture`/`hold_release`;
- `invoice.total_paise = session.amount_paise = capture amount`.

### Reset everything

```bash
docker compose down -v        # deletes Postgres data
make up
make migrate-up
make seed
```

Then rerun the collection. Folder 01 recreates the two users.

To keep the database but empty it:

```bash
docker compose exec db psql -U evuser -d evcharging -c \
  "TRUNCATE users, providers, stations, chargers, connectors, tariffs, tariff_rules,
   sessions, meter_values, invoices, payments, wallets, wallet_ledger, webhook_events,
   connector_status_history, ocpp_messages RESTART IDENTITY CASCADE;"
make seed
```

---

## 10. Partial runs

Folders 01, 02 (except the ready poll), 03 and most of 05 work without the simulator. The happy path and connector-ready poll need it. Use Postman's folder selection to run just auth/wallet/negative checks, or `newman run ... --folder "03 · Wallet & payments"`.

The full suite is the intended demo.
