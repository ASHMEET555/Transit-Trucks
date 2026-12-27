package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"time"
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
				a.processNextDocumentJob(ctx)
			}
		}
	}()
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
	_, _ = tx.Exec(ctx, `UPDATE extraction_jobs SET state = 'processing', attempts = attempts + 1, started_at = now(), updated_at = now() WHERE document_id = $1`, docID)
	if err := tx.Commit(ctx); err != nil {
		return
	}

	path := filepath.Join(a.documentStorageDir(), storageKey)
	pages, extractErr := extractDocumentText(path, contentType)
	if extractErr != nil {
		_, _ = a.db.Exec(ctx, `UPDATE documents SET job_state = 'failed', extraction_error = $2, updated_at = now() WHERE id = $1`, docID, extractErr.Error())
		_, _ = a.db.Exec(ctx, `UPDATE extraction_jobs SET state = 'failed', last_error = $2, finished_at = now(), updated_at = now() WHERE document_id = $1`, docID, extractErr.Error())
		return
	}
	fields := parseExtractedFields(docType, pages)
	payload, _ := json.Marshal(fields)
	_, _ = a.db.Exec(ctx, `UPDATE documents SET job_state = 'succeeded', page_count = $2, extracted_fields = $3, extraction_error = '', updated_at = now() WHERE id = $1`,
		docID, len(pages), payload)
	_, _ = a.db.Exec(ctx, `UPDATE extraction_jobs SET state = 'succeeded', last_error = '', finished_at = now(), updated_at = now() WHERE document_id = $1`, docID)
}
