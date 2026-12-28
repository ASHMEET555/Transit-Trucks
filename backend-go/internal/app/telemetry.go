package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/realtime"
)

// simEnabled reports whether simulator-source ingest is accepted.
func simEnabled() bool {
	return os.Getenv("SIM_ENABLED") == "1"
}

type positionRequest struct {
	VehicleReg     string    `json:"vehicle_reg"`
	Latitude       float64   `json:"latitude"`
	Longitude      float64   `json:"longitude"`
	HeadingDeg     float64   `json:"heading_deg"`
	SpeedKmh       float64   `json:"speed_kmh"`
	RecordedAt     time.Time `json:"recorded_at"`
	Source         string    `json:"source"`
	FuelPct        *float64  `json:"fuel_pct,omitempty"`
	OdometerKm     *float64  `json:"odometer_km,omitempty"`
	ReeferTempC    *float64  `json:"reefer_temp_c,omitempty"`
	DrivingMinutes *int      `json:"driving_minutes,omitempty"`
}

func (a *App) handlePostPosition(w http.ResponseWriter, r *http.Request) {
	var req positionRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	if req.VehicleReg == "" {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "vehicle_reg is required", map[string]any{"field": "vehicle_reg"})
		return
	}
	if req.Source == "" {
		req.Source = "manual"
	}
	if req.Source == "device" {
		httpx.WriteError(w, r, http.StatusForbidden, "DEVICE_INGEST_NOT_ENABLED", "device ingest is not enabled", nil)
		return
	}
	if req.Source == "simulator" && !simEnabled() {
		httpx.WriteError(w, r, http.StatusForbidden, "SIMULATOR_DISABLED", "simulator ingest is disabled (SIM_ENABLED!=1)", nil)
		return
	}

	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(ctx)

	var vehicleExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vehicles WHERE registration_number = $1)`,
		req.VehicleReg).Scan(&vehicleExists); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Vehicle lookup failed.", nil)
		return
	}
	if !vehicleExists {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Vehicle not found", nil)
		return
	}

	duplicate, err := IngestPosition(ctx, tx, PositionInput{
		VehicleReg:     req.VehicleReg,
		Latitude:       req.Latitude,
		Longitude:      req.Longitude,
		HeadingDeg:     req.HeadingDeg,
		SpeedKmh:       req.SpeedKmh,
		RecordedAt:     req.RecordedAt,
		Source:         req.Source,
		Origin:         req.Source,
		FuelPct:        req.FuelPct,
		OdometerKm:     req.OdometerKm,
		ReeferTempC:    req.ReeferTempC,
		DrivingMinutes: req.DrivingMinutes,
	})
	if err != nil {
		var ingErr *IngestError
		if errors.As(err, &ingErr) {
			if ingErr.Code == "DEVICE_INGEST_NOT_ENABLED" {
				httpx.WriteError(w, r, http.StatusForbidden, ingErr.Code, ingErr.Message, map[string]any{"field": ingErr.Field})
				return
			}
			httpx.WriteError(w, r, http.StatusUnprocessableEntity, ingErr.Code, ingErr.Message, map[string]any{"field": ingErr.Field})
			return
		}
		status, code, msg := httpx.MapDBError(err, a.log)
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}

	_ = realtime.PublishTx(ctx, tx, realtime.EventVehiclePosition, map[string]any{
		"vehicle_reg": req.VehicleReg,
	})

	if err := tx.Commit(ctx); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to commit transaction", nil)
		return
	}

	if duplicate {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"duplicate": true})
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"duplicate": false})
}

// liveVehicle is one row of the live fleet board.
type liveVehicle struct {
	VehicleReg     string   `json:"vehicle_reg"`
	TripID         int64    `json:"trip_id"`
	Origin         namedRef `json:"origin"`
	Destination    namedRef `json:"destination"`
	Latitude       *float64 `json:"latitude"`
	Longitude      *float64 `json:"longitude"`
	HeadingDeg     *float64 `json:"heading_deg"`
	SpeedKmh       *float64 `json:"speed_kmh"`
	RecordedAt     *string  `json:"recorded_at"`
	AgeSeconds     *int64   `json:"age_seconds"`
	Source         *string  `json:"source"`
	PositionOrigin *string  `json:"position_origin,omitempty"`
	ProgressM      *float64 `json:"progress_m"`
	RouteLengthM   *float64 `json:"route_length_m"`
	ProgressPct    *float64 `json:"progress_pct"`
	RoutePolyline  *string  `json:"route_polyline"`
	RouteProvider  *string  `json:"route_provider"`
	Status         string   `json:"status"`    // on_route, at_stop, delayed, off_route, breakdown, no_signal
	Freshness      string   `json:"freshness"` // fresh, stale, old, no_position
	Alerts         []string `json:"alerts"`
	Reason         *string  `json:"reason,omitempty"`
	DriverName     *string  `json:"driver_name,omitempty"`
	DriverLicense  *string  `json:"driver_license,omitempty"`
	CargoWeight    float64  `json:"cargo_weight"`
	CargoType      string   `json:"cargo_type"`
	ETA            *string  `json:"eta"`
	MilesRemaining *float64 `json:"miles_remaining"`
	DelayMinutes   int      `json:"delay_minutes"`
	FuelPct        *float64 `json:"fuel_pct,omitempty"`
	ReeferTempC    *float64 `json:"reefer_temp_c,omitempty"`
	DrivingMinutes *int     `json:"driving_minutes,omitempty"`
}

type namedRef struct {
	Name      string   `json:"name"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

func strptr(s string) *string { return &s }

func (a *App) handleLiveVehicles(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	if user == nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.", nil)
		return
	}

	items, err := a.collectLiveVehicles(r.Context(), user, "")
	if err != nil {
		a.log.Error("could not fetch live fleet", "error", err)
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch live vehicles", nil)
		return
	}

	body, _ := json.Marshal(map[string]any{"items": items})
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (a *App) collectLiveVehicles(ctx context.Context, user *auth.SessionUser, vehicleReg string) ([]liveVehicle, error) {
	if user == nil {
		return []liveVehicle{}, nil
	}
	query := `
		SELECT t.id, t.source_name, t.destination_name, t.vehicle_reg,
			d1.latitude, d1.longitude, d2.latitude, d2.longitude,
			p.latitude, p.longitude, p.heading_deg, p.speed_kmh, p.recorded_at, p.source, p.origin,
			p.fuel_pct, p.odometer_km, p.reefer_temp_c, p.driving_minutes,
			COALESCE(t.cargo_weight, 0), COALESCE(t.planned_distance, 0),
			COALESCE(v.type, 'Semi'), COALESCE(v.status, 'On Trip'),
			dr.name, dr.license_number, g.polyline6, g.provider, g.duration_s, t.updated_at
		FROM trips t
		LEFT JOIN destinations d1 ON d1.name = t.source_name
		LEFT JOIN destinations d2 ON d2.name = t.destination_name
		LEFT JOIN vehicles v ON v.registration_number = t.vehicle_reg
		LEFT JOIN drivers dr ON dr.license_number = t.driver_license
		LEFT JOIN route_geometries g ON g.origin_id = t.source_name AND g.destination_id = t.destination_name
		LEFT JOIN LATERAL (
			SELECT latitude, longitude, heading_deg, speed_kmh, recorded_at, source, origin,
				fuel_pct, odometer_km, reefer_temp_c, driving_minutes
			FROM vehicle_positions
			WHERE vehicle_reg = t.vehicle_reg AND recorded_at >= t.updated_at
			ORDER BY recorded_at DESC, id DESC
			LIMIT 1
		) p ON true
		WHERE t.status = 'Dispatched'`
	var args []any
	argN := 1
	if user.Role == rbac.RoleDriver {
		if user.DriverLicense == "" {
			return []liveVehicle{}, nil
		}
		query += ` AND t.driver_license = $1`
		args = append(args, user.DriverLicense)
		argN = 2
	}
	if vehicleReg != "" {
		query += ` AND t.vehicle_reg = $` + strconv.Itoa(argN)
		args = append(args, vehicleReg)
	}
	query += ` ORDER BY t.vehicle_reg ASC`

	rows, err := a.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	items := []liveVehicle{}
	for rows.Next() {
		var (
			tripID              int64
			src, dst, reg       string
			srcLat, srcLon      *float64
			dstLat, dstLon      *float64
			lat, lon, head, spd *float64
			recAt               *time.Time
			source              *string
			origin              *string
			fuelPct             *float64
			odometerKm          *float64
			reeferTempC         *float64
			drivingMinutes      *int
			cargoWeight         float64
			plannedDistance     float64
			vType, vStatus      string
			drName, drLic       *string
			polyline, provider  *string
			routeDuration       *float64
			dispatchedAt        time.Time
		)
		if err := rows.Scan(&tripID, &src, &dst, &reg, &srcLat, &srcLon, &dstLat, &dstLon,
			&lat, &lon, &head, &spd, &recAt, &source, &origin,
			&fuelPct, &odometerKm, &reeferTempC, &drivingMinutes,
			&cargoWeight, &plannedDistance,
			&vType, &vStatus,
			&drName, &drLic, &polyline, &provider, &routeDuration, &dispatchedAt); err != nil {
			return nil, err
		}
		lv := liveVehicle{
			VehicleReg:     reg,
			TripID:         tripID,
			Origin:         namedRef{Name: src, Latitude: srcLat, Longitude: srcLon},
			Destination:    namedRef{Name: dst, Latitude: dstLat, Longitude: dstLon},
			Status:         "no_signal",
			Freshness:      "no_position",
			Alerts:         []string{},
			CargoWeight:    cargoWeight,
			CargoType:      vType,
			FuelPct:        fuelPct,
			ReeferTempC:    reeferTempC,
			DrivingMinutes: drivingMinutes,
			RoutePolyline:  polyline,
			RouteProvider:  provider,
		}

		if user.Role != rbac.RoleSafetyOfficer && user.Role != rbac.RoleFinancialAnalyst {
			lv.DriverName = drName
			lv.DriverLicense = drLic
		}

		if recAt != nil {
			ts := recAt.UTC().Format(time.RFC3339)
			age := int64(now.Sub(recAt.UTC()).Seconds())
			if age < 0 {
				age = 0
			}
			lv.Latitude = lat
			lv.Longitude = lon
			lv.HeadingDeg = head
			lv.SpeedKmh = spd
			lv.RecordedAt = &ts
			lv.AgeSeconds = &age
			lv.Source = source
			lv.PositionOrigin = origin
			if lv.PositionOrigin == nil || *lv.PositionOrigin == "" {
				lv.PositionOrigin = source
			}
			switch {
			case age < 60:
				lv.Freshness = "fresh"
			case age < 30*60:
				lv.Freshness = "stale"
			default:
				lv.Freshness = "old"
			}
			lv.ProgressM, lv.RouteLengthM, lv.ProgressPct, lv.Reason = nil, nil, nil, nil
			rp := progressFor(polyline, provider, *lat, *lon)
			lv.ProgressM, lv.RouteLengthM, lv.ProgressPct = rp.progress, rp.length, rp.pct
			lv.RoutePolyline, lv.RouteProvider, lv.Reason = rp.polyline, rp.provider, rp.reason

			if rp.length != nil && rp.progress != nil {
				remainingM := max(0, *rp.length-*rp.progress)
				miles := remainingM / 1609.344
				lv.MilesRemaining = &miles
				if lv.Freshness == "fresh" {
					speed := 85.0
					if spd != nil && *spd > 15 {
						speed = *spd
					}
					eta := recAt.Add(time.Duration(remainingM/1000/speed*3600) * time.Second)
					lv.ETA = strptr(eta.UTC().Format(time.RFC3339))
					if remainingM > 100 && provider != nil && *provider == "osrm" && routeDuration != nil && *routeDuration > 0 {
						baseline := dispatchedAt.Add(time.Duration(*routeDuration) * time.Second)
						lv.DelayMinutes = max(0, int(eta.Sub(baseline).Minutes()))
					}
				}
			}

			if lv.Freshness == "old" {
				lv.Status = "no_signal"
			} else if vStatus == "In Shop" || (spd != nil && *spd == 0 && fuelPct != nil && *fuelPct <= 0) {
				lv.Status = "breakdown"
			} else if provider != nil && *provider == "osrm" && rp.distToRoute != nil && *rp.distToRoute > 500 {
				lv.Status = "off_route"
			} else if spd != nil && *spd < 3.0 && (lv.ProgressPct == nil || *lv.ProgressPct < 2 || *lv.ProgressPct > 98) {
				lv.Status = "at_stop"
			} else if lv.DelayMinutes > 15 {
				lv.Status = "delayed"
			} else {
				lv.Status = "on_route"
			}

			alerts := []string{}
			if lv.DelayMinutes > 30 {
				alerts = append(alerts, "late_arrival")
			}
			if spd != nil && *spd > 105.0 {
				alerts = append(alerts, "speeding")
			}
			if fuelPct != nil && *fuelPct < 15.0 {
				alerts = append(alerts, "low_fuel")
			}
			isReefer := vType == "Refrigerated" || strings.Contains(strings.ToLower(vType), "reefer")
			if isReefer && reeferTempC != nil && *reeferTempC > -15.0 {
				alerts = append(alerts, "reefer_temp_out_of_range")
			}
			if drivingMinutes != nil && *drivingMinutes >= 600 {
				alerts = append(alerts, "hos_near_limit")
			}
			lv.Alerts = alerts
		}
		items = append(items, lv)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// routeProgress carries the projection result plus the raw cached geometry so
// the frontend draws the exact backend route without a second request.
type routeProgress struct {
	progress    *float64
	length      *float64
	pct         *float64
	distToRoute *float64
	polyline    *string
	provider    *string
	reason      *string
}

// progressFor projects a position onto the cached route polyline. On any
// geometry/projection failure it returns nil progress with a reason and never
// an error, so the live endpoint cannot fail because of routing data.
func progressFor(poly, provider *string, lat, lon float64) routeProgress {
	if poly == nil || *poly == "" {
		return routeProgress{reason: strptr("no_route_geometry")}
	}
	pts, err := DecodePolyline6(*poly)
	if err != nil || len(pts) < 2 {
		return routeProgress{polyline: poly, provider: provider, reason: strptr("invalid_route_geometry")}
	}
	progress, total, distToRoute, ok := ProjectOntoRouteWithDistance(lat, lon, pts)
	if !ok {
		return routeProgress{polyline: poly, provider: provider, reason: strptr("projection_failed")}
	}
	pct := 0.0
	if total > 0 {
		pct = progress / total * 100
		if pct > 100 {
			pct = 100
		}
		if pct < 0 {
			pct = 0
		}
	}
	return routeProgress{progress: &progress, length: &total, pct: &pct, distToRoute: &distToRoute, polyline: poly, provider: provider}
}
