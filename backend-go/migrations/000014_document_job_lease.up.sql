ALTER TABLE extraction_jobs ADD COLUMN IF NOT EXISTS lease_until TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_extraction_jobs_lease ON extraction_jobs (state, lease_until);
