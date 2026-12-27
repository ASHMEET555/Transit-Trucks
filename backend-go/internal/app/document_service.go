package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/google/uuid"
)

type documentRecord struct {
	ID               string          `json:"id"`
	TripID           *int            `json:"trip_id"`
	UploaderEmail    string          `json:"uploader_email"`
	DocType          string          `json:"doc_type"`
	OriginalFilename string          `json:"original_filename"`
	ContentType      string          `json:"content_type"`
	SizeBytes        int64           `json:"size_bytes"`
	Digest           string          `json:"digest"`
	PageCount        int             `json:"page_count"`
	JobState         string          `json:"job_state"`
	ExtractedFields  json.RawMessage `json:"extracted_fields"`
	ReviewedFields   json.RawMessage `json:"reviewed_fields"`
	ReviewStatus     string          `json:"review_status"`
	ReviewNotes      string          `json:"review_notes"`
	ExtractionError  string          `json:"extraction_error"`
	CreatedAt        string          `json:"created_at"`
	UpdatedAt        string          `json:"updated_at"`
}

func (a *App) documentStorageDir() string {
	if a.cfg.DocumentStorageDir != "" {
		return a.cfg.DocumentStorageDir
	}
	if dir := strings.TrimSpace(os.Getenv("DOCUMENT_STORAGE_DIR")); dir != "" {
		return dir
	}
	return filepath.Join("data", "documents")
}

func documentReadRoles() []string {
	return []string{rbac.RoleAdmin, rbac.RoleFleetManager, rbac.RoleFinancialAnalyst, rbac.RoleDriver}
}

func documentWriteRoles() []string {
	return []string{rbac.RoleAdmin, rbac.RoleFleetManager, rbac.RoleDriver}
}

func (a *App) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	tripFilter := strings.TrimSpace(r.URL.Query().Get("trip_id"))
	query := `SELECT id, trip_id, uploader_email, doc_type, original_filename, content_type, size_bytes, digest, page_count,
		job_state, extracted_fields, reviewed_fields, review_status, review_notes, extraction_error, created_at, updated_at
		FROM documents WHERE 1=1`
	args := []any{}
	if tripFilter != "" {
		args = append(args, tripFilter)
		query += fmt.Sprintf(" AND trip_id = $%d", len(args))
	}
	if user.Role == rbac.RoleDriver {
		args = append(args, user.Email, user.DriverLicense)
		query += fmt.Sprintf(` AND (uploader_email = $%d OR trip_id IN (SELECT id FROM trips WHERE driver_license = $%d)) AND doc_type IN ('bol','pod')`, len(args)-1, len(args))
	}
	query += " ORDER BY created_at DESC LIMIT 100"
	rows, err := a.db.Query(r.Context(), query, args...)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list documents.", nil)
		return
	}
	defer rows.Close()
	items := make([]documentRecord, 0)
	for rows.Next() {
		rec, scanErr := scanDocument(rows)
		if scanErr != nil {
			httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list documents.", nil)
			return
		}
		items = append(items, rec)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *App) handleUploadDocument(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	if err := r.ParseMultipartForm(maxDocumentBytes + 1024); err != nil {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Upload must be multipart form data under 10 MB.", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "file is required.", map[string]any{"field": "file"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDocumentBytes+1))
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "MALFORMED_INPUT", "Unable to read uploaded file.", nil)
		return
	}
	if len(data) == 0 || len(data) > maxDocumentBytes {
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Document must be between 1 byte and 10 MB.", nil)
		return
	}
	contentType, err := sniffContentType(header.Header.Get("Content-Type"), data)
	if err != nil {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error(), nil)
		return
	}
	docType := strings.TrimSpace(r.FormValue("doc_type"))
	if docType != "rate_confirmation" && docType != "bol" && docType != "pod" {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "doc_type must be rate_confirmation, bol, or pod.", nil)
		return
	}
	if user.Role == rbac.RoleDriver && docType == "rate_confirmation" {
		httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Drivers cannot upload rate confirmations.", nil)
		return
	}
	var tripID *int
	if raw := strings.TrimSpace(r.FormValue("trip_id")); raw != "" {
		id, convErr := strconv.Atoi(raw)
		if convErr != nil || id <= 0 {
			httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "trip_id must be a positive integer.", nil)
			return
		}
		tripID = &id
	}
	if (docType == "bol" || docType == "pod") && tripID == nil {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "BOL and POD uploads require trip_id.", nil)
		return
	}
	if tripID != nil {
		if !a.canAccessTripDocumentsUser(r.Context(), user, *tripID, true) {
			httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You cannot attach documents to this trip.", nil)
			return
		}
	} else if user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFleetManager {
		httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Only dispatch can upload intake documents.", nil)
		return
	}

	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		httpx.WriteError(w, r, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key header is required.", nil)
		return
	}
	if _, err := uuid.Parse(key); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key must be a valid UUID.", nil)
		return
	}
	reqHash := digest + "|" + docType + "|" + r.FormValue("trip_id")

	ctx := r.Context()
	if existing, ok := a.lookupDocumentIdempotency(ctx, user.ID, key, reqHash); ok {
		httpx.WriteJSON(w, http.StatusOK, existing)
		return
	}

	var existingID string
	tripKey := 0
	if tripID != nil {
		tripKey = *tripID
	}
	err = a.db.QueryRow(ctx, `SELECT id FROM documents WHERE digest = $1 AND uploader_id = $2 AND doc_type = $3 AND COALESCE(trip_id, 0) = $4`,
		digest, user.ID, docType, tripKey).Scan(&existingID)
	if err == nil {
		rec, _ := a.loadDocument(ctx, existingID)
		_ = a.saveDocumentIdempotency(ctx, user.ID, key, existingID, reqHash)
		httpx.WriteJSON(w, http.StatusOK, rec)
		return
	}

	id := uuid.NewString()
	storageKey := id + filepath.Ext(header.Filename)
	if err := os.MkdirAll(a.documentStorageDir(), 0o750); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Document storage is unavailable.", nil)
		return
	}
	dest := filepath.Join(a.documentStorageDir(), storageKey)
	if err := os.WriteFile(dest, data, 0o640); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to store original document.", nil)
		return
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `INSERT INTO documents (
		id, trip_id, uploader_id, uploader_email, doc_type, original_filename, content_type, size_bytes, storage_key, digest, job_state
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'queued')`,
		id, tripID, user.ID, user.Email, docType, header.Filename, contentType, len(data), storageKey, digest)
	if err != nil {
		_ = os.Remove(dest)
		status, code, msg := httpx.MapDBError(err, a.log)
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO extraction_jobs (id, document_id, state) VALUES ($1,$2,'queued')`, uuid.NewString(), id)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to persist extraction job.", nil)
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO document_idempotency (user_id, idempotency_key, document_id, request_hash) VALUES ($1,$2,$3,$4)`,
		user.ID, key, id, reqHash)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to persist idempotency key.", nil)
		return
	}
	recordAuditLogTx(ctx, tx, "documents", id, "upload", user.Email, map[string]any{"doc_type": docType, "trip_id": tripID, "digest": digest})
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save document.", nil)
		return
	}
	rec, err := a.loadDocument(ctx, id)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Document saved but could not be reloaded.", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, rec)
}

func (a *App) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.authorizeDocument(w, r, false)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rec)
}

func (a *App) handleDownloadDocument(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.authorizeDocument(w, r, false)
	if !ok {
		return
	}
	var storageKey, contentType, filename string
	err := a.db.QueryRow(r.Context(), `SELECT storage_key, content_type, original_filename FROM documents WHERE id = $1`, rec.ID).
		Scan(&storageKey, &contentType, &filename)
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found.", nil)
		return
	}
	path := filepath.Join(a.documentStorageDir(), storageKey)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `inline; filename="`+filename+`"`)
	http.ServeFile(w, r, path)
}

func (a *App) handleRetryDocument(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.authorizeDocument(w, r, true)
	if !ok {
		return
	}
	if rec.JobState != "failed" && rec.JobState != "succeeded" {
		httpx.WriteError(w, r, http.StatusConflict, "JOB_NOT_RETRYABLE", "Only failed or completed extractions can be retried.", nil)
		return
	}
	ctx := r.Context()
	_, err := a.db.Exec(ctx, `UPDATE documents SET job_state = 'queued', extraction_error = '', updated_at = now() WHERE id = $1`, rec.ID)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to queue retry.", nil)
		return
	}
	_, _ = a.db.Exec(ctx, `UPDATE extraction_jobs SET state = 'queued', last_error = '', lease_until = NULL, updated_at = now() WHERE document_id = $1`, rec.ID)
	updated, _ := a.loadDocument(ctx, rec.ID)
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (a *App) handleReviewDocument(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	if user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFleetManager {
		httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Only dispatch can review documents.", nil)
		return
	}
	rec, ok := a.authorizeDocument(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Decision string                     `json:"decision"`
		Notes    string                     `json:"notes"`
		Fields   map[string]extractedField  `json:"fields"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	if body.Decision != "accepted" && body.Decision != "rejected" {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "decision must be accepted or rejected.", nil)
		return
	}
	if rec.DocType == "rate_confirmation" && body.Decision == "accepted" {
		if strings.TrimSpace(body.Fields["external_ref"].Value) == "" || strings.TrimSpace(body.Fields["amount"].Value) == "" {
			httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Reviewed rate confirmations need an external reference and amount.", nil)
			return
		}
	}
	if (rec.DocType == "bol" || rec.DocType == "pod") && rec.TripID != nil && body.Decision == "accepted" {
		var expected string
		_ = a.db.QueryRow(r.Context(), `SELECT COALESCE(external_ref,'') FROM trip_commercials WHERE trip_id = $1`, *rec.TripID).Scan(&expected)
		got := strings.TrimSpace(body.Fields["external_ref"].Value)
		if got == "" {
			httpx.WriteError(w, r, http.StatusUnprocessableEntity, "MANUAL_REVIEW_REQUIRED", "Enter the load reference before accepting this delivery document.", nil)
			return
		}
		if expected != "" && !strings.EqualFold(expected, got) {
			httpx.WriteError(w, r, http.StatusConflict, "DOCUMENT_MISMATCH", "Load reference on the delivery document does not match the trip.", map[string]any{
				"expected": expected,
				"got":      got,
			})
			return
		}
	}
	status := "reviewed"
	if body.Decision == "rejected" {
		status = "rejected"
	}
	fields, _ := json.Marshal(body.Fields)
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE documents SET reviewed_fields = $2, review_status = $3, review_notes = $4, updated_at = now() WHERE id = $1`,
		rec.ID, fields, status, strings.TrimSpace(body.Notes))
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save review.", nil)
		return
	}
	recordAuditLogTx(ctx, tx, "documents", rec.ID, "review_"+status, user.Email, map[string]any{"notes": body.Notes})
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save review.", nil)
		return
	}
	updated, _ := a.loadDocument(ctx, rec.ID)
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (a *App) handleCreateTripFromDocument(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	if user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFleetManager {
		httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Only dispatch can create a trip from a rate confirmation.", nil)
		return
	}
	rec, ok := a.authorizeDocument(w, r, true)
	if !ok {
		return
	}
	if rec.DocType != "rate_confirmation" || rec.ReviewStatus != "reviewed" {
		httpx.WriteError(w, r, http.StatusConflict, "REVIEW_REQUIRED", "Review and accept the rate confirmation before creating a trip.", nil)
		return
	}
	var existingTrip int
	if err := a.db.QueryRow(r.Context(), `SELECT trip_id FROM trip_commercials WHERE document_id = $1`, rec.ID).Scan(&existingTrip); err == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"trip_id": existingTrip, "document_id": rec.ID, "replayed": true})
		return
	}

	var req struct {
		SourceName      string  `json:"source_name"`
		DestinationName string  `json:"destination_name"`
		VehicleReg      string  `json:"vehicle_reg"`
		DriverLicense   string  `json:"driver_license"`
		CargoWeight     float64 `json:"cargo_weight"`
		PlannedDistance float64 `json:"planned_distance"`
		BillToClientID  string  `json:"bill_to_client_id"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	req.SourceName = strings.TrimSpace(req.SourceName)
	req.DestinationName = strings.TrimSpace(req.DestinationName)
	req.VehicleReg = strings.TrimSpace(req.VehicleReg)
	req.DriverLicense = strings.TrimSpace(req.DriverLicense)
	if req.SourceName == "" || req.DestinationName == "" || req.VehicleReg == "" || req.DriverLicense == "" || req.CargoWeight <= 0 {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Source, destination, vehicle, driver, and cargo weight are required.", nil)
		return
	}
	if req.SourceName == req.DestinationName {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "SAME_ENDPOINTS", "Source and destination hubs must be different.", nil)
		return
	}

	fields := map[string]extractedField{}
	_ = json.Unmarshal(rec.ReviewedFields, &fields)
	amountMinor := parseAmountMinor(fields["amount"].Value)
	currency := strings.ToUpper(strings.TrimSpace(fields["currency"].Value))
	if currency == "" {
		currency = "USD"
	}
	revenue := float64(amountMinor) / 100.0

	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(ctx)

	var tripID int
	err = tx.QueryRow(ctx, `INSERT INTO trips (source_name, destination_name, vehicle_reg, driver_license, cargo_weight, planned_distance, revenue, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'Draft', now(), now()) RETURNING id`,
		req.SourceName, req.DestinationName, req.VehicleReg, req.DriverLicense, req.CargoWeight, req.PlannedDistance, revenue).Scan(&tripID)
	if err != nil {
		status, code, msg := httpx.MapDBError(err, a.log)
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	var clientID *string
	if strings.TrimSpace(req.BillToClientID) != "" {
		clientID = &req.BillToClientID
	}
	_, err = tx.Exec(ctx, `INSERT INTO trip_commercials (
		trip_id, document_id, external_ref, bill_to_client_id, pickup_address, dropoff_address, pickup_at, dropoff_at, amount_minor, currency
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		tripID, rec.ID, fields["external_ref"].Value, clientID, fields["pickup_address"].Value, fields["dropoff_address"].Value,
		fields["pickup_at"].Value, fields["dropoff_at"].Value, amountMinor, currency)
	if err != nil {
		status, code, msg := httpx.MapDBError(err, a.log)
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	_, _ = tx.Exec(ctx, `UPDATE documents SET trip_id = $2, updated_at = now() WHERE id = $1`, rec.ID, tripID)
	recordAuditLogTx(ctx, tx, "trips", fmt.Sprintf("%d", tripID), "create_from_document", user.Email, map[string]any{"document_id": rec.ID})
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create trip.", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"trip_id": tripID, "document_id": rec.ID, "replayed": false})
}

func (a *App) authorizeDocument(w http.ResponseWriter, r *http.Request, write bool) (documentRecord, bool) {
	user := middleware.GetUser(r)
	id := r.PathValue("id")
	rec, err := a.loadDocument(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found.", nil)
		return documentRecord{}, false
	}
	if user.Role == rbac.RoleDriver {
		if rec.DocType == "rate_confirmation" {
			httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Drivers cannot view customer rate documents.", nil)
			return documentRecord{}, false
		}
		if rec.TripID == nil || !a.canAccessTripDocumentsUser(r.Context(), user, *rec.TripID, write) {
			httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Drivers can only access paperwork for assigned trips.", nil)
			return documentRecord{}, false
		}
	}
	if user.Role == rbac.RoleFinancialAnalyst && write {
		httpx.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Finance can review documents without changing intake.", nil)
		return documentRecord{}, false
	}
	return rec, true
}

func (a *App) loadDocument(ctx context.Context, id string) (documentRecord, error) {
	row := a.db.QueryRow(ctx, `SELECT id, trip_id, uploader_email, doc_type, original_filename, content_type, size_bytes, digest, page_count,
		job_state, extracted_fields, reviewed_fields, review_status, review_notes, extraction_error, created_at, updated_at
		FROM documents WHERE id = $1`, id)
	return scanDocument(row)
}

type documentScanner interface {
	Scan(dest ...any) error
}

func scanDocument(row documentScanner) (documentRecord, error) {
	var rec documentRecord
	var created, updated time.Time
	err := row.Scan(&rec.ID, &rec.TripID, &rec.UploaderEmail, &rec.DocType, &rec.OriginalFilename, &rec.ContentType, &rec.SizeBytes, &rec.Digest, &rec.PageCount,
		&rec.JobState, &rec.ExtractedFields, &rec.ReviewedFields, &rec.ReviewStatus, &rec.ReviewNotes, &rec.ExtractionError, &created, &updated)
	if err != nil {
		return rec, err
	}
	rec.CreatedAt = created.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return rec, nil
}

func (a *App) lookupDocumentIdempotency(ctx context.Context, userID, key, hash string) (documentRecord, bool) {
	var docID, storedHash string
	err := a.db.QueryRow(ctx, `SELECT document_id, request_hash FROM document_idempotency WHERE user_id = $1 AND idempotency_key = $2`, userID, key).
		Scan(&docID, &storedHash)
	if err != nil {
		return documentRecord{}, false
	}
	if storedHash != hash {
		return documentRecord{}, false
	}
	rec, err := a.loadDocument(ctx, docID)
	return rec, err == nil
}

func (a *App) saveDocumentIdempotency(ctx context.Context, userID, key, docID, hash string) error {
	_, err := a.db.Exec(ctx, `INSERT INTO document_idempotency (user_id, idempotency_key, document_id, request_hash)
		VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, userID, key, docID, hash)
	return err
}

func parseAmountMinor(raw string) int64 {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if raw == "" {
		return 0
	}
	parts := strings.SplitN(raw, ".", 2)
	major, _ := strconv.ParseInt(parts[0], 10, 64)
	minor := int64(0)
	if len(parts) == 2 {
		frac := parts[1] + "00"
		minor, _ = strconv.ParseInt(frac[:2], 10, 64)
	}
	return major*100 + minor
}

func (a *App) canAccessTripDocumentsUser(ctx context.Context, user *auth.SessionUser, tripID int, write bool) bool {
	_ = write
	if user.Role == rbac.RoleAdmin || user.Role == rbac.RoleFleetManager || user.Role == rbac.RoleFinancialAnalyst {
		return true
	}
	if user.Role != rbac.RoleDriver {
		return false
	}
	var license string
	err := a.db.QueryRow(ctx, `SELECT driver_license FROM trips WHERE id = $1`, tripID).Scan(&license)
	return err == nil && license == user.DriverLicense
}
