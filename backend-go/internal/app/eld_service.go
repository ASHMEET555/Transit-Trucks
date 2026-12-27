package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/realtime"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const eldProvider = "transit-eld"
const samsaraProvider = "samsara"

type eldEventInput struct {
	Provider          string
	ProviderEventID   string
	ProviderVehicleID string
	Latitude          float64
	Longitude         float64
	HeadingDeg        float64
	SpeedKmh          float64
	RecordedAt        time.Time
	FuelPct           *float64
}

type eldIngestResult struct {
	ID           string
	Duplicate    bool
	Accepted     bool
	VehicleReg   string
	IgnoreReason string
	RecordedAt   time.Time
	HTTPStatus   int
	ErrorStatus  int
	ErrorCode    string
	ErrorMessage string
}

func allowedEldProvider(provider string) bool {
	return provider == eldProvider || provider == samsaraProvider
}

func (a *App) handleListEldMaps(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT provider, provider_vehicle_id, vehicle_reg FROM eld_vehicle_maps ORDER BY vehicle_reg`)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to list ELD vehicle maps.", nil)
		return
	}
	defer rows.Close()
	items := []map[string]string{}
	for rows.Next() {
		var provider, providerVehicleID, vehicleReg string
		if rows.Scan(&provider, &providerVehicleID, &vehicleReg) == nil {
			items = append(items, map[string]string{
				"provider": provider, "provider_vehicle_id": providerVehicleID, "vehicle_reg": vehicleReg,
			})
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items})
}

func (a *App) handlePutEldMap(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider          string `json:"provider"`
		ProviderVehicleID string `json:"provider_vehicle_id"`
		VehicleReg        string `json:"vehicle_reg"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	body.Provider = strings.TrimSpace(body.Provider)
	if body.Provider == "" {
		body.Provider = eldProvider
	}
	body.ProviderVehicleID = strings.TrimSpace(body.ProviderVehicleID)
	body.VehicleReg = strings.TrimSpace(body.VehicleReg)
	if !allowedEldProvider(body.Provider) || body.ProviderVehicleID == "" || body.VehicleReg == "" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "provider_vehicle_id and vehicle_reg are required for transit-eld or samsara.", nil)
		return
	}
	var exists bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM vehicles WHERE registration_number = $1)`, body.VehicleReg).Scan(&exists); err != nil || !exists {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Vehicle not found.", nil)
		return
	}
	_, err := a.db.Exec(r.Context(), `
		INSERT INTO eld_vehicle_maps (provider, provider_vehicle_id, vehicle_reg)
		VALUES ($1,$2,$3)
		ON CONFLICT (provider, provider_vehicle_id) DO UPDATE SET vehicle_reg = EXCLUDED.vehicle_reg`,
		body.Provider, body.ProviderVehicleID, body.VehicleReg)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to save the ELD vehicle map.", nil)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"provider": body.Provider, "provider_vehicle_id": body.ProviderVehicleID, "vehicle_reg": body.VehicleReg,
	})
}

func (a *App) handlePostEldEvent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider          string    `json:"provider"`
		ProviderEventID   string    `json:"provider_event_id"`
		ProviderVehicleID string    `json:"provider_vehicle_id"`
		Latitude          float64   `json:"latitude"`
		Longitude         float64   `json:"longitude"`
		HeadingDeg        float64   `json:"heading_deg"`
		SpeedKmh          float64   `json:"speed_kmh"`
		RecordedAt        time.Time `json:"recorded_at"`
		FuelPct           *float64  `json:"fuel_pct"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	result := a.ingestNormalizedEldEvent(r.Context(), eldEventInput{
		Provider: body.Provider, ProviderEventID: body.ProviderEventID, ProviderVehicleID: body.ProviderVehicleID,
		Latitude: body.Latitude, Longitude: body.Longitude, HeadingDeg: body.HeadingDeg, SpeedKmh: body.SpeedKmh,
		RecordedAt: body.RecordedAt, FuelPct: body.FuelPct,
	})
	a.writeEldResult(w, r, result)
}

func (a *App) writeEldResult(w http.ResponseWriter, r *http.Request, result eldIngestResult) {
	if result.ErrorStatus != 0 {
		httpx.WriteError(w, r, result.ErrorStatus, result.ErrorCode, result.ErrorMessage, nil)
		return
	}
	if result.Duplicate {
		httpx.WriteJSON(w, 200, map[string]any{"duplicate": true, "accepted": false, "id": result.ID})
		return
	}
	httpx.WriteJSON(w, result.HTTPStatus, map[string]any{
		"id": result.ID, "duplicate": false, "accepted": result.Accepted, "vehicle_reg": result.VehicleReg,
		"ignore_reason": result.IgnoreReason, "recorded_at": result.RecordedAt.UTC().Format(time.RFC3339),
	})
}

func (a *App) ingestNormalizedEldEvent(ctx context.Context, body eldEventInput) eldIngestResult {
	body.Provider = strings.TrimSpace(body.Provider)
	if body.Provider == "" {
		body.Provider = eldProvider
	}
	body.ProviderEventID = strings.TrimSpace(body.ProviderEventID)
	body.ProviderVehicleID = strings.TrimSpace(body.ProviderVehicleID)
	if !allowedEldProvider(body.Provider) || body.ProviderEventID == "" || body.ProviderVehicleID == "" || body.RecordedAt.IsZero() {
		return eldIngestResult{ErrorStatus: 422, ErrorCode: "VALIDATION_FAILED", ErrorMessage: "provider_event_id, provider_vehicle_id, and recorded_at are required."}
	}

	tx, err := a.db.Begin(ctx)
	if err != nil {
		return eldIngestResult{ErrorStatus: 500, ErrorCode: "INTERNAL_ERROR", ErrorMessage: "Transaction begin failed."}
	}
	defer tx.Rollback(ctx)

	var existing string
	err = tx.QueryRow(ctx, `SELECT id FROM eld_events WHERE provider = $1 AND provider_event_id = $2`, body.Provider, body.ProviderEventID).Scan(&existing)
	if err == nil {
		return eldIngestResult{ID: existing, Duplicate: true, HTTPStatus: 200}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, pgx.ErrNoRows) {
		return eldIngestResult{ErrorStatus: 500, ErrorCode: "INTERNAL_ERROR", ErrorMessage: "ELD duplicate check failed."}
	}

	var vehicleReg string
	if err := tx.QueryRow(ctx, `SELECT vehicle_reg FROM eld_vehicle_maps WHERE provider = $1 AND provider_vehicle_id = $2`, body.Provider, body.ProviderVehicleID).Scan(&vehicleReg); err != nil {
		a.recordEldProviderError(ctx, body.Provider, "unmapped", "No vehicle mapping for ELD device "+body.ProviderVehicleID+". Map the Samsara or transit-eld vehicle ID in Settings.")
		return eldIngestResult{ErrorStatus: 404, ErrorCode: "NOT_FOUND", ErrorMessage: "No vehicle mapping for that ELD device."}
	}

	accepted := true
	ignoreReason := ""
	var latest time.Time
	if err := tx.QueryRow(ctx, `SELECT recorded_at FROM vehicle_positions WHERE vehicle_reg = $1 ORDER BY recorded_at DESC LIMIT 1`, vehicleReg).Scan(&latest); err == nil && !body.RecordedAt.After(latest) {
		accepted = false
		ignoreReason = "stale"
	}

	if accepted {
		duplicate, ingestErr := IngestPosition(ctx, tx, PositionInput{
			VehicleReg:  vehicleReg,
			Latitude:    body.Latitude,
			Longitude:   body.Longitude,
			HeadingDeg:  body.HeadingDeg,
			SpeedKmh:    body.SpeedKmh,
			RecordedAt:  body.RecordedAt.UTC(),
			Source:      "device",
			Origin:      body.Provider,
			AllowDevice: true,
			AllowAged:   true,
			FuelPct:     body.FuelPct,
		})
		if ingestErr != nil {
			if ingErr, ok := ingestErr.(*IngestError); ok {
				a.recordEldProviderError(ctx, body.Provider, "invalid", ingErr.Message)
				return eldIngestResult{ErrorStatus: 422, ErrorCode: ingErr.Code, ErrorMessage: ingErr.Message}
			}
			return eldIngestResult{ErrorStatus: 500, ErrorCode: "INTERNAL_ERROR", ErrorMessage: "Failed to store the ELD position."}
		}
		if duplicate {
			accepted = false
			ignoreReason = "duplicate_position"
		} else {
			_ = realtime.PublishTx(ctx, tx, realtime.EventVehiclePosition, map[string]any{"vehicle_reg": vehicleReg})
		}
	}

	id := uuid.NewString()
	if _, err := tx.Exec(ctx, `
		INSERT INTO eld_events (id, provider, provider_event_id, provider_vehicle_id, vehicle_reg, recorded_at, latitude, longitude, heading_deg, speed_kmh, fuel_pct, accepted, ignore_reason)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		id, body.Provider, body.ProviderEventID, body.ProviderVehicleID, vehicleReg, body.RecordedAt.UTC(),
		body.Latitude, body.Longitude, body.HeadingDeg, body.SpeedKmh, body.FuelPct, accepted, ignoreReason); err != nil {
		return eldIngestResult{ErrorStatus: 409, ErrorCode: "DUPLICATE_ELD_EVENT", ErrorMessage: "That ELD event is already recorded."}
	}
	if err := tx.Commit(ctx); err != nil {
		return eldIngestResult{ErrorStatus: 500, ErrorCode: "INTERNAL_ERROR", ErrorMessage: "Failed to commit the ELD event."}
	}
	if accepted {
		a.recordEldProviderSuccess(ctx, body.Provider, body.ProviderEventID, vehicleReg)
	}
	status := 201
	if !accepted {
		status = 200
	}
	return eldIngestResult{ID: id, Accepted: accepted, VehicleReg: vehicleReg, IgnoreReason: ignoreReason, RecordedAt: body.RecordedAt.UTC(), HTTPStatus: status}
}

func (a *App) recordEldProviderSuccess(ctx context.Context, provider, eventID, vehicleReg string) {
	_, _ = a.db.Exec(ctx, `INSERT INTO eld_provider_status (provider, last_success_at, last_success_event_id, last_success_vehicle_reg, last_error, last_error_kind)
		VALUES ($1, now(), $2, $3, '', '')
		ON CONFLICT (provider) DO UPDATE SET last_success_at = now(), last_success_event_id = EXCLUDED.last_success_event_id,
			last_success_vehicle_reg = EXCLUDED.last_success_vehicle_reg, last_error = '', last_error_kind = ''`,
		provider, eventID, vehicleReg)
}

func (a *App) recordEldProviderError(ctx context.Context, provider, kind, message string) {
	_, _ = a.db.Exec(ctx, `INSERT INTO eld_provider_status (provider, last_error, last_error_kind, last_error_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (provider) DO UPDATE SET last_error = EXCLUDED.last_error, last_error_kind = EXCLUDED.last_error_kind, last_error_at = now()`,
		provider, message, kind)
}

func (a *App) handleEldStatus(w http.ResponseWriter, r *http.Request) {
	tokenConfigured := samsaraAPIToken() != ""
	secretConfigured := samsaraWebhookSecret() != ""
	maps := 0
	_ = a.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM eld_vehicle_maps WHERE provider = $1`, samsaraProvider).Scan(&maps)
	unmappedHint := ""
	if maps == 0 {
		unmappedHint = "Map each Samsara vehicle ID to a fleet registration before syncing GPS."
	}
	status := map[string]any{
		"provider":                  samsaraProvider,
		"api_token_configured":      tokenConfigured,
		"webhook_secret_configured": secretConfigured,
		"mapped_vehicles":           maps,
		"mapping_hint":              unmappedHint,
		"live_verification":         "blocked",
	}
	if tokenConfigured {
		status["live_verification"] = "credentials_present"
	} else {
		status["live_verification_detail"] = "SAMSARA_API_TOKEN is not set. Adapter and fixture tests still run locally."
	}
	var lastSuccess *time.Time
	var lastErrorAt *time.Time
	var eventID, vehicleReg, lastError, lastKind string
	_ = a.db.QueryRow(r.Context(), `SELECT last_success_at, last_success_event_id, last_success_vehicle_reg, last_error, last_error_kind, last_error_at
		FROM eld_provider_status WHERE provider = $1`, samsaraProvider).
		Scan(&lastSuccess, &eventID, &vehicleReg, &lastError, &lastKind, &lastErrorAt)
	if lastSuccess != nil {
		status["last_success_at"] = lastSuccess.UTC().Format(time.RFC3339)
		status["last_success_event_id"] = eventID
		status["last_success_vehicle_reg"] = vehicleReg
	}
	if lastError != "" {
		status["last_error"] = lastError
		status["last_error_kind"] = lastKind
		if lastErrorAt != nil {
			status["last_error_at"] = lastErrorAt.UTC().Format(time.RFC3339)
		}
	}
	if !tokenConfigured && lastError == "" {
		status["last_error"] = "Samsara API token is missing. Set SAMSARA_API_TOKEN on the API host to pull the GPS feed."
		status["last_error_kind"] = "auth"
	}
	httpx.WriteJSON(w, 200, status)
}
