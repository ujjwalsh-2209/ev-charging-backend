# ADR 0001: Money is an append-only ledger with per-session holds

**Status:** accepted

## Context

A charging session has an unknown final cost when it starts. The customer must
prove they can pay, but must not be charged before energy is delivered. Retries,
duplicate webhooks and double stops must never move money twice. All amounts are
in integer paise, and the invoice, the ledger and the session total must agree.

## Decision

- `wallets` stores materialised `balance_paise` and `held_paise`; the source of
  truth is the append-only `wallet_ledger`.
- Every money change locks the wallet row (`SELECT ... FOR UPDATE`), checks the
  rules, and writes a ledger row with a unique idempotency key in the same
  transaction as the materialised update.
- A session start writes a `hold` for `SESSION_HOLD_PAISE`. A completion writes
  one `capture` (balance down, held down) and creates the invoice. A failed start
  writes `hold_release`. Refunds are new `refund` rows, never edits.
- `available = balance - held`; a hold is refused when available is too small.
- The final bill is capped at the hold. `billing.Settle` scales the invoice lines
  down to that cap, so `invoice.total = session.amount = captured amount`.
- `ledger-check` verifies `balance = sum(ledger)` and exposes a mismatch metric.

## Consequences

- A retry or duplicate payment is harmless: the unique key conflicts and the
  existing row is returned.
- Holds can be reasoned about without trusting the charger: a stuck start is
  failed and released by the reaper.
- Money history is auditable; corrections are reversing entries.
- The additive ledger needs an integrity job and an index on the wallet, and the
  materialised totals must always be written under the same row lock.
- Capping at the hold means an overshooting charger reading is absorbed by the
  operator, not billed to the customer. That is deliberate for this demo; a real
  product would decide this commercially.
