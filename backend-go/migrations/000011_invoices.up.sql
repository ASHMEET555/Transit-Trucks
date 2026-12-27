CREATE TABLE IF NOT EXISTS invoice_sequences (
    name TEXT PRIMARY KEY,
    next_value BIGINT NOT NULL
);
INSERT INTO invoice_sequences (name, next_value) VALUES ('invoice', 1) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS invoices (
    id TEXT PRIMARY KEY,
    trip_id INTEGER NOT NULL UNIQUE REFERENCES trips(id),
    client_id TEXT REFERENCES clients(id),
    status TEXT NOT NULL CHECK (status IN ('draft', 'issued', 'paid', 'void')),
    invoice_number TEXT UNIQUE,
    currency TEXT NOT NULL DEFAULT 'USD',
    terms TEXT NOT NULL DEFAULT 'Net 30',
    subtotal_minor BIGINT NOT NULL DEFAULT 0,
    total_minor BIGINT NOT NULL DEFAULT 0,
    snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    pdf_bytes BYTEA,
    issued_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS invoice_lines (
    id TEXT PRIMARY KEY,
    invoice_id TEXT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    description TEXT NOT NULL,
    quantity NUMERIC(12,2) NOT NULL DEFAULT 1,
    unit_amount_minor BIGINT NOT NULL,
    amount_minor BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS invoice_payments (
    id TEXT PRIMARY KEY,
    invoice_id TEXT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    reference TEXT NOT NULL DEFAULT '',
    paid_on DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
