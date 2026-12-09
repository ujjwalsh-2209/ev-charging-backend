# ADR 0003: The OCPP gateway runs inside the API process

**Status:** accepted

## Context

Chargers connect over long-lived WebSocket connections (OCPP 1.6J). The gateway
also needs the session and billing services to authorize and complete sessions.
Splitting it into a separate service would add a network hop and a second
deployment for a project whose hard problem is correctness, not scale.

## Decision

- `cmd/api` starts both the HTTP server and the OCPP WebSocket gateway, sharing
  one service layer and one PostgreSQL pool.
- Chargers are looked up by `external_id`; unknown chargers are rejected at
  `BootNotification`.
- The gateway maps OCPP statuses to connectors, publishes normalized meter
  events on the in-process bus, and calls `sessions` service methods for
  `StartTransaction` and `StopTransaction`.
- Background jobs can run in the API (`RUN_JOBS_IN_API=true`, development) or in
  `cmd/worker` (production shape). Every job takes a Postgres advisory lock, so
  two workers never run the same job at once.
- The OCPP port uses one shared development secret via `OCPP_SHARED_SECRET` and
  must not be exposed to the internet.

## Consequences

- One process, one transaction boundary, simple local demos.
- The charger registry and event bus are in memory, so OCPP is single-instance.
  Running two API replicas would not route a charger's socket correctly.
- Scaling the HTTP side independently requires splitting the gateway (likely
  with a shared connection registry) and giving chargers per-device credentials.
- The API and worker split is already supported, which is the part that matters
  for job reliability.
