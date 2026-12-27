DROP INDEX IF EXISTS idx_extraction_jobs_lease;
ALTER TABLE extraction_jobs DROP COLUMN IF EXISTS lease_until;
