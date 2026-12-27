CREATE UNIQUE INDEX IF NOT EXISTS idx_invoice_payments_invoice_reference
    ON invoice_payments (invoice_id, reference)
    WHERE reference <> '';
