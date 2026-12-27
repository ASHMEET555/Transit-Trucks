CREATE TABLE IF NOT EXISTS eld_vehicle_maps (
    provider TEXT NOT NULL,
    provider_vehicle_id TEXT NOT NULL,
    vehicle_reg TEXT NOT NULL REFERENCES vehicles(registration_number) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, provider_vehicle_id)
);

CREATE TABLE IF NOT EXISTS eld_events (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    provider_event_id TEXT NOT NULL,
    provider_vehicle_id TEXT NOT NULL,
    vehicle_reg TEXT NOT NULL REFERENCES vehicles(registration_number) ON DELETE CASCADE,
    recorded_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    latitude DOUBLE PRECISION NOT NULL,
    longitude DOUBLE PRECISION NOT NULL,
    heading_deg DOUBLE PRECISION NOT NULL,
    speed_kmh DOUBLE PRECISION NOT NULL,
    fuel_pct DOUBLE PRECISION NULL,
    accepted BOOLEAN NOT NULL,
    ignore_reason TEXT NOT NULL DEFAULT '',
    UNIQUE (provider, provider_event_id)
);

CREATE INDEX IF NOT EXISTS idx_eld_events_vehicle_recorded
    ON eld_events (vehicle_reg, recorded_at DESC);
