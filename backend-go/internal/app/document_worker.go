package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"time"
)

const (
	documentExtractTimeout = 45 * time.Second
	documentJobLease       = 90 * time.Second
	documentJobMaxAttempts = 3
)

func (a *App) startDocumentWorker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(750 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.reclaimStalledDocumentJobs(ctx)
				a.processNextDocumentJob(ctx)
			}
		}
	}()
}

func (a *App) reclaimStalledDocumentJobs(ctx context.Context) {
	_, _ = a.db.Exec(ctx, `
		UPDATE documents d
		SET job_state = CASE WHEN j.attempts >= $1 THEN 'failed' ELSE 'queued' END,
			extraction_error = CASE WHEN j.attempts >= $1 THEN 'extraction lease expired' ELSE d.extraction_error END,
			updated_at = now()
		FROM extraction_jobs j
		WHERE d.id = j.document_id
		  AND d.job_state = 'processing'
		  AND j.state = 'processing'
		  AND COALESCE(j.lease_until, j.started_at + ($2 * interval '1 second')) < now()`,
		documentJobMaxAttempts, int(documentJobLease.Seconds()))
	_, _ = a.db.Exec(ctx, `
		UPDATE extraction_jobs
		SET state = CASE WHEN attempts >= $1 THEN 'failed' ELSE 'queued' END,
			last_error = CASE WHEN attempts >= $1 THEN 'extraction lease expired' ELSE last_error END,
			finished_at = CASE WHEN attempts >= $1 THEN now() ELSE finished_at END,
			lease_until = NULL,
			updated_at = now()
		WHERE state = 'processing'
		  AND COALESCE(lease_until, started_at + ($2 * interval '1 second')) < now()`,
		documentJobMaxAttempts, int(documentJobLease.Seconds()))
}

func (a *App) processNextDocumentJob(ctx context.Context) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)

	var docID, storageKey, contentType, docType string
	err = tx.QueryRow(ctx, `SELECT d.id, d.storage_key, d.content_type, d.doc_type
		FROM documents d
		WHERE d.job_state = 'queued'
		ORDER BY d.created_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&docID, &storageKey, &contentType, &docType)
	if err != nil {
		return
	}
	_, _ = tx.Exec(ctx, `UPDATE documents SET job_state = 'processing', updated_at = now() WHERE id = $1`, docID)
	_, _ = tx.Exec(ctx, `UPDATE extraction_jobs SET state = 'processing', attempts = attempts + 1, started_at = now(), lease_until = now() + ($2 * interval '1 second'), updated_at = now() WHERE document_id = $1`, docID, int(documentJobLease.Seconds()))
	if err := tx.Commit(ctx); err != nil {
		return
	}

	extractCtx, cancel := context.WithTimeout(ctx, documentExtractTimeout)
	defer cancel()
	path := filepath.Join(a.documentStorageDir(), storageKey)
	pages, extractErr := extractDocumentText(extractCtx, path, contentType)
	if extractErr != nil {
		a.finishDocumentJob(ctx, docID, "failed", 0, nil, extractErr.Error())
		return
	}
	fields := parseExtractedFields(docType, pages)
	payload, _ := json.Marshal(fields)
	a.finishDocumentJob(ctx, docID, "succeeded", len(pages), payload, "")
}

func (a *App) finishDocumentJob(ctx context.Context, docID, state string, pageCount int, fields []byte, errMsg string) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	if state == "succeeded" {
		_, err = tx.Exec(ctx, `UPDATE documents SET job_state = 'succeeded', page_count = $2, extracted_fields = $3, extraction_error = '', updated_at = now() WHERE id = $1 AND job_state = 'processing'`,
			docID, pageCount, fields)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE extraction_jobs SET state = 'succeeded', last_error = '', finished_at = now(), lease_until = NULL, updated_at = now() WHERE document_id = $1 AND state = 'processing'`, docID)
		}
	} else {
		_, err = tx.Exec(ctx, `UPDATE documents SET job_state = 'failed', extraction_error = $2, updated_at = now() WHERE id = $1 AND job_state = 'processing'`, docID, errMsg)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE extraction_jobs SET state = 'failed', last_error = $2, finished_at = now(), lease_until = NULL, updated_at = now() WHERE document_id = $1 AND state = 'processing'`, docID, errMsg)
		}
	}
	if err != nil {
		return
	}
	_ = tx.Commit(ctx)
}
