package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/google/uuid"
)

type invoiceLine struct {
	ID              string  `json:"id"`
	Description     string  `json:"description"`
	Quantity        float64 `json:"quantity"`
	UnitAmountMinor int64   `json:"unit_amount_minor"`
	AmountMinor     int64   `json:"amount_minor"`
}

type invoiceRecord struct {
	ID            string        `json:"id"`
	TripID        int           `json:"trip_id"`
	ClientID      *string       `json:"client_id"`
	Status        string        `json:"status"`
	InvoiceNumber *string       `json:"invoice_number"`
	Currency      string        `json:"currency"`
	Terms         string        `json:"terms"`
	SubtotalMinor int64         `json:"subtotal_minor"`
	TotalMinor    int64         `json:"total_minor"`
	PaidMinor     int64         `json:"paid_minor"`
	BalanceMinor  int64         `json:"balance_minor"`
	DisplayStatus string        `json:"display_status"`
	IssuedAt      *string       `json:"issued_at,omitempty"`
	AgingDays     *int          `json:"aging_days,omitempty"`
	Lines         []invoiceLine `json:"lines"`
}

func invoiceRoles() []string {
	return []string{rbac.RoleAdmin, rbac.RoleFinancialAnalyst, rbac.RoleFleetManager}
}

func (a *App) handleListInvoices(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT id FROM invoices ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to list invoices.", nil)
		return
	}
	defer rows.Close()
	items := []invoiceRecord{}
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		if rec, err := a.loadInvoice(r, id); err == nil {
			items = append(items, rec)
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items})
}

func (a *App) handleCreateTripInvoice(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	tripID, _ := strconv.Atoi(r.PathValue("id"))
	var existing string
	if err := a.db.QueryRow(r.Context(), `SELECT id FROM invoices WHERE trip_id = $1`, tripID).Scan(&existing); err == nil {
		rec, _ := a.loadInvoice(r, existing)
		httpx.WriteJSON(w, 200, rec)
		return
	}
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM trips WHERE id = $1`, tripID).Scan(&status); err != nil || status != "Completed" {
		httpx.WriteError(w, r, 409, "TRIP_NOT_READY", "Invoice drafts require a completed trip.", nil)
		return
	}
	var podOK bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM documents WHERE trip_id = $1 AND doc_type = 'pod' AND review_status = 'reviewed')`, tripID).Scan(&podOK)
	if !podOK {
		httpx.WriteError(w, r, 409, "POD_REQUIRED", "Accepted proof of delivery is required before billing.", nil)
		return
	}
	var clientID *string
	var amount int64
	var currency string
	err := a.db.QueryRow(r.Context(), `SELECT bill_to_client_id, amount_minor, currency FROM trip_commercials WHERE trip_id = $1`, tripID).Scan(&clientID, &amount, &currency)
	if err != nil || clientID == nil || *clientID == "" {
		httpx.WriteError(w, r, 409, "BILL_TO_REQUIRED", "A bill-to client is required before billing.", nil)
		return
	}
	id := uuid.NewString()
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), `INSERT INTO invoices (id, trip_id, client_id, status, currency, subtotal_minor, total_minor) VALUES ($1,$2,$3,'draft',$4,$5,$5)`,
		id, tripID, clientID, currency, amount)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to create invoice.", nil)
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO invoice_lines (id, invoice_id, description, quantity, unit_amount_minor, amount_minor) VALUES ($1,$2,'Freight',1,$3,$3)`,
		uuid.NewString(), id, amount)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to create invoice line.", nil)
		return
	}
	recordAuditLogTx(r.Context(), tx, "invoices", id, "create_draft", user.Email, map[string]any{"trip_id": tripID})
	_ = tx.Commit(r.Context())
	rec, _ := a.loadInvoice(r, id)
	httpx.WriteJSON(w, 201, rec)
}

func (a *App) handleGetInvoice(w http.ResponseWriter, r *http.Request) {
	rec, err := a.loadInvoice(r, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Invoice not found.", nil)
		return
	}
	httpx.WriteJSON(w, 200, rec)
}

func (a *App) handlePatchInvoice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Terms string        `json:"terms"`
		Lines []invoiceLine `json:"lines"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	var status string
	if err := a.db.QueryRow(r.Context(), `SELECT status FROM invoices WHERE id = $1`, id).Scan(&status); err != nil || status != "draft" {
		httpx.WriteError(w, r, 409, "INVOICE_LOCKED", "Only draft invoices can be edited.", nil)
		return
	}
	tx, _ := a.db.Begin(r.Context())
	defer tx.Rollback(r.Context())
	if strings.TrimSpace(body.Terms) != "" {
		_, _ = tx.Exec(r.Context(), `UPDATE invoices SET terms = $2, updated_at = now() WHERE id = $1`, id, body.Terms)
	}
	if len(body.Lines) > 0 {
		_, _ = tx.Exec(r.Context(), `DELETE FROM invoice_lines WHERE invoice_id = $1`, id)
		var total int64
		for _, line := range body.Lines {
			amount := line.AmountMinor
			if amount == 0 {
				amount = int64(line.Quantity * float64(line.UnitAmountMinor))
			}
			total += amount
			_, _ = tx.Exec(r.Context(), `INSERT INTO invoice_lines (id, invoice_id, description, quantity, unit_amount_minor, amount_minor) VALUES ($1,$2,$3,$4,$5,$6)`,
				uuid.NewString(), id, line.Description, line.Quantity, line.UnitAmountMinor, amount)
		}
		_, _ = tx.Exec(r.Context(), `UPDATE invoices SET subtotal_minor = $2, total_minor = $2, updated_at = now() WHERE id = $1`, id, total)
	}
	_ = tx.Commit(r.Context())
	rec, _ := a.loadInvoice(r, id)
	httpx.WriteJSON(w, 200, rec)
}

func (a *App) handleIssueInvoice(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id := r.PathValue("id")
	rec, err := a.loadInvoice(r, id)
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Invoice not found.", nil)
		return
	}
	if rec.Status == "issued" || rec.Status == "paid" {
		httpx.WriteJSON(w, 200, rec)
		return
	}
	if rec.Status != "draft" {
		httpx.WriteError(w, r, 409, "INVOICE_LOCKED", "Only draft invoices can be issued.", nil)
		return
	}
	tx, _ := a.db.Begin(r.Context())
	defer tx.Rollback(r.Context())
	var next int64
	_ = tx.QueryRow(r.Context(), `UPDATE invoice_sequences SET next_value = next_value + 1 WHERE name = 'invoice' RETURNING next_value - 1`).Scan(&next)
	number := fmt.Sprintf("INV-%06d", next)
	var billTo string
	if rec.ClientID != nil {
		_ = tx.QueryRow(r.Context(), `SELECT name FROM clients WHERE id = $1`, *rec.ClientID).Scan(&billTo)
	}
	docs := []string{}
	rows, _ := tx.Query(r.Context(), `SELECT original_filename FROM documents WHERE trip_id = $1 AND review_status = 'reviewed'`, rec.TripID)
	if rows != nil {
		for rows.Next() {
			var name string
			_ = rows.Scan(&name)
			docs = append(docs, name)
		}
		rows.Close()
	}
	pdf := buildInvoicePDF(number, billTo, rec.Terms, rec.Currency, rec.TotalMinor, rec.Lines, docs)
	snapshot, _ := json.Marshal(map[string]any{"invoice": rec, "bill_to": billTo, "documents": docs})
	_, err = tx.Exec(r.Context(), `UPDATE invoices SET status = 'issued', invoice_number = $2, snapshot = $3, pdf_bytes = $4, issued_at = now(), updated_at = now() WHERE id = $1`,
		id, number, snapshot, pdf)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to issue invoice.", nil)
		return
	}
	recordAuditLogTx(r.Context(), tx, "invoices", id, "issue", user.Email, map[string]any{"number": number})
	_ = tx.Commit(r.Context())
	updated, _ := a.loadInvoice(r, id)
	httpx.WriteJSON(w, 200, updated)
}

func (a *App) handleInvoicePDF(w http.ResponseWriter, r *http.Request) {
	var pdf []byte
	var number *string
	err := a.db.QueryRow(r.Context(), `SELECT pdf_bytes, invoice_number FROM invoices WHERE id = $1`, r.PathValue("id")).Scan(&pdf, &number)
	if err != nil || len(pdf) == 0 {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Issued invoice PDF is not available.", nil)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	filename := "invoice.pdf"
	if number != nil {
		filename = *number + ".pdf"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write(pdf)
}

func (a *App) handleRecordInvoicePayment(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id := r.PathValue("id")
	var body struct {
		AmountMinor int64  `json:"amount_minor"`
		Reference   string `json:"reference"`
		PaidOn      string `json:"paid_on"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return
	}
	if body.AmountMinor <= 0 {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "amount_minor must be greater than zero.", nil)
		return
	}
	rec, err := a.loadInvoice(r, id)
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Invoice not found.", nil)
		return
	}
	if rec.Status != "issued" {
		httpx.WriteError(w, r, 409, "INVOICE_NOT_ISSUED", "Payments can be recorded only on issued invoices.", nil)
		return
	}
	if body.AmountMinor > rec.BalanceMinor {
		httpx.WriteError(w, r, 422, "VALIDATION_FAILED", "Payment cannot exceed the remaining balance.", nil)
		return
	}
	paidOn := body.PaidOn
	if paidOn == "" {
		paidOn = time.Now().UTC().Format("2006-01-02")
	}
	reference := strings.TrimSpace(body.Reference)
	if reference != "" {
		var existingAmount int64
		err = a.db.QueryRow(r.Context(), `SELECT amount_minor FROM invoice_payments WHERE invoice_id = $1 AND reference = $2`, id, reference).Scan(&existingAmount)
		if err == nil {
			httpx.WriteJSON(w, 200, rec)
			return
		}
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), `INSERT INTO invoice_payments (id, invoice_id, amount_minor, reference, paid_on) VALUES ($1,$2,$3,$4,$5)`,
		uuid.NewString(), id, body.AmountMinor, reference, paidOn)
	if err != nil {
		httpx.WriteError(w, r, 409, "DUPLICATE_PAYMENT", "This payment reference is already recorded on the invoice.", nil)
		return
	}
	var paid int64
	_ = tx.QueryRow(r.Context(), `SELECT COALESCE(SUM(amount_minor),0) FROM invoice_payments WHERE invoice_id = $1`, id).Scan(&paid)
	if paid >= rec.TotalMinor {
		_, _ = tx.Exec(r.Context(), `UPDATE invoices SET status = 'paid', updated_at = now() WHERE id = $1`, id)
	}
	recordAuditLogTx(r.Context(), tx, "invoices", id, "record_payment", user.Email, map[string]any{"amount_minor": body.AmountMinor, "reference": reference})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to record payment.", nil)
		return
	}
	updated, _ := a.loadInvoice(r, id)
	httpx.WriteJSON(w, 200, updated)
}

func (a *App) handleVoidInvoice(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r)
	id := r.PathValue("id")
	rec, err := a.loadInvoice(r, id)
	if err != nil {
		httpx.WriteError(w, r, 404, "NOT_FOUND", "Invoice not found.", nil)
		return
	}
	if rec.Status == "void" {
		httpx.WriteJSON(w, 200, rec)
		return
	}
	if rec.Status == "paid" || rec.PaidMinor > 0 {
		httpx.WriteError(w, r, 409, "INVOICE_LOCKED", "Paid invoices cannot be voided.", nil)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Transaction begin failed.", nil)
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), `UPDATE invoices SET status = 'void', updated_at = now() WHERE id = $1 AND status IN ('draft','issued')`, id)
	if err != nil {
		httpx.WriteError(w, r, 500, "INTERNAL_ERROR", "Failed to void invoice.", nil)
		return
	}
	recordAuditLogTx(r.Context(), tx, "invoices", id, "void", user.Email, nil)
	_ = tx.Commit(r.Context())
	updated, _ := a.loadInvoice(r, id)
	httpx.WriteJSON(w, 200, updated)
}

func (a *App) loadInvoice(r *http.Request, id string) (invoiceRecord, error) {
	var rec invoiceRecord
	var issuedAt *time.Time
	err := a.db.QueryRow(r.Context(), `SELECT id, trip_id, client_id, status, invoice_number, currency, terms, subtotal_minor, total_minor, issued_at FROM invoices WHERE id = $1`, id).
		Scan(&rec.ID, &rec.TripID, &rec.ClientID, &rec.Status, &rec.InvoiceNumber, &rec.Currency, &rec.Terms, &rec.SubtotalMinor, &rec.TotalMinor, &issuedAt)
	if err != nil {
		return rec, err
	}
	rows, _ := a.db.Query(r.Context(), `SELECT id, description, quantity, unit_amount_minor, amount_minor FROM invoice_lines WHERE invoice_id = $1`, id)
	if rows != nil {
		for rows.Next() {
			var line invoiceLine
			_ = rows.Scan(&line.ID, &line.Description, &line.Quantity, &line.UnitAmountMinor, &line.AmountMinor)
			rec.Lines = append(rec.Lines, line)
		}
		rows.Close()
	}
	_ = a.db.QueryRow(r.Context(), `SELECT COALESCE(SUM(amount_minor),0) FROM invoice_payments WHERE invoice_id = $1`, id).Scan(&rec.PaidMinor)
	rec.BalanceMinor = rec.TotalMinor - rec.PaidMinor
	rec.DisplayStatus = rec.Status
	if rec.Status == "issued" && rec.PaidMinor > 0 && rec.BalanceMinor > 0 {
		rec.DisplayStatus = "partial"
	}
	if issuedAt != nil {
		stamp := issuedAt.UTC().Format(time.RFC3339)
		rec.IssuedAt = &stamp
		if rec.BalanceMinor > 0 && rec.Status == "issued" {
			days := int(time.Since(issuedAt.UTC()).Hours() / 24)
			rec.AgingDays = &days
		}
	}
	return rec, nil
}
