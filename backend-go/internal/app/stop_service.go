package app

import (
	"database/sql"
	"errors"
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

type stopEvent struct {
	ID        string `json:"id"`
	TripID    int    `json:"trip_id"`
	StopName  string `json:"stop_name"`
	EventType string `json:"event_type"`
	EventTime string `json:"event_time"`
	Source    string `json:"source"`
	Actor     string `json:"actor_email"`
	Reason    string `json:"reason"`
}

func (a *App) authorizeTripStops(w http.ResponseWriter, r *http.Request, write bool) (int, string, string, string, bool) {
	user := middleware.GetUser(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, 400, "MALFORMED_INPUT", "Invalid trip id.", nil)
		return 0, "", "", "", false
	}
	var origin, dest, license, status string
	if err := a.db.QueryRow(r.Context(), `SELECT source_name, destination_name, driver_license, status FROM trips WHERE id = $1`, id).
		Scan(&origin, &dest, &license, &status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Trip not found.", nil)
		return 0, "", "", "", false
	}
	if user.Role == rbac.RoleDriver && user.DriverLicense != license {
		httpx.WriteError(w, r, 403, "FORBIDDEN", "Drivers can only record stops on assigned trips.", nil)
		return 0, "", "", "", false
	}
	if write && user.Role != rbac.RoleDriver && user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFleetManager {
		httpx.WriteError(w, r, 403, "FORBIDDEN", "Only the assigned driver or dispatch can record stop events.", nil)
		return 0, "", "", "", false
	}
	return id, origin, dest, status, true
}

func (a *App) handleListTripStops(w http.ResponseWriter, r *http.Request) {
	id, _, _, _, ok := a.authorizeTripStops(w, r, false)
	if !ok {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, trip_id, stop_name, event_type, event_time, source, actor_email, reason
		FROM trip_stop_events WHERE trip_id = $1 ORDER BY event_time, created_at`, id)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to list stop events.", nil)
		return
	}
	defer rows.Close()
	items := []stopEvent{}
	for rows.Next() {
		var item stopEvent
		var ts time.Time
		if rows.Scan(&item.ID, &item.TripID, &item.StopName, &item.EventType, &ts, &item.Source, &item.Actor, &item.Reason) == nil {
			item.EventTime = ts.UTC().Format(time.RFC3339)
			items = append(items, item)
		}
	}
	summary := a.detentionSummary(r, id)
	summary["source_events"] = items
	httpx.WriteJSON(w, 200, map[string]any{"items": items, "detention": summary})
}

func (a *App) handleTripStopEvent(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id, origin, dest, status, ok := a.authorizeTripStops(w, r, true)
	if !ok {
		return
	}
	if status != "Dispatched" && status != "Completed" {
		httpx.WriteError(w, r, 409, "TRIP_NOT_ACTIVE", "Stop events require a dispatched or completed trip.", nil)
		return
	}
	var body struct {
		StopName  string `json:"stop_name"`
		EventType string `json:"event_type"`
		Reason    string `json:"reason"`
		EventTime string `json:"event_time"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	body.StopName = strings.TrimSpace(body.StopName)
	body.EventType = strings.TrimSpace(body.EventType)
	if body.StopName != origin && body.StopName != dest {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "stop_name must be the trip origin or destination.", nil)
		return
	}
	if body.EventType != "arrival" && body.EventType != "departure" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "event_type must be arrival or departure.", nil)
		return
	}
	source := "driver"
	if user.Role != rbac.RoleDriver {
		source = "dispatcher"
	}
	if body.EventType == "departure" {
		var arrivals int
		_ = a.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM trip_stop_events WHERE trip_id = $1 AND stop_name = $2 AND event_type = 'arrival'`, id, body.StopName).Scan(&arrivals)
		if arrivals == 0 {
			httpx.WriteError(w, r, 409, "INVALID_STOP_ORDER", "Record arrival before departure.", nil)
			return
		}
	}
	eventTime := time.Now().UTC()
	if strings.TrimSpace(body.EventTime) != "" {
		parsed, err := time.Parse(time.RFC3339, body.EventTime)
		if err != nil {
			httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "event_time must be RFC3339.", nil)
			return
		}
		eventTime = parsed.UTC()
	}
	reason := strings.TrimSpace(body.Reason)
	var existingID string
	existErr := a.db.QueryRow(r.Context(), `SELECT id FROM trip_stop_events WHERE trip_id = $1 AND stop_name = $2 AND event_type = $3`, id, body.StopName, body.EventType).Scan(&existingID)
	if existErr == nil {
		if source == "driver" {
			httpx.WriteError(w, r, 409, "DUPLICATE_STOP_EVENT", "That stop event is already recorded.", nil)
			return
		}
		if reason == "" {
			httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "Dispatch corrections require a reason.", nil)
			return
		}
		if _, err := a.db.Exec(r.Context(), `UPDATE trip_stop_events SET event_time = $1, reason = $2, actor_email = $3, source = 'dispatcher' WHERE id = $4`, eventTime, reason, user.Email, existingID); err != nil {
			httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to correct the stop event.", nil)
			return
		}
		a.recordAuditLog(r.Context(), "trip_stop_events", existingID, "correct", user.Email, map[string]any{
			"trip_id": id, "stop_name": body.StopName, "event_type": body.EventType, "event_time": eventTime.Format(time.RFC3339), "reason": reason,
		})
		a.handleListTripStops(w, r)
		return
	}
	if existErr != nil && !errors.Is(existErr, sql.ErrNoRows) && !errors.Is(existErr, pgx.ErrNoRows) {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to record the stop event.", nil)
		return
	}
	_, err := a.db.Exec(r.Context(), `INSERT INTO trip_stop_events (id, trip_id, stop_name, event_type, event_time, source, actor_email, reason)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, uuid.NewString(), id, body.StopName, body.EventType, eventTime, source, user.Email, reason)
	if err != nil {
		httpx.WriteError(w, r, 409, "DUPLICATE_STOP_EVENT", "That stop event is already recorded.", nil)
		return
	}
	a.handleListTripStops(w, r)
}

func (a *App) detentionSummary(r *http.Request, tripID int) map[string]any {
	var free int
	var rate int64
	_ = a.db.QueryRow(r.Context(), `SELECT free_minutes, rate_minor_per_hour FROM detention_settings WHERE id = 'default'`).Scan(&free, &rate)
	if free == 0 {
		free = 120
	}
	rows, err := a.db.Query(r.Context(), `SELECT stop_name, event_type, event_time FROM trip_stop_events WHERE trip_id = $1`, tripID)
	if err != nil {
		return map[string]any{"dwell_minutes": 0, "billable_minutes": 0, "amount_minor": 0}
	}
	defer rows.Close()
	arrivals := map[string]time.Time{}
	departures := map[string]time.Time{}
	for rows.Next() {
		var stop, kind string
		var ts time.Time
		if rows.Scan(&stop, &kind, &ts) == nil {
			if kind == "arrival" {
				arrivals[stop] = ts
			} else {
				departures[stop] = ts
			}
		}
	}
	dwell := 0
	for stop, arrived := range arrivals {
		if left, ok := departures[stop]; ok && left.After(arrived) {
			dwell += int(left.Sub(arrived).Minutes())
		}
	}
	billable := dwell - free
	if billable < 0 {
		billable = 0
	}
	amount := int64(billable) * rate / 60
	var approved bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM detention_charges WHERE trip_id = $1)`, tripID).Scan(&approved)
	return map[string]any{
		"dwell_minutes": dwell, "free_minutes": free, "billable_minutes": billable,
		"amount_minor": amount, "approved": approved,
	}
}

func (a *App) handleApproveDetention(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	if user.Role != rbac.RoleAdmin && user.Role != rbac.RoleFinancialAnalyst {
		httpx.WriteError(w, r, 403, "FORBIDDEN", "Finance must approve detention before billing.", nil)
		return
	}
	invoiceID := r.PathValue("id")
	var tripID int
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT trip_id, status FROM invoices WHERE id = $1`, invoiceID).Scan(&tripID, &status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Invoice not found.", nil)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(r.Context())
	if err := tx.QueryRow(r.Context(), `SELECT trip_id, status FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&tripID, &status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Invoice not found.", nil)
		return
	}
	if status != "draft" {
		httpx.WriteError(w, r, 409, "INVOICE_LOCKED", "Detention can only be added to a draft invoice.", nil)
		return
	}
	var exists int
	_ = tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM invoice_lines WHERE invoice_id = $1 AND description = 'Detention'`, invoiceID).Scan(&exists)
	if exists > 0 {
		_ = tx.Commit(r.Context())
		rec, _ := a.loadInvoice(r, invoiceID)
		httpx.WriteJSON(w, 200, rec)
		return
	}
	summary := a.detentionSummary(r, tripID)
	amount, _ := summary["amount_minor"].(int64)
	if amount <= 0 {
		httpx.WriteError(w, r, 409, "NO_DETENTION", "No billable detention is available for this trip.", nil)
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO invoice_lines (id, invoice_id, description, quantity, unit_amount_minor, amount_minor)
		VALUES ($1,$2,'Detention',1,$3,$3)`, uuid.NewString(), invoiceID, amount)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to add detention line.", nil)
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE invoices SET subtotal_minor = subtotal_minor + $2, total_minor = total_minor + $2, updated_at = now() WHERE id = $1`, invoiceID, amount)
	dwell, _ := summary["dwell_minutes"].(int)
	billable, _ := summary["billable_minutes"].(int)
	_, err = tx.Exec(r.Context(), `INSERT INTO detention_charges (trip_id, invoice_id, dwell_minutes, billable_minutes, amount_minor, approved_by)
		VALUES ($1,$2,$3,$4,$5,$6)`, tripID, invoiceID, dwell, billable, amount, user.Email)
	if err != nil {
		_ = tx.Rollback(r.Context())
		rec, loadErr := a.loadInvoice(r, invoiceID)
		if loadErr == nil {
			httpx.WriteJSON(w, 200, rec)
			return
		}
		httpx.WriteError(w, r, 409, "DUPLICATE_DETENTION", "Detention is already approved for this trip.", nil)
		return
	}
	recordAuditLogTx(r.Context(), tx, "invoices", invoiceID, "approve_detention", user.Email, map[string]any{"trip_id": tripID, "amount_minor": amount})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to approve detention.", nil)
		return
	}
	rec, _ := a.loadInvoice(r, invoiceID)
	httpx.WriteJSON(w, 200, rec)
}
