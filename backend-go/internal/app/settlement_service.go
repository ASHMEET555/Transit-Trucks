package app

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/google/uuid"
)

func settlementFinanceRoles() []string {
	return []string{rbac.RoleAdmin, rbac.RoleFinancialAnalyst}
}

func (a *App) handleListPayRules(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT id, driver_license, rule_type, rate_minor, currency, effective_from, effective_to FROM driver_pay_rules ORDER BY effective_from DESC`)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to list pay rules.", nil)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, ruleType, currency string
		var license *string
		var rate int64
		var from time.Time
		var to *time.Time
		_ = rows.Scan(&id, &license, &ruleType, &rate, &currency, &from, &to)
		items = append(items, map[string]any{"id": id, "driver_license": license, "rule_type": ruleType, "rate_minor": rate, "currency": currency, "effective_from": from.Format("2006-01-02"), "effective_to": to})
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items})
}

func (a *App) handleCreatePayRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DriverLicense *string `json:"driver_license"`
		RuleType      string  `json:"rule_type"`
		RateMinor     int64   `json:"rate_minor"`
		Currency      string  `json:"currency"`
		EffectiveFrom string  `json:"effective_from"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	if body.RuleType != "per_trip" && body.RuleType != "per_mile" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "rule_type must be per_trip or per_mile.", nil)
		return
	}
	if body.Currency == "" {
		body.Currency = "USD"
	}
	if body.EffectiveFrom == "" {
		body.EffectiveFrom = time.Now().UTC().Format("2006-01-02")
	}
	id := uuid.NewString()
	_, err := a.db.Exec(r.Context(), `INSERT INTO driver_pay_rules (id, driver_license, rule_type, rate_minor, currency, effective_from) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, body.DriverLicense, body.RuleType, body.RateMinor, body.Currency, body.EffectiveFrom)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to save pay rule.", nil)
		return
	}
	httpx.WriteJSON(w, 201, map[string]any{"id": id})
}

func (a *App) previewSettlement(r *http.Request, start, end string) ([]map[string]any, error) {
	rows, err := a.db.Query(r.Context(), `SELECT id, driver_license, start_odometer, final_odometer, completed_at::date
		FROM trips WHERE status = 'Completed' AND completed_at::date BETWEEN $1 AND $2
		AND id NOT IN (SELECT trip_id FROM settlement_lines WHERE approved = true)`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []map[string]any{}
	for rows.Next() {
		var tripID int
		var license string
		var startOdo, finalOdo *float64
		var completed time.Time
		_ = rows.Scan(&tripID, &license, &startOdo, &finalOdo, &completed)
		ruleType, rate, ruleID, ok := a.ruleForDriver(r, license, completed)
		flagged := false
		reason := ""
		var miles *float64
		amount := int64(0)
		if !ok {
			flagged = true
			reason = "missing pay rule"
		} else if ruleType == "per_mile" {
			if startOdo == nil || finalOdo == nil {
				flagged = true
				reason = "missing verified mileage"
			} else {
				m := *finalOdo - *startOdo
				miles = &m
				amount = int64(m * float64(rate))
			}
		} else {
			amount = rate
		}
		lines = append(lines, map[string]any{
			"trip_id": tripID, "driver_license": license, "rule_id": ruleID, "rule_type": ruleType,
			"rate_minor": rate, "miles": miles, "amount_minor": amount, "flagged": flagged, "flag_reason": reason,
		})
	}
	return lines, nil
}

func (a *App) ruleForDriver(r *http.Request, license string, on time.Time) (string, int64, string, bool) {
	var ruleType, id string
	var rate int64
	err := a.db.QueryRow(r.Context(), `SELECT id, rule_type, rate_minor FROM driver_pay_rules
		WHERE (driver_license = $1 OR driver_license IS NULL) AND effective_from <= $2 AND (effective_to IS NULL OR effective_to >= $2)
		ORDER BY driver_license NULLS LAST, effective_from DESC LIMIT 1`, license, on).Scan(&id, &ruleType, &rate)
	return ruleType, rate, id, err == nil
}

func (a *App) handlePreviewSettlement(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PeriodStart string `json:"period_start"`
		PeriodEnd   string `json:"period_end"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	lines, err := a.previewSettlement(r, body.PeriodStart, body.PeriodEnd)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to preview settlement.", nil)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": lines})
}

func (a *App) handleCreateSettlementRun(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	var body struct {
		PeriodStart string `json:"period_start"`
		PeriodEnd   string `json:"period_end"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	lines, err := a.previewSettlement(r, body.PeriodStart, body.PeriodEnd)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to build settlement.", nil)
		return
	}
	id := uuid.NewString()
	tx, _ := a.db.Begin(r.Context())
	defer tx.Rollback(r.Context())
	_, _ = tx.Exec(r.Context(), `INSERT INTO settlement_runs (id, period_start, period_end, status, created_by) VALUES ($1,$2,$3,'preview',$4)`, id, body.PeriodStart, body.PeriodEnd, user.Email)
	for _, line := range lines {
		_, _ = tx.Exec(r.Context(), `INSERT INTO settlement_lines (id, run_id, trip_id, driver_license, rule_id, rule_type, rate_minor, miles, amount_minor, flagged, flag_reason)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			uuid.NewString(), id, line["trip_id"], line["driver_license"], line["rule_id"], line["rule_type"], line["rate_minor"], line["miles"], line["amount_minor"], line["flagged"], line["flag_reason"])
	}
	_ = tx.Commit(r.Context())
	httpx.WriteJSON(w, 201, map[string]any{"id": id, "items": lines})
}

func (a *App) handleGetSettlementRun(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id := r.PathValue("id")
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM settlement_runs WHERE id = $1`, id).Scan(&status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement run not found.", nil)
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT trip_id, driver_license, rule_type, rate_minor, miles, amount_minor, flagged, flag_reason, approved, adjustment_minor, adjustment_reason FROM settlement_lines WHERE run_id = $1`, id)
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement run not found.", nil)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var tripID int
		var license, ruleType, reason, adjustmentReason string
		var rate, amount, adjustment int64
		var miles *float64
		var flagged, approved bool
		_ = rows.Scan(&tripID, &license, &ruleType, &rate, &miles, &amount, &flagged, &reason, &approved, &adjustment, &adjustmentReason)
		if user.Role == rbac.RoleDriver && license != user.DriverLicense {
			continue
		}
		if user.Role == rbac.RoleDriver && !approved {
			continue
		}
		items = append(items, map[string]any{
			"trip_id": tripID, "driver_license": license, "rule_type": ruleType, "rate_minor": rate, "miles": miles,
			"amount_minor": amount, "adjustment_minor": adjustment, "adjustment_reason": adjustmentReason,
			"payable_minor": amount + adjustment, "flagged": flagged, "flag_reason": reason, "approved": approved,
		})
	}
	httpx.WriteJSON(w, 200, map[string]any{"id": id, "status": status, "items": items})
}

func (a *App) handleAdjustSettlementLine(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tripID, _ := strconv.Atoi(r.PathValue("trip_id"))
	var body struct {
		AdjustmentMinor  int64  `json:"adjustment_minor"`
		AdjustmentReason string `json:"adjustment_reason"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	if strings.TrimSpace(body.AdjustmentReason) == "" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "adjustment_reason is required.", nil)
		return
	}
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM settlement_runs WHERE id = $1`, id).Scan(&status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement run not found.", nil)
		return
	}
	if status != "preview" {
		httpx.WriteError(w, r, 409, "SETTLEMENT_LOCKED", "Only preview runs can be adjusted.", nil)
		return
	}
	tag, err := a.db.Exec(r.Context(), `UPDATE settlement_lines SET adjustment_minor = $3, adjustment_reason = $4 WHERE run_id = $1 AND trip_id = $2 AND approved = false`,
		id, tripID, body.AdjustmentMinor, strings.TrimSpace(body.AdjustmentReason))
	if err != nil || tag.RowsAffected() == 0 {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement line not found.", nil)
		return
	}
	a.handleGetSettlementRun(w, r)
}

func (a *App) handleApproveSettlement(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM settlement_runs WHERE id = $1`, id).Scan(&status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement run not found.", nil)
		return
	}
	if status == "approved" {
		httpx.WriteJSON(w, 200, map[string]any{"id": id, "status": "approved", "replayed": true})
		return
	}
	var flagged, lineCount int
	_ = a.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM settlement_lines WHERE run_id = $1 AND flagged = true`, id).Scan(&flagged)
	_ = a.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM settlement_lines WHERE run_id = $1`, id).Scan(&lineCount)
	if lineCount == 0 {
		httpx.WriteError(w, r, 409, "SETTLEMENT_EMPTY", "This period has no unpaid completed trips to settle.", nil)
		return
	}
	if flagged > 0 {
		httpx.WriteError(w, r, 409, "SETTLEMENT_REVIEW", "Flagged trips must be resolved before approval.", nil)
		return
	}
	tx, _ := a.db.Begin(r.Context())
	defer tx.Rollback(r.Context())
	_, err := tx.Exec(r.Context(), `UPDATE settlement_lines SET approved = true WHERE run_id = $1`, id)
	if err != nil {
		httpx.WriteError(w, r, 409, "DUPLICATE_PAY", "A trip in this run is already approved on another settlement.", nil)
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE settlement_runs SET status = 'approved', approved_at = now() WHERE id = $1`, id)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, 409, "DUPLICATE_PAY", "A trip in this run is already approved on another settlement.", nil)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"id": id, "status": "approved"})
}

func (a *App) handleSettlementCSV(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id := r.PathValue("id")
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM settlement_runs WHERE id = $1`, id).Scan(&status); err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement run not found.", nil)
		return
	}
	if status != "approved" {
		httpx.WriteError(w, r, 409, "SETTLEMENT_NOT_APPROVED", "Statements are available after approval.", nil)
		return
	}
	query := `SELECT trip_id, driver_license, rule_type, miles, amount_minor, adjustment_minor FROM settlement_lines WHERE run_id = $1 AND approved = true`
	args := []any{id}
	if user.Role == rbac.RoleDriver {
		query += ` AND driver_license = $2`
		args = append(args, user.DriverLicense)
	}
	rows, err := a.db.Query(r.Context(), query, args...)
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Settlement run not found.", nil)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="settlement-`+id+`.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"trip_id", "driver_license", "rule_type", "miles", "amount_minor", "adjustment_minor", "payable_minor"})
	for rows.Next() {
		var tripID int
		var license, ruleType string
		var miles *float64
		var amount, adjustment int64
		_ = rows.Scan(&tripID, &license, &ruleType, &miles, &amount, &adjustment)
		mileStr := ""
		if miles != nil {
			mileStr = strconv.FormatFloat(*miles, 'f', 1, 64)
		}
		_ = cw.Write([]string{strconv.Itoa(tripID), license, ruleType, mileStr, strconv.FormatInt(amount, 10), strconv.FormatInt(adjustment, 10), strconv.FormatInt(amount+adjustment, 10)})
	}
	cw.Flush()
}

func (a *App) handleListSettlementRuns(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	query := `SELECT id, period_start, period_end, status FROM settlement_runs ORDER BY created_at DESC`
	if user.Role == rbac.RoleDriver {
		query = `SELECT DISTINCT r.id, r.period_start, r.period_end, r.status FROM settlement_runs r JOIN settlement_lines l ON l.run_id = r.id WHERE r.status = 'approved' AND l.driver_license = $1`
	}
	var rows interface {
		Close()
		Next() bool
		Scan(...any) error
	}
	var err error
	if user.Role == rbac.RoleDriver {
		rows, err = a.db.Query(r.Context(), query, user.DriverLicense)
	} else {
		rows, err = a.db.Query(r.Context(), query)
	}
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to list settlements.", nil)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, status string
		var start, end time.Time
		_ = rows.Scan(&id, &start, &end, &status)
		items = append(items, map[string]any{"id": id, "period_start": start.Format("2006-01-02"), "period_end": end.Format("2006-01-02"), "status": status})
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items})
}
