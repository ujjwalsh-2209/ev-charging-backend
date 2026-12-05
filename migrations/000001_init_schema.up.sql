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