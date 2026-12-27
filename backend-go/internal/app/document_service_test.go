package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/google/uuid"
)

func applyLaunchMigrations(t *testing.T) {
	t.Helper()
	pool := getTestDB(t)
	defer pool.Close()
	root := findRepoRoot(t)
	for _, name := range []string{"000009_clients.up.sql", "000010_documents.up.sql", "000011_invoices.up.sql", "000012_settlements.up.sql", "000013_invoice_payment_ref.up.sql", "000014_document_job_lease.up.sql", "000015_trip_stop_events.up.sql", "000016_eld_ingest.up.sql", "000017_carrier_pilot.up.sql"} {
		sqlBytes, err := os.ReadFile(filepath.Join(root, "backend-go", "migrations", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(context.Background(), string(sqlBytes)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
}

func sampleRateConPDF() []byte {
	content := "BT /F1 12 Tf 50 740 Td (Rate Confirmation) Tj 0 -20 Td (Load Number: RC-9001) Tj 0 -20 Td (Bill To: Acme Traders) Tj 0 -20 Td (Pickup: Reno Hub) Tj 0 -20 Td (Destination: Salt Lake City Hub) Tj 0 -20 Td (Rate: 1850.00 USD) Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer << /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

func multipartUpload(t *testing.T, docType, tripID, filename string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("doc_type", docType)
	if tripID != "" {
		_ = w.WriteField("trip_id", tripID)
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, w.FormDataContentType()
}

func TestDocumentIntakeReviewCreateTripAndRoles(t *testing.T) {
	applyLaunchMigrations(t)
	db := getTestDB(t)
	defer db.Close()
	storage := t.TempDir()
	t.Setenv("DOCUMENT_STORAGE_DIR", storage)

	app := setupTestApp(t, db, true)
	app.cfg.DocumentStorageDir = storage

	ctx := context.Background()
	password := "DocIntakePass123!"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	fmEmail := fmt.Sprintf("fm-docs-%s@transitops.com", uuid.NewString()[:8])
	driverEmail := fmt.Sprintf("driver-docs-%s@transitops.com", uuid.NewString()[:8])
	otherDriverEmail := fmt.Sprintf("driver-other-%s@transitops.com", uuid.NewString()[:8])
	license := "DL-DOC-" + uuid.NewString()[:6]
	otherLicense := "DL-OTH-" + uuid.NewString()[:6]
	vehicle := "VH-DOC-" + uuid.NewString()[:6]
	hubA := "DocHubA-" + uuid.NewString()[:6]
	hubB := "DocHubB-" + uuid.NewString()[:6]

	_, err = db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, driver_license, created_at, updated_at) VALUES
		($1,$2,$3,'Fleet Manager',true,NULL,now(),now()),
		($4,$5,$3,'Driver',true,$6,now(),now()),
		($7,$8,$3,'Driver',true,$9,now(),now())`,
		uuid.NewString(), fmEmail, hash,
		uuid.NewString(), driverEmail, license,
		uuid.NewString(), otherDriverEmail, otherLicense)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO destinations (name, region) VALUES ($1,'West'), ($2,'West')`, hubA, hubB)
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'Test','Semi',20000,1000,100000,'Available')`, vehicle)
	_, _ = db.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, status) VALUES ($1,'Doc Driver','CDL-A','2030-01-01','5550001111','Available'), ($2,'Other Driver','CDL-A','2030-01-01','5550002222','Available')`, license, otherLicense)
	_, _ = db.Exec(ctx, `INSERT INTO clients (id, code, name, type, is_active) VALUES ($1,$2,'Acme Traders','Customer',true)`, "doc-client-"+uuid.NewString()[:8], "CL-DOC-"+uuid.NewString()[:6])

	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM trip_commercials`)
		_, _ = db.Exec(ctx, `DELETE FROM document_idempotency`)
		_, _ = db.Exec(ctx, `DELETE FROM extraction_jobs`)
		_, _ = db.Exec(ctx, `DELETE FROM documents`)
		_, _ = db.Exec(ctx, `DELETE FROM trips WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM drivers WHERE license_number IN ($1,$2)`, license, otherLicense)
		_, _ = db.Exec(ctx, `DELETE FROM destinations WHERE name IN ($1,$2)`, hubA, hubB)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email IN ($1,$2,$3)`, fmEmail, driverEmail, otherDriverEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email IN ($1,$2,$3)`, fmEmail, driverEmail, otherDriverEmail)
	}()

	fmCookie := loginCookie(t, app, fmEmail, password, "Fleet Manager")
	driverCookie := loginCookie(t, app, driverEmail, password, "Driver")
	otherCookie := loginCookie(t, app, otherDriverEmail, password, "Driver")

	body, ctype := multipartUpload(t, "rate_confirmation", "", "rate-con.pdf", sampleRateConPDF())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", body)
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	req.AddCookie(fmCookie)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var uploaded documentRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		app.processNextDocumentJob(ctx)
		got, _ := app.loadDocument(ctx, uploaded.ID)
		if got.JobState == "succeeded" || got.JobState == "failed" || time.Now().After(deadline) {
			uploaded = got
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if uploaded.JobState != "succeeded" {
		t.Fatalf("extraction did not succeed: %+v", uploaded)
	}

	driverGet := httptest.NewRequest(http.MethodGet, "/api/v1/documents/"+uploaded.ID, nil)
	driverGet.AddCookie(driverCookie)
	driverRec := httptest.NewRecorder()
	app.ServeHTTP(driverRec, driverGet)
	if driverRec.Code != http.StatusForbidden {
		t.Fatalf("driver should not read rate confirmation, got %d %s", driverRec.Code, driverRec.Body.String())
	}

	var extracted map[string]extractedField
	_ = json.Unmarshal(uploaded.ExtractedFields, &extracted)
	if extracted["external_ref"].Value == "" {
		extracted["external_ref"] = extractedField{Value: "RC-9001"}
	}
	if extracted["amount"].Value == "" {
		extracted["amount"] = extractedField{Value: "1850.00"}
	}
	extracted["bill_to"] = extractedField{Value: "Acme Traders"}
	reviewBody, _ := json.Marshal(map[string]any{"decision": "accepted", "fields": extracted, "notes": "corrected"})
	reviewReq := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+uploaded.ID+"/review", bytes.NewReader(reviewBody))
	reviewReq.Header.Set("Content-Type", "application/json")
	reviewReq.AddCookie(fmCookie)
	reviewRec := httptest.NewRecorder()
	app.ServeHTTP(reviewRec, reviewReq)
	if reviewRec.Code != http.StatusOK {
		t.Fatalf("review: %d %s", reviewRec.Code, reviewRec.Body.String())
	}

	createBody, _ := json.Marshal(map[string]any{
		"source_name": hubA, "destination_name": hubB, "vehicle_reg": vehicle, "driver_license": license,
		"cargo_weight": 1200, "planned_distance": 400,
	})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+uploaded.ID+"/create-trip", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(fmCookie)
	createRec := httptest.NewRecorder()
	app.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create trip: %d %s", createRec.Code, createRec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	tripID := int(created["trip_id"].(float64))

	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+uploaded.ID+"/create-trip", bytes.NewReader(createBody))
	replayReq.Header.Set("Content-Type", "application/json")
	replayReq.AddCookie(fmCookie)
	replayRec := httptest.NewRecorder()
	app.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusOK {
		t.Fatalf("replay create trip: %d %s", replayRec.Code, replayRec.Body.String())
	}
	var replayed map[string]any
	_ = json.Unmarshal(replayRec.Body.Bytes(), &replayed)
	if int(replayed["trip_id"].(float64)) != tripID {
		t.Fatalf("replay created a second trip: %+v", replayed)
	}

	podBody, podType := multipartUpload(t, "pod", fmt.Sprintf("%d", tripID), "pod.pdf", sampleRateConPDF())
	podReq := httptest.NewRequest(http.MethodPost, "/api/v1/documents", podBody)
	podReq.Header.Set("Content-Type", podType)
	podReq.Header.Set("Idempotency-Key", uuid.NewString())
	podReq.AddCookie(driverCookie)
	podRec := httptest.NewRecorder()
	app.ServeHTTP(podRec, podReq)
	if podRec.Code != http.StatusCreated && podRec.Code != http.StatusOK {
		t.Fatalf("driver pod upload: %d %s", podRec.Code, podRec.Body.String())
	}

	otherPod, otherType := multipartUpload(t, "pod", fmt.Sprintf("%d", tripID), "pod-other.pdf", sampleRateConPDF())
	otherReq := httptest.NewRequest(http.MethodPost, "/api/v1/documents", otherPod)
	otherReq.Header.Set("Content-Type", otherType)
	otherReq.Header.Set("Idempotency-Key", uuid.NewString())
	otherReq.AddCookie(otherCookie)
	otherRec := httptest.NewRecorder()
	app.ServeHTTP(otherRec, otherReq)
	if otherRec.Code != http.StatusForbidden {
		t.Fatalf("other driver should be denied, got %d %s", otherRec.Code, otherRec.Body.String())
	}
}

func TestReclaimStalledDocumentJob(t *testing.T) {
	applyLaunchMigrations(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()
	id := uuid.NewString()
	_, err := db.Exec(ctx, `INSERT INTO documents (id, uploader_id, uploader_email, doc_type, original_filename, content_type, size_bytes, storage_key, digest, job_state)
		VALUES ($1,'tester','tester@transitops.com','pod','stalled.pdf','application/pdf',12,$2,$3,'processing')`, id, id+".pdf", id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO extraction_jobs (id, document_id, state, attempts, started_at, lease_until)
		VALUES ($1,$2,'processing',1, now() - interval '5 minutes', now() - interval '4 minutes')`, uuid.NewString(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM extraction_jobs WHERE document_id = $1`, id)
		_, _ = db.Exec(ctx, `DELETE FROM documents WHERE id = $1`, id)
	}()
	app.reclaimStalledDocumentJobs(ctx)
	var state string
	if err := db.QueryRow(ctx, `SELECT job_state FROM documents WHERE id = $1`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "queued" {
		t.Fatalf("stalled job should be requeued, got %s", state)
	}
}

func TestPublicOpsPreviewIsUnauthenticated(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/ops-preview", nil)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public preview: %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"source":"live"`)) {
		t.Fatalf("expected live preview payload, got %s", rec.Body.String())
	}
}
