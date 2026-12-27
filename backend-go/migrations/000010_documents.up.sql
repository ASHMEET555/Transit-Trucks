-- Migration 000010: private document intake, extraction jobs, and trip commercial snapshots.

CREATE TABLE IF NOT EXISTS documents (
    id TEXT PRIMARY KEY,
    trip_id INTEGER REFERENCES trips(id) ON DELETE SET NULL,
    uploader_id TEXT NOT NULL,
    uploader_email TEXT NOT NULL,
    doc_type TEXT NOT NULL CHECK (doc_type IN ('rate_confirmation', 'bol', 'pod')),
    original_filename TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    storage_key TEXT NOT NULL UNIQUE,
    digest TEXT NOT NULL,
    page_count INTEGER NOT NULL DEFAULT 0,
    job_state TEXT NOT NULL CHECK (job_state IN ('queued', 'processing', 'succeeded', 'failed')),
    extracted_fields JSONB NOT NULL DEFAULT '{}'::jsonb,
    reviewed_fields JSONB NOT NULL DEFAULT '{}'::jsonb,
    review_status TEXT NOT NULL DEFAULT 'pending' CHECK (review_status IN ('pending', 'reviewed', 'rejected')),
    review_notes TEXT NOT NULL DEFAULT '',
    extraction_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_documents_trip_id ON documents (trip_id);
CREATE INDEX IF NOT EXISTS idx_documents_job_state ON documents (job_state, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_documents_digest_owner_context
    ON documents (digest, uploader_id, doc_type, COALESCE(trip_id, 0));

CREATE TABLE IF NOT EXISTS extraction_jobs (
    id TEXT PRIMARY KEY,
    document_id TEXT NOT NULL UNIQUE REFERENCES documents(id) ON DELETE CASCADE,
    state TEXT NOT NULL CHECK (state IN ('queued', 'processing', 'succeeded', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS document_idempotency (
    user_id TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    request_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, idempotency_key)
);

CREATE TABLE IF NOT EXISTS trip_commercials (
    trip_id INTEGER PRIMARY KEY REFERENCES trips(id) ON DELETE CASCADE,
    document_id TEXT NOT NULL UNIQUE REFERENCES documents(id),
    external_ref TEXT NOT NULL DEFAULT '',
    bill_to_client_id TEXT REFERENCES clients(id),
    pickup_address TEXT NOT NULL DEFAULT '',
    dropoff_address TEXT NOT NULL DEFAULT '',
    pickup_at TEXT NOT NULL DEFAULT '',
    dropoff_at TEXT NOT NULL DEFAULT '',
    amount_minor BIGINT NOT NULL DEFAULT 0,
    currency TEXT NOT NULL DEFAULT 'USD',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
