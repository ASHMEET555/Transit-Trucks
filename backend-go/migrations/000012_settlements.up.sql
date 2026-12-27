CREATE TABLE IF NOT EXISTS driver_pay_rules (
    id TEXT PRIMARY KEY,
    driver_license TEXT REFERENCES drivers(license_number),
    rule_type TEXT NOT NULL CHECK (rule_type IN ('per_trip', 'per_mile')),
    rate_minor BIGINT NOT NULL CHECK (rate_minor >= 0),
    currency TEXT NOT NULL DEFAULT 'USD',
    effective_from DATE NOT NULL,
    effective_to DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS settlement_runs (
    id TEXT PRIMARY KEY,
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('preview', 'approved')),
    created_by TEXT NOT NULL,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS settlement_lines (
    id TEXT PRIMARY KEY,
    run_id TEXT NOT NULL REFERENCES settlement_runs(id) ON DELETE CASCADE,
    trip_id INTEGER NOT NULL REFERENCES trips(id),
    driver_license TEXT NOT NULL,
    rule_id TEXT,
    rule_type TEXT NOT NULL,
    rate_minor BIGINT NOT NULL,
    miles NUMERIC(12,1),
    amount_minor BIGINT NOT NULL,
    flagged BOOLEAN NOT NULL DEFAULT false,
    flag_reason TEXT NOT NULL DEFAULT '',
    adjustment_minor BIGINT NOT NULL DEFAULT 0,
    adjustment_reason TEXT NOT NULL DEFAULT '',
    approved BOOLEAN NOT NULL DEFAULT false
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_settlement_one_approved_trip
    ON settlement_lines (trip_id)
    WHERE approved = true;
