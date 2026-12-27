package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/google/uuid"
)

func TestTripStopEventsDetentionAndPermissions(t *testing.T) {
	applyLaunchMigrations(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()
	password := "StopEventPass123!"
	hash, _ := auth.HashPassword(password)
	suffix := uuid.NewString()[:8]
	driverEmail := "stop-drv-" + suffix + "@transitops.com"
	otherEmail := "stop-oth-" + suffix + "@transitops.com"
	fmEmail := "stop-fm-" + suffix + "@transitops.com"
	finEmail := "stop-fin-" + suffix + "@transitops.com"
	license := "DL-ST-" + suffix
	otherLicense := "DL-SO-" + suffix
	vehicle := "VH-ST-" + suffix
	hubA := "StopHubA-" + suffix
	hubB := "StopHubB-" + suffix

	_, err := db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, driver_license, created_at, updated_at) VALUES
		($1,$2,$3,'Driver',true,$4,now(),now()),
		($5,$6,$3,'Driver',true,$7,now(),now()),
		($8,$9,$3,'Fleet Manager',true,NULL,now(),now()),
		($10,$11,$3,'Financial Analyst',true,NULL,now(),now())`,
		uuid.NewString(), driverEmail, hash, license,
		uuid.NewString(), otherEmail, otherLicense,
		uuid.NewString(), fmEmail,
		uuid.NewString(), finEmail)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO destinations (name, region) VALUES ($1,'West'), ($2,'West')`, hubA, hubB)
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'Stop','Semi',20000,1000,80000,'On Trip')`, vehicle)
	_, _ = db.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, status) VALUES ($1,'Stop Driver','Heavy','2030-01-01','5550003333','On Trip'), ($2,'Other Stop','Heavy','2030-01-01','5550004444','Available')`, license, otherLicense)
	var tripID int
	if err := db.QueryRow(ctx, `INSERT INTO trips (source_name, destination_name, vehicle_reg, driver_license, cargo_weight, planned_distance, revenue, status, start_odometer)
		VALUES ($1,$2,$3,$4,1000,100,1000,'Dispatched',1000) RETURNING id`, hubA, hubB, vehicle, license).Scan(&tripID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM detention_charges WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM trip_stop_events WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM invoice_lines WHERE invoice_id IN (SELECT id FROM invoices WHERE trip_id = $1)`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM invoices WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM trips WHERE id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM drivers WHERE license_number IN ($1,$2)`, license, otherLicense)
		_, _ = db.Exec(ctx, `DELETE FROM destinations WHERE name IN ($1,$2)`, hubA, hubB)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email IN ($1,$2,$3,$4)`, driverEmail, otherEmail, fmEmail, finEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email IN ($1,$2,$3,$4)`, driverEmail, otherEmail, fmEmail, finEmail)
	}()

	driverCookie := loginCookie(t, app, driverEmail, password, "Driver")
	otherCookie := loginCookie(t, app, otherEmail, password, "Driver")
	fmCookie := loginCookie(t, app, fmEmail, password, "Fleet Manager")
	finCookie := loginCookie(t, app, finEmail, password, "Financial Analyst")

	postStop := func(cookie *http.Cookie, payload map[string]any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/stops", tripID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec
	}

	if rec := postStop(otherCookie, map[string]any{"stop_name": hubA, "event_type": "arrival"}); rec.Code != http.StatusForbidden {
		t.Fatalf("other driver should be denied, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := postStop(driverCookie, map[string]any{"stop_name": hubA, "event_type": "departure"}); rec.Code != http.StatusConflict {
		t.Fatalf("departure before arrival should fail, got %d %s", rec.Code, rec.Body.String())
	}
	arrived := time.Now().UTC().Add(-3 * time.Hour).Format(time.RFC3339)
	left := time.Now().UTC().Format(time.RFC3339)
	if rec := postStop(driverCookie, map[string]any{"stop_name": hubB, "event_type": "arrival", "event_time": arrived}); rec.Code != http.StatusOK {
		t.Fatalf("arrival: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postStop(driverCookie, map[string]any{"stop_name": hubB, "event_type": "arrival"}); rec.Code != http.StatusConflict {
		t.Fatalf("repeat arrival should fail, got %d", rec.Code)
	}
	if rec := postStop(fmCookie, map[string]any{"stop_name": hubB, "event_type": "departure", "event_time": left}); rec.Code != http.StatusOK {
		t.Fatalf("dispatcher first departure: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postStop(fmCookie, map[string]any{"stop_name": hubB, "event_type": "departure", "event_time": left}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("dispatcher correction needs a reason, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := postStop(fmCookie, map[string]any{"stop_name": hubB, "event_type": "departure", "event_time": left, "reason": "Clock drift at the dock"}); rec.Code != http.StatusOK {
		t.Fatalf("dispatcher correction: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postStop(driverCookie, map[string]any{"stop_name": hubB, "event_type": "departure", "event_time": left}); rec.Code != http.StatusConflict {
		t.Fatalf("repeat departure should fail, got %d", rec.Code)
	}

	_, _ = db.Exec(ctx, `UPDATE trips SET status = 'Completed', final_odometer = 1100, completed_at = now() WHERE id = $1`, tripID)
	invoiceID := uuid.NewString()
	_, err = db.Exec(ctx, `INSERT INTO invoices (id, trip_id, status, currency, subtotal_minor, total_minor) VALUES ($1,$2,'draft','USD',100000,100000)`, invoiceID, tripID)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO invoice_lines (id, invoice_id, description, quantity, unit_amount_minor, amount_minor) VALUES ($1,$2,'Freight',1,100000,100000)`, uuid.NewString(), invoiceID)

	approve := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+invoiceID+"/detention", nil)
	approve.AddCookie(finCookie)
	approveRec := httptest.NewRecorder()
	app.ServeHTTP(approveRec, approve)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("approve detention: %d %s", approveRec.Code, approveRec.Body.String())
	}
	replay := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+invoiceID+"/detention", nil)
	replay.AddCookie(finCookie)
	replayRec := httptest.NewRecorder()
	app.ServeHTTP(replayRec, replay)
	if replayRec.Code != http.StatusOK {
		t.Fatalf("replay detention: %d %s", replayRec.Code, replayRec.Body.String())
	}
	var lines int
	_ = db.QueryRow(ctx, `SELECT COUNT(*) FROM invoice_lines WHERE invoice_id = $1 AND description = 'Detention'`, invoiceID).Scan(&lines)
	if lines != 1 {
		t.Fatalf("expected one detention line, got %d", lines)
	}
}
