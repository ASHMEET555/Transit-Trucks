DROP VIEW IF EXISTS finance_settlement_export;
DROP VIEW IF EXISTS finance_payment_export;
DROP VIEW IF EXISTS finance_invoice_export;
DROP TABLE IF EXISTS eld_provider_status;
DROP TABLE IF EXISTS broker_status_drafts;
DROP TABLE IF EXISTS trip_tracking_links;
ALTER TABLE vehicle_positions DROP COLUMN IF EXISTS origin;
ALTER TABLE vehicle_positions DROP CONSTRAINT IF EXISTS vehicle_positions_source_check;
ALTER TABLE vehicle_positions ADD CONSTRAINT vehicle_positions_source_check
    CHECK (source IN ('simulator', 'device'));
