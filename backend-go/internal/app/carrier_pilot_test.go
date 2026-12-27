package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/google/uuid"
)

func TestTrackingLinksPublicPrivacyAndBrokerDraft(t *testing.T) {
	applyLaunchMigrations(t)
	applyMigration000006Up(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()
	password := "TrackPass123!"
	hash, _ := auth.HashPassword(password)
	suffix := uuid.NewString()[:8]
	fmEmail := "trk-fm-" + suffix + "@transitops.com"
	driverEmail := "trk-drv-" + suffix + "@transitops.com"
	finEmail := "trk-fin-" + suffix + "@transitops.com"
	license := "DL-TRK-" + suffix
	vehicle := "VH-TRK-" + suffix
	hubA := "TrackHubA-" + suffix
	hubB := "TrackHubB-" + suffix

	_, err := db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, driver_license, created_at, updated_at) VALUES
		($1,$2,$3,'Fleet Manager',true,NULL,now(),now()),
		($4,$5,$3,'Driver',true,$6,now(),now()),
		($7,$8,$3,'Financial Analyst',true,NULL,now(),now())`,
		uuid.NewString(), fmEmail, hash, uuid.NewString(), driverEmail, license, uuid.NewString(), finEmail)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO destinations (name, region, latitude, longitude) VALUES ($1,'West',39.5,-119.8), ($2,'West',40.7,-111.9)`, hubA, hubB)
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'Track','Semi',20000,1000,80000,'On Trip')`, vehicle)
	_, _ = db.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, status) VALUES ($1,'Secret Driver','Heavy','2030-01-01','5550007777','On Trip')`, license)
	var tripID int
	if err := db.QueryRow(ctx, `INSERT INTO trips (source_name, destination_name, vehicle_reg, driver_license, cargo_weight, planned_distance, revenue, status, start_odometer)
		VALUES ($1,$2,$3,$4,1000,100,2500,'Dispatched',1000) RETURNING id`, hubA, hubB, vehicle, license).Scan(&tripID); err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO vehicle_positions (vehicle_reg, latitude, longitude, heading_deg, speed_kmh, recorded_at, source, origin)
		VALUES ($1,39.53,-119.81,90,55,now(),'simulator','simulator')`, vehicle)
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM broker_status_drafts WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM trip_tracking_links WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM vehicle_positions WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM trips WHERE id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM drivers WHERE license_number = $1`, license)
		_, _ = db.Exec(ctx, `DELETE FROM destinations WHERE name IN ($1,$2)`, hubA, hubB)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email IN ($1,$2,$3)`, fmEmail, driverEmail, finEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email IN ($1,$2,$3)`, fmEmail, driverEmail, finEmail)
	}()

	fm := loginCookie(t, app, fmEmail, password, "Fleet Manager")
	driver := loginCookie(t, app, driverEmail, password, "Driver")

	create := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/tracking-links", tripID), bytes.NewReader([]byte(`{"expires_in_hours":24}`)))
	create.Header.Set("Content-Type", "application/json")
	create.AddCookie(fm)
	createRec := httptest.NewRecorder()
	app.ServeHTTP(createRec, create)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create link: %d %s", createRec.Code, createRec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	token, _ := created["token"].(string)
	linkID, _ := created["id"].(string)
	if token == "" || linkID == "" {
		t.Fatalf("missing token: %s", createRec.Body.String())
	}
	var storedDigest string
	_ = db.QueryRow(ctx, `SELECT token_digest FROM trip_tracking_links WHERE id = $1`, linkID).Scan(&storedDigest)
	if storedDigest == token || storedDigest != hashTrackingToken(token) {
		t.Fatalf("token must be stored as a digest")
	}

	denied := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/tracking-links", tripID), bytes.NewReader([]byte(`{}`)))
	denied.Header.Set("Content-Type", "application/json")
	denied.AddCookie(driver)
	deniedRec := httptest.NewRecorder()
	app.ServeHTTP(deniedRec, denied)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("driver create should be forbidden, got %d", deniedRec.Code)
	}

	public := httptest.NewRequest(http.MethodGet, "/api/v1/public/track/"+token, nil)
	publicRec := httptest.NewRecorder()
	app.ServeHTTP(publicRec, public)
	if publicRec.Code != http.StatusOK {
		t.Fatalf("public track: %d %s", publicRec.Code, publicRec.Body.String())
	}
	body := publicRec.Body.String()
	for _, leak := range []string{license, "Secret Driver", "5550007777", "revenue", "payroll", "document", driverEmail} {
		if strings.Contains(body, leak) {
			t.Fatalf("public payload leaked %q: %s", leak, body)
		}
	}
	var payload map[string]any
	_ = json.Unmarshal(publicRec.Body.Bytes(), &payload)
	if payload["trip_stage"] != "Dispatched" || payload["load_reference"] == nil {
		t.Fatalf("unexpected public payload: %s", body)
	}

	unknown := httptest.NewRequest(http.MethodGet, "/api/v1/public/track/not-a-real-token", nil)
	unknownRec := httptest.NewRecorder()
	app.ServeHTTP(unknownRec, unknown)
	if unknownRec.Code != http.StatusNotFound {
		t.Fatalf("unrelated token should 404, got %d", unknownRec.Code)
	}

	expire := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/tracking-links/%s/expire", tripID, linkID), nil)
	expire.AddCookie(fm)
	expireRec := httptest.NewRecorder()
	app.ServeHTTP(expireRec, expire)
	if expireRec.Code != http.StatusOK {
		t.Fatalf("expire: %d %s", expireRec.Code, expireRec.Body.String())
	}
	expired := httptest.NewRequest(http.MethodGet, "/api/v1/public/track/"+token, nil)
	expiredRec := httptest.NewRecorder()
	app.ServeHTTP(expiredRec, expired)
	if expiredRec.Code != http.StatusGone {
		t.Fatalf("expired token should 410, got %d %s", expiredRec.Code, expiredRec.Body.String())
	}

	create2 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/tracking-links", tripID), bytes.NewReader([]byte(`{"expires_in_hours":24}`)))
	create2.Header.Set("Content-Type", "application/json")
	create2.AddCookie(fm)
	create2Rec := httptest.NewRecorder()
	app.ServeHTTP(create2Rec, create2)
	var created2 map[string]any
	_ = json.Unmarshal(create2Rec.Body.Bytes(), &created2)
	token2, _ := created2["token"].(string)
	link2, _ := created2["id"].(string)
	revoke := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/tracking-links/%s/revoke", tripID, link2), nil)
	revoke.AddCookie(fm)
	revokeRec := httptest.NewRecorder()
	app.ServeHTTP(revokeRec, revoke)
	if revokeRec.Code != http.StatusOK {
		t.Fatalf("revoke: %d %s", revokeRec.Code, revokeRec.Body.String())
	}
	revoked := httptest.NewRequest(http.MethodGet, "/api/v1/public/track/"+token2, nil)
	revokedRec := httptest.NewRecorder()
	app.ServeHTTP(revokedRec, revoked)
	if revokedRec.Code != http.StatusGone {
		t.Fatalf("revoked token should 410, got %d", revokedRec.Code)
	}

	draftReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/broker-draft", tripID), bytes.NewReader([]byte(`{}`)))
	draftReq.Header.Set("Content-Type", "application/json")
	draftReq.AddCookie(fm)
	draftRec := httptest.NewRecorder()
	app.ServeHTTP(draftRec, draftReq)
	if draftRec.Code != http.StatusOK {
		t.Fatalf("broker draft: %d %s", draftRec.Code, draftRec.Body.String())
	}
	if !strings.Contains(draftRec.Body.String(), "unavailable") && !strings.Contains(draftRec.Body.String(), "Position:") {
		t.Fatalf("draft should mention position or unavailable: %s", draftRec.Body.String())
	}
}

func TestSamsaraAdapterFixtures(t *testing.T) {
	applyLaunchMigrations(t)
	applyMigration000006Up(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()
	password := "SamPass123!"
	hash, _ := auth.HashPassword(password)
	suffix := uuid.NewString()[:8]
	fmEmail := "sam-fm-" + suffix + "@transitops.com"
	vehicle := "VH-SAM-" + suffix
	device := "212014918732717"
	_, err := db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, created_at, updated_at) VALUES ($1,$2,$3,'Fleet Manager',true,now(),now())`, uuid.NewString(), fmEmail, hash)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'Sam','Semi',20000,1000,80000,'Available')`, vehicle)
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM eld_events WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM eld_vehicle_maps WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM vehicle_positions WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email = $1`, fmEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email = $1`, fmEmail)
	}()

	t.Setenv("SAMSARA_WEBHOOK_SECRET", "c2Ftc2FyYS1maXh0dXJlLXNlY3JldA==")
	root := findRepoRoot(t)
	fixture, err := os.ReadFile(filepath.Join(root, "backend-go", "testdata", "samsara-gps-webhook.json"))
	if err != nil {
		t.Fatal(err)
	}
	nowStamp := time.Now().UTC().Format(time.RFC3339)
	fixture = bytes.ReplaceAll(fixture, []byte("2026-12-28T06:00:00Z"), []byte(nowStamp))

	sign := func(body []byte, ts string) string {
		mac := hmac.New(sha256.New, samsaraSecretBytes("c2Ftc2FyYS1maXh0dXJlLXNlY3JldA=="))
		_, _ = mac.Write([]byte("v1:" + ts + ":"))
		_, _ = mac.Write(body)
		return "v1=" + hex.EncodeToString(mac.Sum(nil))
	}
	postWebhook := func(body []byte, ts, sig string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/eld/samsara/webhook", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Samsara-Timestamp", ts)
		req.Header.Set("X-Samsara-Signature", sig)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec
	}

	ts := "1735365600"
	if rec := postWebhook(fixture, ts, "v1=deadbeef"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature should 401, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := postWebhook([]byte(`{"eventId":"bad"}`), ts, sign([]byte(`{"eventId":"bad"}`), ts)); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid payload should 422, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := postWebhook(fixture, ts, sign(fixture, ts)); rec.Code != http.StatusNotFound {
		t.Fatalf("unmapped vehicle should 404, got %d %s", rec.Code, rec.Body.String())
	}

	fm := loginCookie(t, app, fmEmail, password, "Fleet Manager")
	mapBody, _ := json.Marshal(map[string]any{"provider": "samsara", "provider_vehicle_id": device, "vehicle_reg": vehicle})
	mapReq := httptest.NewRequest(http.MethodPut, "/api/v1/eld/maps", bytes.NewReader(mapBody))
	mapReq.Header.Set("Content-Type", "application/json")
	mapReq.AddCookie(fm)
	mapRec := httptest.NewRecorder()
	app.ServeHTTP(mapRec, mapReq)
	if mapRec.Code != http.StatusOK {
		t.Fatalf("map samsara: %d %s", mapRec.Code, mapRec.Body.String())
	}

	first := postWebhook(fixture, ts, sign(fixture, ts))
	if first.Code != http.StatusCreated {
		t.Fatalf("first samsara event: %d %s", first.Code, first.Body.String())
	}
	dup := postWebhook(fixture, ts, sign(fixture, ts))
	if dup.Code != http.StatusOK || !bytes.Contains(dup.Body.Bytes(), []byte(`"duplicate":true`)) {
		t.Fatalf("duplicate: %d %s", dup.Code, dup.Body.String())
	}

	staleFixture := bytes.ReplaceAll(fixture, []byte("samsara-fixture-evt-1"), []byte("samsara-fixture-evt-stale"))
	staleFixture = bytes.ReplaceAll(staleFixture, []byte(nowStamp), []byte(time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339)))
	stale := postWebhook(staleFixture, ts, sign(staleFixture, ts))
	if stale.Code != http.StatusOK || !bytes.Contains(stale.Body.Bytes(), []byte(`"accepted":false`)) {
		t.Fatalf("stale: %d %s", stale.Code, stale.Body.String())
	}

	var origin string
	_ = db.QueryRow(ctx, `SELECT origin FROM vehicle_positions WHERE vehicle_reg = $1 ORDER BY recorded_at DESC LIMIT 1`, vehicle).Scan(&origin)
	if origin != "samsara" {
		t.Fatalf("expected samsara origin, got %s", origin)
	}
	var positions int
	_ = db.QueryRow(ctx, `SELECT COUNT(*) FROM vehicle_positions WHERE vehicle_reg = $1`, vehicle).Scan(&positions)
	if positions != 1 {
		t.Fatalf("stale event must not move the map backward, positions=%d", positions)
	}

	stats, err := os.ReadFile(filepath.Join(root, "backend-go", "testdata", "samsara-gps-stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	stats = bytes.ReplaceAll(stats, []byte("2026-12-28T06:05:00Z"), []byte(time.Now().UTC().Add(time.Second).Format(time.RFC3339)))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/eld/samsara/sync", nil)
	accepted, _, failures := app.ingestSamsaraStatsBody(req, stats)
	if accepted != 1 || len(failures) != 0 {
		t.Fatalf("stats fixture ingest accepted=%d failures=%v", accepted, failures)
	}
}

func TestDetentionAuditConcurrentApprovalAndFinanceExport(t *testing.T) {
	applyLaunchMigrations(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()
	password := "FinPass123!"
	hash, _ := auth.HashPassword(password)
	suffix := uuid.NewString()[:8]
	driverEmail := "fin-drv-" + suffix + "@transitops.com"
	fmEmail := "fin-fm-" + suffix + "@transitops.com"
	finEmail := "fin-an-" + suffix + "@transitops.com"
	license := "DL-FIN-" + suffix
	vehicle := "VH-FIN-" + suffix
	hubA := "FinHubA-" + suffix
	hubB := "FinHubB-" + suffix
	_, err := db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, driver_license, created_at, updated_at) VALUES
		($1,$2,$3,'Driver',true,$4,now(),now()),
		($5,$6,$3,'Fleet Manager',true,NULL,now(),now()),
		($7,$8,$3,'Financial Analyst',true,NULL,now(),now())`,
		uuid.NewString(), driverEmail, hash, license, uuid.NewString(), fmEmail, uuid.NewString(), finEmail)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO destinations (name, region) VALUES ($1,'West'), ($2,'West')`, hubA, hubB)
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'Fin','Semi',20000,1000,80000,'On Trip')`, vehicle)
	_, _ = db.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, status) VALUES ($1,'Fin Driver','Heavy','2030-01-01','5550001212','On Trip')`, license)
	var tripID int
	if err := db.QueryRow(ctx, `INSERT INTO trips (source_name, destination_name, vehicle_reg, driver_license, cargo_weight, planned_distance, revenue, status, start_odometer)
		VALUES ($1,$2,$3,$4,1000,100,1000,'Dispatched',1000) RETURNING id`, hubA, hubB, vehicle, license).Scan(&tripID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM detention_charges WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM trip_stop_events WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM invoice_payments WHERE invoice_id IN (SELECT id FROM invoices WHERE trip_id = $1)`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM invoice_lines WHERE invoice_id IN (SELECT id FROM invoices WHERE trip_id = $1)`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM invoices WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM trips WHERE id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM drivers WHERE license_number = $1`, license)
		_, _ = db.Exec(ctx, `DELETE FROM destinations WHERE name IN ($1,$2)`, hubA, hubB)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email IN ($1,$2,$3)`, driverEmail, fmEmail, finEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email IN ($1,$2,$3)`, driverEmail, fmEmail, finEmail)
	}()

	driver := loginCookie(t, app, driverEmail, password, "Driver")
	fm := loginCookie(t, app, fmEmail, password, "Fleet Manager")
	fin := loginCookie(t, app, finEmail, password, "Financial Analyst")
	postStop := func(cookie *http.Cookie, payload map[string]any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/stops", tripID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec
	}
	arrived := time.Now().UTC().Add(-4 * time.Hour)
	left := time.Now().UTC().Add(-30 * time.Minute)
	if rec := postStop(driver, map[string]any{"stop_name": hubB, "event_type": "arrival", "event_time": arrived.Format(time.RFC3339)}); rec.Code != http.StatusOK {
		t.Fatalf("arrival: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postStop(driver, map[string]any{"stop_name": hubB, "event_type": "departure", "event_time": left.Format(time.RFC3339)}); rec.Code != http.StatusOK {
		t.Fatalf("departure: %d %s", rec.Code, rec.Body.String())
	}
	corrected := left.Add(10 * time.Minute).Format(time.RFC3339)
	if rec := postStop(fm, map[string]any{"stop_name": hubB, "event_type": "departure", "event_time": corrected, "reason": "Yard clock offset"}); rec.Code != http.StatusOK {
		t.Fatalf("correction: %d %s", rec.Code, rec.Body.String())
	}
	var audits int
	_ = db.QueryRow(ctx, `SELECT COUNT(*) FROM audit_log WHERE entity = 'trip_stop_events' AND action = 'correct'`).Scan(&audits)
	if audits < 1 {
		t.Fatal("dispatcher correction must write an audit entry")
	}

	_, _ = db.Exec(ctx, `UPDATE trips SET status = 'Completed', final_odometer = 1100, completed_at = now() WHERE id = $1`, tripID)
	invoiceID := uuid.NewString()
	_, err = db.Exec(ctx, `INSERT INTO invoices (id, trip_id, status, currency, subtotal_minor, total_minor, invoice_number, issued_at) VALUES ($1,$2,'draft','USD',100000,100000,NULL,NULL)`, invoiceID, tripID)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO invoice_lines (id, invoice_id, description, quantity, unit_amount_minor, amount_minor) VALUES ($1,$2,'Freight',1,100000,100000)`, uuid.NewString(), invoiceID)

	driverApprove := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+invoiceID+"/detention", nil)
	driverApprove.AddCookie(driver)
	driverApproveRec := httptest.NewRecorder()
	app.ServeHTTP(driverApproveRec, driverApprove)
	if driverApproveRec.Code != http.StatusForbidden {
		t.Fatalf("driver cannot approve detention, got %d", driverApproveRec.Code)
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+invoiceID+"/detention", nil)
			req.AddCookie(fin)
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, req)
			codes[idx] = rec.Code
		}(i)
	}
	wg.Wait()
	if codes[0] != 200 || codes[1] != 200 {
		t.Fatalf("concurrent approval codes %v", codes)
	}
	var lines int
	_ = db.QueryRow(ctx, `SELECT COUNT(*) FROM invoice_lines WHERE invoice_id = $1 AND description = 'Detention'`, invoiceID).Scan(&lines)
	if lines != 1 {
		t.Fatalf("expected one detention line, got %d", lines)
	}

	_, _ = db.Exec(ctx, `UPDATE invoices SET status = 'issued', invoice_number = $2, issued_at = now() - interval '40 days' WHERE id = $1`, invoiceID, "INV-"+suffix)
	payID := uuid.NewString()
	_, _ = db.Exec(ctx, `INSERT INTO invoice_payments (id, invoice_id, amount_minor, reference, paid_on) VALUES ($1,$2,20000,'',CURRENT_DATE)`, payID, invoiceID)
	_, _ = db.Exec(ctx, `INSERT INTO invoice_payments (id, invoice_id, amount_minor, reference, paid_on) VALUES ($1,$2,10000,$3,CURRENT_DATE)`, uuid.NewString(), invoiceID, "=CMD")

	driverExport := httptest.NewRequest(http.MethodGet, "/api/v1/finance/exports/invoices.csv", nil)
	driverExport.AddCookie(driver)
	driverExportRec := httptest.NewRecorder()
	app.ServeHTTP(driverExportRec, driverExport)
	if driverExportRec.Code != http.StatusForbidden {
		t.Fatalf("driver export should be forbidden, got %d", driverExportRec.Code)
	}

	exportReq := httptest.NewRequest(http.MethodGet, "/api/v1/finance/exports/invoices.csv?status=issued", nil)
	exportReq.AddCookie(fin)
	exportRec := httptest.NewRecorder()
	app.ServeHTTP(exportRec, exportReq)
	if exportRec.Code != http.StatusOK {
		t.Fatalf("invoice export: %d %s", exportRec.Code, exportRec.Body.String())
	}
	if !strings.Contains(exportRec.Body.String(), invoiceID) {
		t.Fatalf("export missing invoice: %s", exportRec.Body.String())
	}
	var viewTotal int64
	_ = db.QueryRow(ctx, `SELECT COALESCE(SUM(total_minor),0) FROM finance_invoice_export WHERE invoice_id = $1`, invoiceID).Scan(&viewTotal)
	if viewTotal == 0 || !strings.Contains(exportRec.Body.String(), fmt.Sprintf("%d", viewTotal)) {
		t.Fatalf("export total %d not found in csv", viewTotal)
	}

	payExport := httptest.NewRequest(http.MethodGet, "/api/v1/finance/exports/payments.csv", nil)
	payExport.AddCookie(fin)
	payExportRec := httptest.NewRecorder()
	app.ServeHTTP(payExportRec, payExport)
	if payExportRec.Code != http.StatusOK {
		t.Fatalf("payment export: %d %s", payExportRec.Code, payExportRec.Body.String())
	}
	if !strings.Contains(payExportRec.Body.String(), "'=CMD") {
		t.Fatalf("formula injection was not sanitized: %s", payExportRec.Body.String())
	}

	recv := httptest.NewRequest(http.MethodGet, "/api/v1/finance/receivables", nil)
	recv.AddCookie(fin)
	recvRec := httptest.NewRecorder()
	app.ServeHTTP(recvRec, recv)
	if recvRec.Code != http.StatusOK {
		t.Fatalf("receivables: %d %s", recvRec.Code, recvRec.Body.String())
	}
	if !strings.Contains(recvRec.Body.String(), invoiceID) || !strings.Contains(recvRec.Body.String(), payID) {
		t.Fatalf("receivables missing outstanding or missing reference: %s", recvRec.Body.String())
	}

	var dbBalance int64
	_ = db.QueryRow(ctx, `SELECT balance_minor FROM finance_invoice_export WHERE invoice_id = $1`, invoiceID).Scan(&dbBalance)
	if dbBalance <= 0 {
		t.Fatalf("partial payment should leave a balance, got %d", dbBalance)
	}
}
