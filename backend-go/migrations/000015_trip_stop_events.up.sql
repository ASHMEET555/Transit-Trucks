CREATE TABLE IF NOT EXISTS trip_stop_events (
    id TEXT PRIMARY KEY,
    trip_id INTEGER NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
    stop_name TEXT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN ('arrival', 'departure')),
    event_time TIMESTAMPTZ NOT NULL DEFAULT now(),
    source TEXT NOT NULL CHECK (source IN ('driver', 'dispatcher')),
    actor_email TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_trip_stop_events_unique
    ON trip_stop_events (trip_id, stop_name, event_type);

CREATE TABLE IF NOT EXISTS detention_settings (
    id TEXT PRIMARY KEY,
    free_minutes INTEGER NOT NULL DEFAULT 120,
    rate_minor_per_hour BIGINT NOT NULL DEFAULT 7500,
    currency TEXT NOT NULL DEFAULT 'USD'
);

INSERT INTO detention_settings (id, free_minutes, rate_minor_per_hour, currency)
VALUES ('default', 120, 7500, 'USD')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS detention_charges (
    trip_id INTEGER PRIMARY KEY REFERENCES trips(id) ON DELETE CASCADE,
    invoice_id TEXT REFERENCES invoices(id) ON DELETE SET NULL,
    dwell_minutes INTEGER NOT NULL,
    billable_minutes INTEGER NOT NULL,
    amount_minor BIGINT NOT NULL,
    approved_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
