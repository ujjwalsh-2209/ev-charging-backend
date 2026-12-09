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
CREATE INDEX idx_payments_user ON payments (user_id, created_at DESC);
CREATE INDEX idx_payments_pending ON payments (status, created_at) WHERE status IN ('created', 'pending');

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
CREATE INDEX idx_ledger_session ON wallet_ledger (session_id) WHERE session_id IS NOT NULL;

CREATE TABLE webhook_events (
    id           BIGSERIAL PRIMARY KEY,
    gateway      TEXT        NOT NULL,
    event_id     TEXT        NOT NULL,
    type         TEXT        NOT NULL,
    payload      JSONB       NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (gateway, event_id)
);
