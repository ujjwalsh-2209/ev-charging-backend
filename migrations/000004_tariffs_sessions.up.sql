CREATE TABLE tariffs (
    id                          BIGSERIAL PRIMARY KEY,
    name                        TEXT        NOT NULL UNIQUE,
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
