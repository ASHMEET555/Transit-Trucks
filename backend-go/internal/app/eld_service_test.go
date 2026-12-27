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

func TestEldIngestMappingDedupeAndStale(t *testing.T) {
	applyLaunchMigrations(t)
	applyMigration000006Up(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()
	password := "EldPass123!"
	hash, _ := auth.HashPassword(password)
	suffix := uuid.NewString()[:8]
	fmEmail := "eld-fm-" + suffix + "@transitops.com"
	driverEmail := "eld-drv-" + suffix + "@transitops.com"
	license := "DL-ELD-" + suffix
	vehicle := "VH-ELD-" + suffix
	device := "ELD-" + suffix

	_, err := db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, driver_license, created_at, updated_at) VALUES
		($1,$2,$3,'Fleet Manager',true,NULL,now(),now()),
		($4,$5,$3,'Driver',true,$6,now(),now())`,
		uuid.NewString(), fmEmail, hash, uuid.NewString(), driverEmail, license)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'ELD','Semi',20000,1000,80000,'Available')`, vehicle)
	_, _ = db.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, status) VALUES ($1,'ELD Driver','Heavy','2030-01-01','5550005555','Available')`, license)
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM eld_events WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM eld_vehicle_maps WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM vehicle_positions WHERE vehicle_reg = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM drivers WHERE license_number = $1`, license)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email IN ($1,$2)`, fmEmail, driverEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email IN ($1,$2)`, fmEmail, driverEmail)
	}()

	fm := loginCookie(t, app, fmEmail, password, "Fleet Manager")
	driver := loginCookie(t, app, driverEmail, password, "Driver")

	post := func(cookie *http.Cookie, path string, payload map[string]any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec
	}

	event := map[string]any{
		"provider": "transit-eld", "provider_event_id": "evt-" + suffix, "provider_vehicle_id": device,
		"latitude": 39.53, "longitude": -119.81, "heading_deg": 90, "speed_kmh": 55,
		"recorded_at": time.Now().UTC().Format(time.RFC3339),
	}
	if rec := post(driver, "/api/v1/eld/events", event); rec.Code != http.StatusForbidden {
		t.Fatalf("driver should be denied, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(fm, "/api/v1/eld/events", event); rec.Code != http.StatusNotFound {
		t.Fatalf("unmapped device should 404, got %d %s", rec.Code, rec.Body.String())
	}

	mapBody, _ := json.Marshal(map[string]any{"provider": "transit-eld", "provider_vehicle_id": device, "vehicle_reg": vehicle})
	mapReq := httptest.NewRequest(http.MethodPut, "/api/v1/eld/maps", bytes.NewReader(mapBody))
	mapReq.Header.Set("Content-Type", "application/json")
	mapReq.AddCookie(fm)
	mapRec := httptest.NewRecorder()
	app.ServeHTTP(mapRec, mapReq)
	if mapRec.Code != http.StatusOK {
		t.Fatalf("map: %d %s", mapRec.Code, mapRec.Body.String())
	}

	first := post(fm, "/api/v1/eld/events", event)
	if first.Code != http.StatusCreated {
		t.Fatalf("first event: %d %s", first.Code, first.Body.String())
	}
	dup := post(fm, "/api/v1/eld/events", event)
	if dup.Code != http.StatusOK || !bytes.Contains(dup.Body.Bytes(), []byte(`"duplicate":true`)) {
		t.Fatalf("duplicate event: %d %s", dup.Code, dup.Body.String())
	}

	stale := map[string]any{}
	for k, v := range event {
		stale[k] = v
	}
	stale["provider_event_id"] = "evt-stale-" + suffix
	stale["recorded_at"] = time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339)
	staleRec := post(fm, "/api/v1/eld/events", stale)
	if staleRec.Code != http.StatusOK || !bytes.Contains(staleRec.Body.Bytes(), []byte(`"accepted":false`)) {
		t.Fatalf("stale event: %d %s", staleRec.Code, staleRec.Body.String())
	}

	var positions int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM vehicle_positions WHERE vehicle_reg = $1 AND source = 'device'`, vehicle).Scan(&positions); err != nil {
		t.Fatal(err)
	}
	if positions != 1 {
		t.Fatalf("expected one accepted device position, got %d", positions)
	}
	_ = fmt.Sprintf("%s", vehicle)
}
