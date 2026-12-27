package app

import (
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
	if body.Provider != eldProvider || body.ProviderVehicleID == "" || body.VehicleReg == "" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "provider_vehicle_id and vehicle_reg are required for transit-eld.", nil)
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
	body.Provider = strings.TrimSpace(body.Provider)
	if body.Provider == "" {
		body.Provider = eldProvider
	}
	body.ProviderEventID = strings.TrimSpace(body.ProviderEventID)
	body.ProviderVehicleID = strings.TrimSpace(body.ProviderVehicleID)
	if body.Provider != eldProvider || body.ProviderEventID == "" || body.ProviderVehicleID == "" || body.RecordedAt.IsZero() {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "provider_event_id, provider_vehicle_id, and recorded_at are required.", nil)
		return
	}

	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(ctx)

	var existing string
	err = tx.QueryRow(ctx, `SELECT id FROM eld_events WHERE provider = $1 AND provider_event_id = $2`, body.Provider, body.ProviderEventID).Scan(&existing)
	if err == nil {
		httpx.WriteJSON(w, 200, map[string]any{"duplicate": true, "accepted": false, "id": existing})
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "ELD duplicate check failed.", nil)
		return
	}

	var vehicleReg string
	if err := tx.QueryRow(ctx, `SELECT vehicle_reg FROM eld_vehicle_maps WHERE provider = $1 AND provider_vehicle_id = $2`, body.Provider, body.ProviderVehicleID).Scan(&vehicleReg); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "No vehicle mapping for that ELD device.", nil)
		return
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
			AllowDevice: true,
			AllowAged:   true,
			FuelPct:     body.FuelPct,
		})
		if ingestErr != nil {
			if ingErr, ok := ingestErr.(*IngestError); ok {
				httpx.WriteError(w, r, 422, ingErr.Code, ingErr.Message, map[string]any{"field": ingErr.Field})
				return
			}
			httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to store the ELD position.", nil)
			return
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
		httpx.WriteError(w, r, 409, "DUPLICATE_ELD_EVENT", "That ELD event is already recorded.", nil)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to commit the ELD event.", nil)
		return
	}
	status := 201
	if !accepted {
		status = 200
	}
	httpx.WriteJSON(w, status, map[string]any{
		"id": id, "duplicate": false, "accepted": accepted, "vehicle_reg": vehicleReg, "ignore_reason": ignoreReason, "recorded_at": body.RecordedAt.UTC().Format(time.RFC3339),
	})
}
