package app

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
)

func parseExportWindow(r *http.Request) (from, to *time.Time, status string, errMsg string) {
	status = strings.TrimSpace(r.URL.Query().Get("status"))
	if raw := strings.TrimSpace(r.URL.Query().Get("from")); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, nil, "", "from must be YYYY-MM-DD"
		}
		from = &parsed
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("to")); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, nil, "", "to must be YYYY-MM-DD"
		}
		end := parsed.Add(24 * time.Hour)
		to = &end
	}
	return from, to, status, ""
}

func writeCSV(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, row := range rows {
		clean := make([]string, len(row))
		for i, cell := range row {
			clean[i] = sanitizeCSVCell(cell)
		}
		_ = cw.Write(clean)
	}
	cw.Flush()
}

func (a *App) handleExportInvoicesCSV(w http.ResponseWriter, r *http.Request) {
	from, to, status, errMsg := parseExportWindow(r)
	if errMsg != "" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", errMsg, nil)
		return
	}
	query := `SELECT invoice_id, COALESCE(invoice_number,''), trip_id, status, display_status, currency, total_minor, paid_minor, balance_minor, issued_at, terms
		FROM finance_invoice_export WHERE status <> 'draft'`
	args := []any{}
	if status != "" && status != "all" {
		args = append(args, status)
		query += ` AND (status = $1 OR display_status = $1)`
	}
	if from != nil {
		args = append(args, *from)
		query += ` AND COALESCE(issued_at, created_at) >= $` + strconv.Itoa(len(args))
	}
	if to != nil {
		args = append(args, *to)
		query += ` AND COALESCE(issued_at, created_at) < $` + strconv.Itoa(len(args))
	}
	query += ` ORDER BY COALESCE(issued_at, created_at), invoice_id`
	rows, err := a.db.Query(r.Context(), query, args...)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to export invoices.", nil)
		return
	}
	defer rows.Close()
	out := [][]string{}
	for rows.Next() {
		var id, number, statusVal, display, currency, terms string
		var tripID int
		var total, paid, balance int64
		var issuedAt *time.Time
		if rows.Scan(&id, &number, &tripID, &statusVal, &display, &currency, &total, &paid, &balance, &issuedAt, &terms) != nil {
			continue
		}
		issued := ""
		if issuedAt != nil {
			issued = issuedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, []string{id, number, strconv.Itoa(tripID), statusVal, display, currency, strconv.FormatInt(total, 10), strconv.FormatInt(paid, 10), strconv.FormatInt(balance, 10), issued, terms})
	}
	writeCSV(w, "invoices.csv", []string{"invoice_id", "invoice_number", "trip_id", "status", "display_status", "currency", "total_minor", "paid_minor", "balance_minor", "issued_at", "terms"}, out)
}

func (a *App) handleExportPaymentsCSV(w http.ResponseWriter, r *http.Request) {
	from, to, _, errMsg := parseExportWindow(r)
	if errMsg != "" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", errMsg, nil)
		return
	}
	query := `SELECT payment_id, invoice_id, COALESCE(invoice_number,''), trip_id, currency, amount_minor, reference, paid_on FROM finance_payment_export WHERE 1=1`
	args := []any{}
	if from != nil {
		args = append(args, from.Format("2006-01-02"))
		query += ` AND paid_on >= $` + strconv.Itoa(len(args))
	}
	if to != nil {
		args = append(args, to.Add(-24*time.Hour).Format("2006-01-02"))
		query += ` AND paid_on <= $` + strconv.Itoa(len(args))
	}
	query += ` ORDER BY paid_on, payment_id`
	rows, err := a.db.Query(r.Context(), query, args...)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to export payments.", nil)
		return
	}
	defer rows.Close()
	out := [][]string{}
	for rows.Next() {
		var paymentID, invoiceID, number, currency, reference string
		var tripID int
		var amount int64
		var paidOn time.Time
		if rows.Scan(&paymentID, &invoiceID, &number, &tripID, &currency, &amount, &reference, &paidOn) != nil {
			continue
		}
		out = append(out, []string{paymentID, invoiceID, number, strconv.Itoa(tripID), currency, strconv.FormatInt(amount, 10), reference, paidOn.Format("2006-01-02")})
	}
	writeCSV(w, "payments.csv", []string{"payment_id", "invoice_id", "invoice_number", "trip_id", "currency", "amount_minor", "reference", "paid_on"}, out)
}

func (a *App) handleExportSettlementsCSV(w http.ResponseWriter, r *http.Request) {
	from, to, _, errMsg := parseExportWindow(r)
	if errMsg != "" {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", errMsg, nil)
		return
	}
	query := `SELECT run_id, trip_id, driver_license, rule_type, miles, amount_minor, adjustment_minor, payable_minor, period_start, period_end, approved_at
		FROM finance_settlement_export WHERE 1=1`
	args := []any{}
	if from != nil {
		args = append(args, from.Format("2006-01-02"))
		query += ` AND period_end >= $` + strconv.Itoa(len(args))
	}
	if to != nil {
		args = append(args, to.Add(-24*time.Hour).Format("2006-01-02"))
		query += ` AND period_start <= $` + strconv.Itoa(len(args))
	}
	query += ` ORDER BY run_id, trip_id`
	rows, err := a.db.Query(r.Context(), query, args...)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to export settlements.", nil)
		return
	}
	defer rows.Close()
	out := [][]string{}
	for rows.Next() {
		var runID, license, rule string
		var tripID int
		var miles *float64
		var amount, adjustment, payable int64
		var start, end time.Time
		var approvedAt *time.Time
		if rows.Scan(&runID, &tripID, &license, &rule, &miles, &amount, &adjustment, &payable, &start, &end, &approvedAt) != nil {
			continue
		}
		mileStr := ""
		if miles != nil {
			mileStr = strconv.FormatFloat(*miles, 'f', 1, 64)
		}
		approved := ""
		if approvedAt != nil {
			approved = approvedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, []string{runID, strconv.Itoa(tripID), license, rule, mileStr, strconv.FormatInt(amount, 10), strconv.FormatInt(adjustment, 10), strconv.FormatInt(payable, 10), start.Format("2006-01-02"), end.Format("2006-01-02"), approved, "USD"})
	}
	writeCSV(w, "settlements.csv", []string{"run_id", "trip_id", "driver_license", "rule_type", "miles", "amount_minor", "adjustment_minor", "payable_minor", "period_start", "period_end", "approved_at", "currency"}, out)
}

func termsDays(terms string) int {
	lower := strings.ToLower(strings.TrimSpace(terms))
	if strings.HasPrefix(lower, "net ") {
		if n, err := strconv.Atoi(strings.TrimSpace(lower[4:])); err == nil && n > 0 {
			return n
		}
	}
	return 30
}

func (a *App) handleReceivables(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT invoice_id, COALESCE(invoice_number,''), trip_id, display_status, currency, total_minor, paid_minor, balance_minor, issued_at, terms
		FROM finance_invoice_export WHERE status = 'issued' AND balance_minor > 0 ORDER BY issued_at NULLS LAST, invoice_id`)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to load receivables.", nil)
		return
	}
	defer rows.Close()
	aging := map[string]int64{"current": 0, "days_1_30": 0, "days_31_60": 0, "days_61_90": 0, "days_90_plus": 0}
	items := []map[string]any{}
	overdue := []map[string]any{}
	now := time.Now().UTC()
	var outstanding int64
	for rows.Next() {
		var id, number, display, currency, terms string
		var tripID int
		var total, paid, balance int64
		var issuedAt *time.Time
		if rows.Scan(&id, &number, &tripID, &display, &currency, &total, &paid, &balance, &issuedAt, &terms) != nil {
			continue
		}
		outstanding += balance
		ageDays := 0
		due := now
		if issuedAt != nil {
			ageDays = int(now.Sub(issuedAt.UTC()).Hours() / 24)
			due = issuedAt.UTC().Add(time.Duration(termsDays(terms)) * 24 * time.Hour)
		}
		bucket := "current"
		overdueDays := int(now.Sub(due).Hours() / 24)
		if overdueDays > 90 {
			bucket = "days_90_plus"
		} else if overdueDays > 60 {
			bucket = "days_61_90"
		} else if overdueDays > 30 {
			bucket = "days_31_60"
		} else if overdueDays > 0 {
			bucket = "days_1_30"
		}
		aging[bucket] += balance
		item := map[string]any{
			"invoice_id": id, "invoice_number": number, "trip_id": tripID, "display_status": display,
			"currency": currency, "total_minor": total, "paid_minor": paid, "balance_minor": balance,
			"aging_days": ageDays, "terms": terms, "bucket": bucket,
		}
		if issuedAt != nil {
			item["issued_at"] = issuedAt.UTC().Format(time.RFC3339)
			item["due_at"] = due.Format(time.RFC3339)
		}
		items = append(items, item)
		if now.After(due) {
			overdue = append(overdue, item)
		}
	}

	missing := []map[string]any{}
	missRows, err := a.db.Query(r.Context(), `SELECT payment_id, invoice_id, COALESCE(invoice_number,''), trip_id, currency, amount_minor, paid_on
		FROM finance_payment_export WHERE COALESCE(reference,'') = '' ORDER BY paid_on, payment_id`)
	if err == nil {
		defer missRows.Close()
		for missRows.Next() {
			var paymentID, invoiceID, number, currency string
			var tripID int
			var amount int64
			var paidOn time.Time
			if missRows.Scan(&paymentID, &invoiceID, &number, &tripID, &currency, &amount, &paidOn) == nil {
				missing = append(missing, map[string]any{
					"payment_id": paymentID, "invoice_id": invoiceID, "invoice_number": number, "trip_id": tripID,
					"currency": currency, "amount_minor": amount, "paid_on": paidOn.Format("2006-01-02"),
				})
			}
		}
	}

	httpx.WriteJSON(w, 200, map[string]any{
		"outstanding_minor":  outstanding,
		"aging":              aging,
		"items":              items,
		"overdue":            overdue,
		"missing_references": missing,
	})
}
