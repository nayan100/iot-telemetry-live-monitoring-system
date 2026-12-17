DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS timescaledb;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'timescaledb extension unavailable; continuing with standard PostgreSQL';
END $$;

CREATE TABLE IF NOT EXISTS devices (
    device_id          TEXT PRIMARY KEY,
    latitude           DOUBLE PRECISION NOT NULL,
    longitude          DOUBLE PRECISION NOT NULL,
    last_temperature_c DOUBLE PRECISION NOT NULL,
    last_humidity_pct  DOUBLE PRECISION NOT NULL,
    last_seen_at       TIMESTAMPTZ NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS telemetry (
    recorded_at   TIMESTAMPTZ NOT NULL,
    device_id     TEXT NOT NULL REFERENCES devices(device_id) ON DELETE CASCADE,
    temperature_c DOUBLE PRECISION NOT NULL,
    humidity_pct  DOUBLE PRECISION NOT NULL,
    latitude      DOUBLE PRECISION NOT NULL,
    longitude     DOUBLE PRECISION NOT NULL
);

DO $$
BEGIN
    PERFORM create_hypertable(
        'telemetry',
        'recorded_at',
        chunk_time_interval => INTERVAL '1 day',
        if_not_exists => TRUE
    );
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'create_hypertable skipped; using standard PostgreSQL table and B-Tree index';
END $$;

CREATE INDEX IF NOT EXISTS idx_telemetry_device_time_desc
    ON telemetry (device_id, recorded_at DESC);
