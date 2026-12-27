ALTER TABLE vehicle_positions DROP CONSTRAINT IF EXISTS vehicle_positions_source_check;
ALTER TABLE vehicle_positions ADD CONSTRAINT vehicle_positions_source_check
    CHECK (source IN ('simulator', 'device', 'manual'));
ALTER TABLE vehicle_positions ADD COLUMN IF NOT EXISTS origin TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS trip_tracking_links (
    id TEXT PRIMARY KEY,
    trip_id INTEGER NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
    token_digest TEXT NOT NULL UNIQUE,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revoked_by TEXT
);
CREATE INDEX IF NOT EXISTS idx_trip_tracking_links_trip ON trip_tracking_links (trip_id, created_at DESC);

CREATE TABLE IF NOT EXISTS broker_status_drafts (
    trip_id INTEGER PRIMARY KEY REFERENCES trips(id) ON DELETE CASCADE,
    body TEXT NOT NULL,
    stale BOOLEAN NOT NULL DEFAULT false,
    unavailable_reason TEXT NOT NULL DEFAULT '',
    generated_by TEXT NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS eld_provider_status (
    provider TEXT PRIMARY KEY,
    last_success_at TIMESTAMPTZ,
    last_success_event_id TEXT NOT NULL DEFAULT '',
    last_success_vehicle_reg TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    last_error_kind TEXT NOT NULL DEFAULT '',
    last_error_at TIMESTAMPTZ,
    last_sync_at TIMESTAMPTZ
);

INSERT INTO eld_provider_status (provider) VALUES ('samsara'), ('transit-eld')
ON CONFLICT (provider) DO NOTHING;

CREATE OR REPLACE VIEW finance_invoice_export AS
SELECT
    i.id AS invoice_id,
    i.invoice_number,
    i.trip_id,
    i.status,
    CASE
        WHEN i.status = 'issued' AND COALESCE(p.paid_minor, 0) > 0 AND (i.total_minor - COALESCE(p.paid_minor, 0)) > 0 THEN 'partial'
        ELSE i.status
    END AS display_status,
    i.currency,
    i.total_minor,
    COALESCE(p.paid_minor, 0) AS paid_minor,
    (i.total_minor - COALESCE(p.paid_minor, 0)) AS balance_minor,
    i.issued_at,
    i.terms,
    i.created_at
FROM invoices i
LEFT JOIN (
    SELECT invoice_id, SUM(amount_minor) AS paid_minor
    FROM invoice_payments
    GROUP BY invoice_id
) p ON p.invoice_id = i.id;

CREATE OR REPLACE VIEW finance_payment_export AS
SELECT
    p.id AS payment_id,
    p.invoice_id,
    i.invoice_number,
    i.trip_id,
    i.currency,
    p.amount_minor,
    p.reference,
    p.paid_on,
    p.created_at
FROM invoice_payments p
JOIN invoices i ON i.id = p.invoice_id;

CREATE OR REPLACE VIEW finance_settlement_export AS
SELECT
    r.id AS run_id,
    l.trip_id,
    l.driver_license,
    l.rule_type,
    l.miles,
    l.amount_minor,
    l.adjustment_minor,
    (l.amount_minor + l.adjustment_minor) AS payable_minor,
    r.status,
    r.period_start,
    r.period_end,
    r.approved_at
FROM settlement_lines l
JOIN settlement_runs r ON r.id = l.run_id
WHERE r.status = 'approved' AND l.approved = true;
