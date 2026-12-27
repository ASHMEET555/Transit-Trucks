-- Migration 000009: persisted client directory and contact records.
-- Ledger JSON is directory metadata only. It does not post balances,
-- invoices, or expense-ledger entries.

CREATE TABLE IF NOT EXISTS clients (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('Customer', 'Consignee', 'Consignor', 'Consignor & Consignee')),
    address TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT '',
    pin TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    mobile TEXT NOT NULL DEFAULT '',
    gst TEXT NOT NULL DEFAULT '',
    pan_entity TEXT NOT NULL DEFAULT '',
    pan TEXT NOT NULL DEFAULT '',
    branches TEXT NOT NULL DEFAULT '',
    ledger TEXT NOT NULL DEFAULT '',
    tds TEXT NOT NULL DEFAULT '',
    client_to TEXT NOT NULL DEFAULT '',
    business_verticals TEXT NOT NULL DEFAULT '',
    point_based_cn BOOLEAN NOT NULL DEFAULT false,
    default_branch BOOLEAN NOT NULL DEFAULT false,
    custom_fields TEXT NOT NULL DEFAULT '',
    ledgers JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_clients_active_code ON clients (is_active, code);

CREATE TABLE IF NOT EXISTS client_contacts (
    id TEXT PRIMARY KEY,
    client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    mobile TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL DEFAULT 'Primary',
    is_primary BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_client_contacts_client_id ON client_contacts (client_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_client_contacts_one_primary
    ON client_contacts (client_id)
    WHERE is_primary = true AND is_active = true;
