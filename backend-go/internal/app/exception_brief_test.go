package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/google/uuid"
)

func TestBuildExceptionBrief_MissingAndStalePositions(t *testing.T) {
	missing := liveVehicle{
		VehicleReg:  "VH-MISS",
		TripID:      11,
		Origin:      namedRef{Name: "Hub A"},
		Destination: namedRef{Name: "Hub B"},
		Freshness:   "no_position",
		Status:      "no_signal",
		Alerts:      []string{},
	}
	brief := buildExceptionBrief(missing)
	if !brief.StaleData || brief.Uncertainty != "high" {
		t.Fatalf("missing position should be stale/high uncertainty: %+v", brief)
	}
	if brief.RecordedAt != nil {
		t.Fatal("missing position must not invent a timestamp")
	}
	if !strings.Contains(strings.ToLower(brief.ProposedNextAction), "telemetry") {
		t.Fatalf("expected telemetry confirmation, got %q", brief.ProposedNextAction)
	}

	ts := time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339)
	age := int64(600)
	stale := missing
	stale.Freshness = "stale"
	stale.RecordedAt = &ts
	stale.AgeSeconds = &age
	staleBrief := buildExceptionBrief(stale)
	if !staleBrief.StaleData {
		t.Fatal("stale freshness must flag stale_data")
	}
	if issues := validateExceptionDraft(staleBrief, "Truck is on time. ETA is 14:00."); len(issues) == 0 {
		t.Fatal("expected inaccurate stale draft to be flagged")
	}
}

func TestBuildExceptionBrief_LowFuelEvidenceAndDraftCheck(t *testing.T) {
	fuel := 12.0
	ts := time.Now().UTC().Format(time.RFC3339)
	age := int64(8)
	lv := liveVehicle{
		VehicleReg:  "VH-1002",
		TripID:      22,
		Origin:      namedRef{Name: "Seattle Terminal"},
		Destination: namedRef{Name: "Portland Logistics Hub"},
		Freshness:   "fresh",
		Status:      "on_route",
		Alerts:      []string{"low_fuel"},
		FuelPct:     &fuel,
		RecordedAt:  &ts,
		AgeSeconds:  &age,
	}
	brief := buildExceptionBrief(lv)
	if brief.StaleData {
		t.Fatal("fresh low-fuel report should not be marked stale")
	}
	if !hasEvidenceValue(brief, "low_fuel") {
		t.Fatalf("expected low_fuel evidence: %+v", brief.Evidence)
	}
	if !strings.Contains(brief.ProposedNextAction, "fuel stop") {
		t.Fatalf("unexpected next action %q", brief.ProposedNextAction)
	}
	if issues := validateExceptionDraft(brief, "Truck reports low fuel. Confirm the next fuel stop."); len(issues) != 0 {
		t.Fatalf("accurate draft flagged: %v", issues)
	}

	okFuel := 80.0
	healthy := lv
	healthy.Alerts = []string{}
	healthy.FuelPct = &okFuel
	healthyBrief := buildExceptionBrief(healthy)
	if issues := validateExceptionDraft(healthyBrief, "Driver reports low fuel near the hub."); len(issues) == 0 {
		t.Fatal("expected inaccurate low-fuel draft to be flagged")
	}
}

func TestExceptionBriefAPI_StaleMissingApprovalAndRoles(t *testing.T) {
	applyMigration000006Up(t)
	pool := getTestDB(t)
	defer pool.Close()
	app := setupTestApp(t, pool, true)
	ctx := context.Background()
	t.Setenv("SIM_ENABLED", "1")
	if _, err := pool.Exec(ctx, `ALTER TABLE vehicle_positions ADD COLUMN IF NOT EXISTS fuel_pct DOUBLE PRECISION NULL`); err != nil {
		t.Fatal(err)
	}

	suffix := uuid.NewString()[:6]
	reg := fmt.Sprintf("VH-EX-%s", suffix)
	lic := fmt.Sprintf("DL-EX-%s", suffix)
	hubA := "New York Central Hub"
	hubB := "Chicago Logistics Hub"
	if _, err := pool.Exec(ctx, `INSERT INTO destinations (name, region, latitude, longitude) VALUES
		($1, 'Northeast', 40.7128, -74.0060),
		($2, 'Midwest', 41.8781, -87.6298)
		ON CONFLICT (name) DO UPDATE SET latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude`, hubA, hubB); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status, is_active)
		VALUES ($1, 'M', 'Van', 2000, 1000, 1000, 'On Trip', true)`, reg); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, safety_score, status, is_active)
		VALUES ($1, 'Exception Driver', 'Van', '2028-12-31', '555-0100', 90, 'On Trip', true)`, lic); err != nil {
		t.Fatal(err)
	}
	var tripID int64
	if err := pool.QueryRow(ctx, `INSERT INTO trips (source_name, destination_name, vehicle_reg, driver_license, cargo_weight, planned_distance, revenue, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,500,120,0,'Dispatched', now() - interval '20 minutes', now() - interval '20 minutes') RETURNING id`, hubA, hubB, reg, lic).Scan(&tripID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM vehicle_positions WHERE vehicle_reg = $1`, reg)
		_, _ = pool.Exec(ctx, `DELETE FROM trips WHERE id = $1`, tripID)
		_, _ = pool.Exec(ctx, `DELETE FROM drivers WHERE license_number = $1`, lic)
		_, _ = pool.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, reg)
	}()

	fm := createTestUserAndLogin(t, app, fmt.Sprintf("fm-ex-%s@transitops.com", suffix), rbac.RoleFleetManager)
	driverEmail := fmt.Sprintf("drv-ex-%s@transitops.com", suffix)
	driver := createTestUserAndLogin(t, app, driverEmail, rbac.RoleDriver)
	if _, err := pool.Exec(ctx, `UPDATE users SET driver_license = $1 WHERE email = $2`, lic, driverEmail); err != nil {
		t.Fatal(err)
	}

	getBrief := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/live/vehicles/"+reg+"/exception-brief", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec
	}

	missingRec := getBrief(fm)
	if missingRec.Code != http.StatusOK {
		t.Fatalf("missing-position brief: %d %s", missingRec.Code, missingRec.Body.String())
	}
	var missingBrief exceptionBrief
	if err := json.Unmarshal(missingRec.Body.Bytes(), &missingBrief); err != nil {
		t.Fatal(err)
	}
	if !missingBrief.StaleData || missingBrief.Freshness != "no_position" {
		t.Fatalf("expected missing GPS brief, got %+v", missingBrief)
	}

	staleAt := time.Now().UTC().Add(-12 * time.Minute)
	if _, err := pool.Exec(ctx, `INSERT INTO vehicle_positions (vehicle_reg, latitude, longitude, heading_deg, speed_kmh, recorded_at, source, fuel_pct)
		VALUES ($1, 40.7, -74.0, 90, 40, $2, 'simulator', 12)`, reg, staleAt); err != nil {
		t.Fatal(err)
	}
	staleRec := getBrief(fm)
	var staleBrief exceptionBrief
	_ = json.Unmarshal(staleRec.Body.Bytes(), &staleBrief)
	if staleRec.Code != http.StatusOK || !staleBrief.StaleData {
		t.Fatalf("expected stale brief, got %d %+v", staleRec.Code, staleBrief)
	}

	freshAt := time.Now().UTC()
	if _, err := pool.Exec(ctx, `INSERT INTO vehicle_positions (vehicle_reg, latitude, longitude, heading_deg, speed_kmh, recorded_at, source, fuel_pct)
		VALUES ($1, 40.71, -74.01, 90, 42, $2, 'simulator', 12)`, reg, freshAt); err != nil {
		t.Fatal(err)
	}
	freshRec := getBrief(driver)
	if freshRec.Code != http.StatusOK {
		t.Fatalf("driver scoped brief: %d %s", freshRec.Code, freshRec.Body.String())
	}
	var freshBrief exceptionBrief
	_ = json.Unmarshal(freshRec.Body.Bytes(), &freshBrief)
	if freshBrief.StaleData || !hasEvidenceValue(freshBrief, "low_fuel") {
		t.Fatalf("expected fresh low-fuel evidence, got %+v", freshBrief)
	}

	unapproved, _ := json.Marshal(map[string]any{"action": "send_message", "approved": false})
	denyReq := httptest.NewRequest(http.MethodPost, "/api/v1/live/vehicles/"+reg+"/exception-actions", bytes.NewReader(unapproved))
	denyReq.Header.Set("Content-Type", "application/json")
	denyReq.AddCookie(fm)
	denyRec := httptest.NewRecorder()
	app.ServeHTTP(denyRec, denyReq)
	if denyRec.Code != http.StatusConflict {
		t.Fatalf("unapproved action should be 409, got %d %s", denyRec.Code, denyRec.Body.String())
	}

	approved, _ := json.Marshal(map[string]any{"action": "reroute", "approved": true})
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/live/vehicles/"+reg+"/exception-actions", bytes.NewReader(approved))
	okReq.Header.Set("Content-Type", "application/json")
	okReq.AddCookie(fm)
	okRec := httptest.NewRecorder()
	app.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("approved action: %d %s", okRec.Code, okRec.Body.String())
	}
	var actionResp map[string]any
	_ = json.Unmarshal(okRec.Body.Bytes(), &actionResp)
	if executed, _ := actionResp["executed"].(bool); executed {
		t.Fatal("prototype must not execute reroute")
	}

	driverAction := httptest.NewRequest(http.MethodPost, "/api/v1/live/vehicles/"+reg+"/exception-actions", bytes.NewReader(approved))
	driverAction.Header.Set("Content-Type", "application/json")
	driverAction.AddCookie(driver)
	driverRec := httptest.NewRecorder()
	app.ServeHTTP(driverRec, driverAction)
	if driverRec.Code != http.StatusForbidden {
		t.Fatalf("driver must not approve gated actions, got %d", driverRec.Code)
	}
}
