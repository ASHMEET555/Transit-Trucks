package app

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func hashTrackingToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newTrackingToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (a *App) authorizeTripTracking(w http.ResponseWriter, r *http.Request, write bool) (int, bool) {
	user := middleware.GetUser(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, 400, "MALFORMED_INPUT", "Invalid trip id.", nil)
		return 0, false
	}
	var exists bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM trips WHERE id = $1)`, id).Scan(&exists); err != nil || !exists {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Trip not found.", nil)
		return 0, false
	}
	if write && user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFleetManager {
		httpx.WriteError(w, r, 403, "FORBIDDEN", "Only fleet operators can manage tracking links.", nil)
		return 0, false
	}
	if !write && user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFleetManager && user.Role != rbac.RoleFinancialAnalyst {
		httpx.WriteError(w, r, 403, "FORBIDDEN", "Tracking links are limited to dispatch and finance.", nil)
		return 0, false
	}
	return id, true
}

func (a *App) handleListTrackingLinks(w http.ResponseWriter, r *http.Request) {
	id, ok := a.authorizeTripTracking(w, r, false)
	if !ok {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, trip_id, created_by, created_at, expires_at, revoked_at, revoked_by
		FROM trip_tracking_links WHERE trip_id = $1 ORDER BY created_at DESC`, id)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to list tracking links.", nil)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	now := time.Now().UTC()
	for rows.Next() {
		var linkID, createdBy string
		var tripID int
		var createdAt, expiresAt time.Time
		var revokedAt *time.Time
		var revokedBy *string
		if rows.Scan(&linkID, &tripID, &createdBy, &createdAt, &expiresAt, &revokedAt, &revokedBy) != nil {
			continue
		}
		status := "active"
		if revokedAt != nil {
			status = "revoked"
		} else if !expiresAt.After(now) {
			status = "expired"
		}
		item := map[string]any{
			"id": linkID, "trip_id": tripID, "created_by": createdBy,
			"created_at": createdAt.UTC().Format(time.RFC3339),
			"expires_at": expiresAt.UTC().Format(time.RFC3339),
			"status":     status,
		}
		if revokedAt != nil {
			item["revoked_at"] = revokedAt.UTC().Format(time.RFC3339)
		}
		if revokedBy != nil {
			item["revoked_by"] = *revokedBy
		}
		items = append(items, item)
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items})
}

func (a *App) handleCreateTrackingLink(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id, ok := a.authorizeTripTracking(w, r, true)
	if !ok {
		return
	}
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM trips WHERE id = $1`, id).Scan(&status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Trip not found.", nil)
		return
	}
	if status != "Dispatched" && status != "Completed" {
		httpx.WriteError(w, r, 409, "TRIP_NOT_TRACKABLE", "Tracking links are available for dispatched and completed trips.", nil)
		return
	}
	var body struct {
		ExpiresInHours int `json:"expires_in_hours"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body); err != nil {
			return
		}
	}
	if body.ExpiresInHours <= 0 {
		body.ExpiresInHours = 72
	}
	if body.ExpiresInHours > 24*30 {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "expires_in_hours cannot exceed 720.", nil)
		return
	}
	token, err := newTrackingToken()
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to create tracking token.", nil)
		return
	}
	linkID := uuid.NewString()
	expires := time.Now().UTC().Add(time.Duration(body.ExpiresInHours) * time.Hour)
	_, err = a.db.Exec(r.Context(), `INSERT INTO trip_tracking_links (id, trip_id, token_digest, created_by, expires_at)
		VALUES ($1,$2,$3,$4,$5)`, linkID, id, hashTrackingToken(token), user.Email, expires)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to store tracking link.", nil)
		return
	}
	a.recordAuditLog(r.Context(), "trip_tracking_links", linkID, "create", user.Email, map[string]any{"trip_id": id, "expires_at": expires.Format(time.RFC3339)})
	httpx.WriteJSON(w, 201, map[string]any{
		"id": linkID, "trip_id": id, "token": token, "path": "/track/" + token,
		"created_by": user.Email, "expires_at": expires.Format(time.RFC3339), "status": "active",
	})
}

func (a *App) handleExpireTrackingLink(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	tripID, ok := a.authorizeTripTracking(w, r, true)
	if !ok {
		return
	}
	linkID := r.PathValue("link_id")
	tag, err := a.db.Exec(r.Context(), `UPDATE trip_tracking_links SET expires_at = now()
		WHERE id = $1 AND trip_id = $2 AND revoked_at IS NULL AND expires_at > now()`, linkID, tripID)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to expire tracking link.", nil)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Active tracking link not found.", nil)
		return
	}
	a.recordAuditLog(r.Context(), "trip_tracking_links", linkID, "expire", user.Email, map[string]any{"trip_id": tripID})
	httpx.WriteJSON(w, 200, map[string]any{"id": linkID, "status": "expired"})
}

func (a *App) handleRevokeTrackingLink(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	tripID, ok := a.authorizeTripTracking(w, r, true)
	if !ok {
		return
	}
	linkID := r.PathValue("link_id")
	tag, err := a.db.Exec(r.Context(), `UPDATE trip_tracking_links SET revoked_at = now(), revoked_by = $3
		WHERE id = $1 AND trip_id = $2 AND revoked_at IS NULL`, linkID, tripID, user.Email)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to revoke tracking link.", nil)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Tracking link not found.", nil)
		return
	}
	a.recordAuditLog(r.Context(), "trip_tracking_links", linkID, "revoke", user.Email, map[string]any{"trip_id": tripID})
	httpx.WriteJSON(w, 200, map[string]any{"id": linkID, "status": "revoked", "revoked_by": user.Email})
}

func (a *App) handlePublicTrack(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Tracking link not found.", nil)
		return
	}
	var tripID int
	var expiresAt time.Time
	var revokedAt *time.Time
	err := a.db.QueryRow(r.Context(), `SELECT trip_id, expires_at, revoked_at FROM trip_tracking_links WHERE token_digest = $1`, hashTrackingToken(token)).
		Scan(&tripID, &expiresAt, &revokedAt)
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Tracking link not found.", nil)
		return
	}
	if revokedAt != nil {
		httpx.WriteError(w, r, 410, "LINK_REVOKED", "This tracking link was revoked.", nil)
		return
	}
	if !expiresAt.After(time.Now().UTC()) {
		httpx.WriteError(w, r, 410, "LINK_EXPIRED", "This tracking link has expired.", nil)
		return
	}

	var status, origin, dest, vehicle string
	var completedAt *time.Time
	if err := a.db.QueryRow(r.Context(), `SELECT status, source_name, destination_name, vehicle_reg, completed_at FROM trips WHERE id = $1`, tripID).
		Scan(&status, &origin, &dest, &vehicle, &completedAt); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Tracking link not found.", nil)
		return
	}
	if status != "Dispatched" && status != "Completed" {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Tracking is not available for this trip.", nil)
		return
	}

	loadRef := fmt.Sprintf("TRIP-%d", tripID)
	_ = a.db.QueryRow(r.Context(), `SELECT COALESCE(NULLIF(external_ref,''), $2) FROM trip_commercials WHERE trip_id = $1`, tripID, loadRef).Scan(&loadRef)

	payload := map[string]any{
		"load_reference": loadRef,
		"origin":         origin,
		"destination":    dest,
		"trip_stage":     status,
		"visibility":     "active",
		"position":       nil,
		"eta":            nil,
		"eta_status":     "unavailable",
	}
	if status == "Completed" {
		payload["visibility"] = "completed"
		payload["eta_status"] = "completed"
	}

	var lat, lon *float64
	var recordedAt *time.Time
	var source, posOrigin *string
	var speed *float64
	_ = a.db.QueryRow(r.Context(), `SELECT latitude, longitude, recorded_at, source, origin, speed_kmh
		FROM vehicle_positions WHERE vehicle_reg = $1 ORDER BY recorded_at DESC, id DESC LIMIT 1`, vehicle).
		Scan(&lat, &lon, &recordedAt, &source, &posOrigin, &speed)

	if lat != nil && lon != nil && recordedAt != nil {
		src := ""
		if source != nil {
			src = *source
		}
		originLabel := src
		if posOrigin != nil && *posOrigin != "" {
			originLabel = *posOrigin
		}
		age := time.Since(recordedAt.UTC())
		freshness := "fresh"
		if age > 15*time.Minute {
			freshness = "stale"
		}
		if status == "Completed" {
			freshness = "completed"
		}
		payload["position"] = map[string]any{
			"latitude":    *lat,
			"longitude":   *lon,
			"source":      publicPositionSource(originLabel, src),
			"recorded_at": recordedAt.UTC().Format(time.RFC3339),
			"freshness":   freshness,
		}
		if status == "Dispatched" && speed != nil && *speed > 15 && freshness == "fresh" {
			var destLat, destLon *float64
			_ = a.db.QueryRow(r.Context(), `SELECT latitude, longitude FROM destinations WHERE name = $1`, dest).Scan(&destLat, &destLon)
			if destLat != nil && destLon != nil {
				remainKm := haversineKm(*lat, *lon, *destLat, *destLon)
				eta := recordedAt.UTC().Add(time.Duration(remainKm / *speed * float64(time.Hour)))
				payload["eta"] = eta.Format(time.RFC3339)
				payload["eta_status"] = "available"
			}
		}
	} else {
		payload["position_status"] = "unavailable"
	}
	if payload["position"] == nil {
		payload["position_status"] = "unavailable"
	} else {
		payload["position_status"] = "available"
	}

	httpx.WriteJSON(w, 200, payload)
}

func publicPositionSource(origin, source string) string {
	switch origin {
	case "simulator":
		return "simulator"
	case "manual":
		return "manual"
	case "samsara":
		return "samsara"
	case "transit-eld":
		return "transit-eld"
	}
	if source == "simulator" {
		return "simulator"
	}
	if source == "manual" {
		return "manual"
	}
	if source == "device" {
		return "connected-provider"
	}
	if origin != "" {
		return origin
	}
	return "unavailable"
}

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earth = 6371.0
	toRad := func(v float64) float64 { return v * 3.141592653589793 / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := sin2(dLat/2) + cos(toRad(lat1))*cos(toRad(lat2))*sin2(dLon/2)
	return 2 * earth * atan2sqrt(a)
}

func sin2(v float64) float64 { s := mathSin(v); return s * s }

func (a *App) handleGetBrokerDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := a.authorizeTripTracking(w, r, false)
	if !ok {
		return
	}
	var body, reason, generatedBy string
	var stale bool
	var generatedAt time.Time
	err := a.db.QueryRow(r.Context(), `SELECT body, stale, unavailable_reason, generated_by, generated_at FROM broker_status_drafts WHERE trip_id = $1`, id).
		Scan(&body, &stale, &reason, &generatedBy, &generatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteJSON(w, 200, map[string]any{"trip_id": id, "body": "", "stale": false, "unavailable_reason": "No draft has been generated yet."})
			return
		}
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to load the broker draft.", nil)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"trip_id": id, "body": body, "stale": stale, "unavailable_reason": reason,
		"generated_by": generatedBy, "generated_at": generatedAt.UTC().Format(time.RFC3339),
	})
}

func (a *App) handleCreateBrokerDraft(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id, ok := a.authorizeTripTracking(w, r, true)
	if !ok {
		return
	}
	draft := a.buildBrokerDraft(r, id)
	_, err := a.db.Exec(r.Context(), `INSERT INTO broker_status_drafts (trip_id, body, stale, unavailable_reason, generated_by, generated_at)
		VALUES ($1,$2,$3,$4,$5,now())
		ON CONFLICT (trip_id) DO UPDATE SET body = EXCLUDED.body, stale = EXCLUDED.stale, unavailable_reason = EXCLUDED.unavailable_reason, generated_by = EXCLUDED.generated_by, generated_at = now()`,
		id, draft["body"], draft["stale"], draft["unavailable_reason"], user.Email)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to store the broker draft.", nil)
		return
	}
	a.recordAuditLog(r.Context(), "broker_status_drafts", strconv.Itoa(id), "generate", user.Email, map[string]any{"stale": draft["stale"]})
	draft["generated_by"] = user.Email
	draft["generated_at"] = time.Now().UTC().Format(time.RFC3339)
	httpx.WriteJSON(w, 200, draft)
}

func (a *App) buildBrokerDraft(r *http.Request, tripID int) map[string]any {
	var status, origin, dest, vehicle string
	_ = a.db.QueryRow(r.Context(), `SELECT status, source_name, destination_name, vehicle_reg FROM trips WHERE id = $1`, tripID).
		Scan(&status, &origin, &dest, &vehicle)
	loadRef := fmt.Sprintf("TRIP-%d", tripID)
	_ = a.db.QueryRow(r.Context(), `SELECT COALESCE(NULLIF(external_ref,''), $2) FROM trip_commercials WHERE trip_id = $1`, tripID, loadRef).Scan(&loadRef)

	stale := false
	unavailable := ""
	var lines []string
	lines = append(lines, fmt.Sprintf("Load %s", loadRef))
	lines = append(lines, fmt.Sprintf("Stage: %s", status))
	lines = append(lines, fmt.Sprintf("Lane: %s to %s", origin, dest))

	rows, err := a.db.Query(r.Context(), `SELECT stop_name, event_type, event_time FROM trip_stop_events WHERE trip_id = $1 ORDER BY event_time`, tripID)
	stopCount := 0
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var stop, kind string
			var ts time.Time
			if rows.Scan(&stop, &kind, &ts) == nil {
				stopCount++
				lines = append(lines, fmt.Sprintf("Stop: %s %s at %s", stop, kind, ts.UTC().Format(time.RFC3339)))
			}
		}
	}
	if stopCount == 0 {
		lines = append(lines, "Stop events: unavailable")
		unavailable = "No accepted stop events are recorded."
	}

	var lat, lon *float64
	var recordedAt *time.Time
	var source, posOrigin *string
	_ = a.db.QueryRow(r.Context(), `SELECT latitude, longitude, recorded_at, source, origin FROM vehicle_positions WHERE vehicle_reg = $1 ORDER BY recorded_at DESC LIMIT 1`, vehicle).
		Scan(&lat, &lon, &recordedAt, &source, &posOrigin)
	if lat == nil || recordedAt == nil {
		lines = append(lines, "Position: unavailable")
		if unavailable == "" {
			unavailable = "No current vehicle position is available."
		} else {
			unavailable += " No current vehicle position is available."
		}
	} else {
		src := ""
		if source != nil {
			src = *source
		}
		label := src
		if posOrigin != nil && *posOrigin != "" {
			label = *posOrigin
		}
		age := time.Since(recordedAt.UTC())
		fresh := "current"
		if age > 15*time.Minute {
			stale = true
			fresh = "stale"
		}
		lines = append(lines, fmt.Sprintf("Position: %.5f, %.5f (%s, %s) at %s", *lat, *lon, publicPositionSource(label, src), fresh, recordedAt.UTC().Format(time.RFC3339)))
	}
	if status != "Dispatched" && status != "Completed" {
		unavailable = "Broker updates are generated from dispatched or completed trips."
	}
	return map[string]any{
		"trip_id": tripID, "body": strings.Join(lines, "\n"), "stale": stale, "unavailable_reason": unavailable,
	}
}
