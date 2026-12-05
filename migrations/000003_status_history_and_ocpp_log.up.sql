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

