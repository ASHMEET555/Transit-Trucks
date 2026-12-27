package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/middleware"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/platform/httpx"
	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/rbac"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var clientTypes = map[string]struct{}{
	"Customer":              {},
	"Consignee":             {},
	"Consignor":             {},
	"Consignor & Consignee": {},
}

type clientLedger struct {
	Name               string `json:"name"`
	Code               string `json:"code"`
	Group              string `json:"group"`
	TallyAccount       string `json:"tally_account"`
	OpeningBalance     string `json:"opening_balance"`
	OpeningBalanceDate string `json:"opening_balance_date"`
	CreditDays         string `json:"credit_days"`
	CreditLimit        string `json:"credit_limit"`
	Branches           string `json:"branches"`
	BankAccounts       string `json:"bank_accounts"`
}

type clientContact struct {
	ID        string `json:"id"`
	ClientID  string `json:"client_id,omitempty"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Mobile    string `json:"mobile"`
	Role      string `json:"role"`
	IsPrimary bool   `json:"is_primary"`
	IsActive  bool   `json:"is_active"`
}

type clientContactWrite struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Mobile    string `json:"mobile"`
	Role      string `json:"role"`
	IsPrimary *bool  `json:"is_primary,omitempty"`
}

type clientRecord struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Code              string          `json:"code"`
	Type              string          `json:"type"`
	Address           string          `json:"address"`
	City              string          `json:"city"`
	State             string          `json:"state"`
	Pin               string          `json:"pin"`
	Email             string          `json:"email"`
	Mobile            string          `json:"mobile"`
	GST               string          `json:"gst"`
	PanEntity         string          `json:"pan_entity"`
	Pan               string          `json:"pan"`
	Branches          string          `json:"branches"`
	Ledger            string          `json:"ledger"`
	TDS               string          `json:"tds"`
	ClientTo          string          `json:"client_to"`
	BusinessVerticals string          `json:"business_verticals"`
	PointBasedCN      bool            `json:"point_based_cn"`
	DefaultBranch     bool            `json:"default_branch"`
	CustomFields      string          `json:"custom_fields"`
	Ledgers           []clientLedger  `json:"ledgers"`
	Contacts          []clientContact `json:"contacts"`
	IsActive          bool            `json:"is_active"`
}

type clientWriteRequest struct {
	Name              string               `json:"name"`
	Code              string               `json:"code"`
	Type              string               `json:"type"`
	Address           string               `json:"address"`
	City              string               `json:"city"`
	State             string               `json:"state"`
	Pin               string               `json:"pin"`
	Email             string               `json:"email"`
	Mobile            string               `json:"mobile"`
	GST               string               `json:"gst"`
	PanEntity         string               `json:"pan_entity"`
	Pan               string               `json:"pan"`
	Branches          string               `json:"branches"`
	Ledger            string               `json:"ledger"`
	TDS               string               `json:"tds"`
	ClientTo          string               `json:"client_to"`
	BusinessVerticals string               `json:"business_verticals"`
	PointBasedCN      bool                 `json:"point_based_cn"`
	DefaultBranch     bool                 `json:"default_branch"`
	CustomFields      string               `json:"custom_fields"`
	Ledgers           []clientLedger       `json:"ledgers"`
	Contacts          []clientContactWrite `json:"contacts"`
}

func clientDirectoryRoles() []string {
	return []string{rbac.RoleAdmin, rbac.RoleFleetManager, rbac.RoleFinancialAnalyst}
}

func normalizeClientWrite(req *clientWriteRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.TrimSpace(req.Code)
	req.Type = strings.TrimSpace(req.Type)
	req.Email = strings.TrimSpace(req.Email)
	req.Mobile = strings.TrimSpace(req.Mobile)
	if req.Name == "" {
		return fmt.Errorf("name is required")
	}
	if req.Code == "" {
		return fmt.Errorf("code is required")
	}
	if req.Type == "" {
		req.Type = "Customer"
	}
	if _, ok := clientTypes[req.Type]; !ok {
		return fmt.Errorf("invalid client type")
	}
	if req.Ledgers == nil {
		req.Ledgers = []clientLedger{}
	}
	for i := range req.Ledgers {
		req.Ledgers[i].Name = strings.TrimSpace(req.Ledgers[i].Name)
		req.Ledgers[i].Code = strings.TrimSpace(req.Ledgers[i].Code)
		if req.Ledgers[i].Name == "" || req.Ledgers[i].Code == "" {
			return fmt.Errorf("ledger metadata needs a name and a code")
		}
	}
	if req.Ledger == "" && len(req.Ledgers) > 0 {
		req.Ledger = req.Ledgers[0].Name
	}
	if req.Contacts == nil {
		req.Contacts = []clientContactWrite{}
	}
	if len(req.Contacts) == 0 && (req.Email != "" || req.Mobile != "") {
		primary := true
		req.Contacts = []clientContactWrite{{
			Name:      req.Name,
			Email:     req.Email,
			Mobile:    req.Mobile,
			Role:      "Primary",
			IsPrimary: &primary,
		}}
	}
	primaryCount := 0
	for i := range req.Contacts {
		req.Contacts[i].Name = strings.TrimSpace(req.Contacts[i].Name)
		req.Contacts[i].Email = strings.TrimSpace(req.Contacts[i].Email)
		req.Contacts[i].Mobile = strings.TrimSpace(req.Contacts[i].Mobile)
		req.Contacts[i].Role = strings.TrimSpace(req.Contacts[i].Role)
		if req.Contacts[i].Role == "" {
			req.Contacts[i].Role = "Contact"
		}
		if req.Contacts[i].Name == "" {
			req.Contacts[i].Name = req.Name
		}
		if req.Contacts[i].IsPrimary != nil && *req.Contacts[i].IsPrimary {
			primaryCount++
		}
	}
	if len(req.Contacts) > 0 && primaryCount == 0 {
		primary := true
		req.Contacts[0].IsPrimary = &primary
	}
	if primaryCount > 1 {
		return fmt.Errorf("only one primary contact is allowed")
	}
	return nil
}

func (a *App) handleListClients(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := parsePaginationParams(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "INVALID_CURSOR", "Invalid pagination cursor", nil)
		return
	}

	includeInactive := r.URL.Query().Get("include_inactive") == "true"
	clientType := strings.TrimSpace(r.URL.Query().Get("type"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))

	rows, err := a.db.Query(r.Context(), `
		SELECT id, name, code, type, address, city, state, pin, email, mobile, gst, pan_entity, pan,
		       branches, ledger, tds, client_to, business_verticals, point_based_cn, default_branch,
		       custom_fields, ledgers, is_active
		FROM clients
		WHERE ($1::text = '' OR code > $1)
		  AND ($2::boolean OR is_active = true)
		  AND ($3::text = '' OR type = $3)
		  AND ($4::text = '' OR name ILIKE '%' || $4 || '%' OR code ILIKE '%' || $4 || '%' OR city ILIKE '%' || $4 || '%')
		ORDER BY code ASC
		LIMIT $5`, cursor, includeInactive, clientType, q, limit+1)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch clients", nil)
		return
	}
	defer rows.Close()

	items := make([]clientRecord, 0, limit)
	for rows.Next() {
		rec, scanErr := scanClient(rows)
		if scanErr != nil {
			httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch clients", nil)
			return
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch clients", nil)
		return
	}

	var nextCursor *string
	if len(items) > limit {
		nc := encodeCursor(items[limit-1].Code)
		nextCursor = &nc
		items = items[:limit]
	}
	if err := a.attachContacts(r.Context(), items); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch client contacts", nil)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, PaginatedResponse[clientRecord]{
		Items:      items,
		NextCursor: nextCursor,
	})
}

func (a *App) handleGetClient(w http.ResponseWriter, r *http.Request) {
	rec, err := a.loadClient(r.Context(), r.PathValue("id"), true)
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Client not found", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rec)
}

func (a *App) handleCreateClient(w http.ResponseWriter, r *http.Request) {
	var req clientWriteRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	if err := normalizeClientWrite(&req); err != nil {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error(), nil)
		return
	}

	ledgersJSON, err := json.Marshal(req.Ledgers)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to encode ledger metadata", nil)
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to start transaction", nil)
		return
	}
	defer tx.Rollback(r.Context())

	id := uuid.NewString()
	_, err = tx.Exec(r.Context(), `
		INSERT INTO clients (
			id, code, name, type, address, city, state, pin, email, mobile, gst, pan_entity, pan,
			branches, ledger, tds, client_to, business_verticals, point_based_cn, default_branch,
			custom_fields, ledgers, is_active
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,true
		)`,
		id, req.Code, req.Name, req.Type, req.Address, req.City, req.State, req.Pin, req.Email, req.Mobile,
		req.GST, req.PanEntity, req.Pan, req.Branches, req.Ledger, req.TDS, req.ClientTo, req.BusinessVerticals,
		req.PointBasedCN, req.DefaultBranch, req.CustomFields, ledgersJSON)
	if err != nil {
		status, code, msg := httpx.MapDBError(err, a.log)
		if status == http.StatusConflict {
			code, msg = "CLIENT_EXISTS", "Client code must be unique."
		}
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	if err := replaceClientContacts(r.Context(), tx, id, req.Contacts); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save client contacts", nil)
		return
	}

	actorEmail := "system"
	if user := middleware.GetUser(r); user != nil {
		actorEmail = user.Email
	}
	recordAuditLogTx(r.Context(), tx, "clients", id, "create", actorEmail, map[string]any{
		"code": req.Code,
		"name": req.Name,
	})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to commit transaction", nil)
		return
	}

	rec, err := a.loadClient(r.Context(), id, true)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Client created but could not be reloaded", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, rec)
}

func (a *App) handleUpdateClient(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req clientWriteRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	if err := normalizeClientWrite(&req); err != nil {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error(), nil)
		return
	}
	ledgersJSON, err := json.Marshal(req.Ledgers)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to encode ledger metadata", nil)
		return
	}

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to start transaction", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var existingCode string
	err = tx.QueryRow(r.Context(), `SELECT code FROM clients WHERE id = $1 FOR UPDATE`, id).Scan(&existingCode)
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Client not found", nil)
		return
	}

	_, err = tx.Exec(r.Context(), `
		UPDATE clients SET
			code=$1, name=$2, type=$3, address=$4, city=$5, state=$6, pin=$7, email=$8, mobile=$9,
			gst=$10, pan_entity=$11, pan=$12, branches=$13, ledger=$14, tds=$15, client_to=$16,
			business_verticals=$17, point_based_cn=$18, default_branch=$19, custom_fields=$20,
			ledgers=$21, updated_at=now()
		WHERE id=$22`,
		req.Code, req.Name, req.Type, req.Address, req.City, req.State, req.Pin, req.Email, req.Mobile,
		req.GST, req.PanEntity, req.Pan, req.Branches, req.Ledger, req.TDS, req.ClientTo, req.BusinessVerticals,
		req.PointBasedCN, req.DefaultBranch, req.CustomFields, ledgersJSON, id)
	if err != nil {
		status, code, msg := httpx.MapDBError(err, a.log)
		if status == http.StatusConflict {
			code, msg = "CLIENT_EXISTS", "Client code must be unique."
		}
		httpx.WriteError(w, r, status, code, msg, nil)
		return
	}
	if err := replaceClientContacts(r.Context(), tx, id, req.Contacts); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save client contacts", nil)
		return
	}

	actorEmail := "system"
	if user := middleware.GetUser(r); user != nil {
		actorEmail = user.Email
	}
	recordAuditLogTx(r.Context(), tx, "clients", id, "update", actorEmail, map[string]any{
		"code": req.Code,
		"name": req.Name,
	})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to commit transaction", nil)
		return
	}

	rec, err := a.loadClient(r.Context(), id, true)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Client updated but could not be reloaded", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rec)
}

func (a *App) handleDeactivateClient(w http.ResponseWriter, r *http.Request) {
	a.setClientActive(w, r, false)
}

func (a *App) handleActivateClient(w http.ResponseWriter, r *http.Request) {
	a.setClientActive(w, r, true)
}

func (a *App) setClientActive(w http.ResponseWriter, r *http.Request, active bool) {
	id := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to start transaction", nil)
		return
	}
	defer tx.Rollback(r.Context())

	tag, err := tx.Exec(r.Context(), `UPDATE clients SET is_active=$1, updated_at=now() WHERE id=$2`, active, id)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update client status", nil)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Client not found", nil)
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE client_contacts SET is_active=$1, updated_at=now() WHERE client_id=$2`, active, id)

	actorEmail := "system"
	if user := middleware.GetUser(r); user != nil {
		actorEmail = user.Email
	}
	action := "deactivate"
	if active {
		action = "activate"
	}
	recordAuditLogTx(r.Context(), tx, "clients", id, action, actorEmail, map[string]any{"is_active": active})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to commit transaction", nil)
		return
	}

	rec, err := a.loadClient(r.Context(), id, true)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Client status updated but could not be reloaded", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rec)
}

func (a *App) handleListClientContacts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := a.loadClient(r.Context(), id, true); err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Client not found", nil)
		return
	}
	contacts, err := a.loadContactsForClients(r.Context(), []string{id}, true)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch client contacts", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": contacts[id]})
}

func (a *App) handleCreateClientContact(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req clientContactWrite
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(req.Email)
	req.Mobile = strings.TrimSpace(req.Mobile)
	req.Role = strings.TrimSpace(req.Role)
	if req.Name == "" {
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "contact name is required", map[string]any{"field": "name"})
		return
	}
	if req.Role == "" {
		req.Role = "Contact"
	}
	isPrimary := req.IsPrimary != nil && *req.IsPrimary

	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to start transaction", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var exists bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM clients WHERE id=$1)`, id).Scan(&exists); err != nil || !exists {
		httpx.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Client not found", nil)
		return
	}
	if isPrimary {
		_, _ = tx.Exec(r.Context(), `UPDATE client_contacts SET is_primary=false, updated_at=now() WHERE client_id=$1 AND is_primary=true`, id)
	}
	contactID := uuid.NewString()
	_, err = tx.Exec(r.Context(), `
		INSERT INTO client_contacts (id, client_id, name, email, mobile, role, is_primary, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,true)`,
		contactID, id, req.Name, req.Email, req.Mobile, req.Role, isPrimary)
	if err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save client contact", nil)
		return
	}
	actorEmail := "system"
	if user := middleware.GetUser(r); user != nil {
		actorEmail = user.Email
	}
	recordAuditLogTx(r.Context(), tx, "client_contacts", contactID, "create", actorEmail, map[string]any{"client_id": id})
	if err := tx.Commit(r.Context()); err != nil {
		httpx.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to commit transaction", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, clientContact{
		ID: contactID, ClientID: id, Name: req.Name, Email: req.Email, Mobile: req.Mobile, Role: req.Role, IsPrimary: isPrimary, IsActive: true,
	})
}

type clientScanner interface {
	Scan(dest ...any) error
}

func scanClient(row clientScanner) (clientRecord, error) {
	var rec clientRecord
	var ledgersRaw []byte
	err := row.Scan(
		&rec.ID, &rec.Name, &rec.Code, &rec.Type, &rec.Address, &rec.City, &rec.State, &rec.Pin,
		&rec.Email, &rec.Mobile, &rec.GST, &rec.PanEntity, &rec.Pan, &rec.Branches, &rec.Ledger, &rec.TDS,
		&rec.ClientTo, &rec.BusinessVerticals, &rec.PointBasedCN, &rec.DefaultBranch, &rec.CustomFields,
		&ledgersRaw, &rec.IsActive,
	)
	if err != nil {
		return rec, err
	}
	rec.Ledgers = []clientLedger{}
	if len(ledgersRaw) > 0 {
		_ = json.Unmarshal(ledgersRaw, &rec.Ledgers)
	}
	rec.Contacts = []clientContact{}
	return rec, nil
}

func (a *App) loadClient(ctx context.Context, id string, includeInactive bool) (clientRecord, error) {
	row := a.db.QueryRow(ctx, `
		SELECT id, name, code, type, address, city, state, pin, email, mobile, gst, pan_entity, pan,
		       branches, ledger, tds, client_to, business_verticals, point_based_cn, default_branch,
		       custom_fields, ledgers, is_active
		FROM clients
		WHERE id=$1 AND ($2::boolean OR is_active=true)`, id, includeInactive)
	rec, err := scanClient(row)
	if err != nil {
		return rec, err
	}
	contacts, err := a.loadContactsForClients(ctx, []string{id}, true)
	if err != nil {
		return rec, err
	}
	rec.Contacts = contacts[id]
	if rec.Contacts == nil {
		rec.Contacts = []clientContact{}
	}
	return rec, nil
}

func (a *App) attachContacts(ctx context.Context, items []clientRecord) error {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	contacts, err := a.loadContactsForClients(ctx, ids, true)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].Contacts = contacts[items[i].ID]
		if items[i].Contacts == nil {
			items[i].Contacts = []clientContact{}
		}
	}
	return nil
}

func (a *App) loadContactsForClients(ctx context.Context, ids []string, includeInactive bool) (map[string][]clientContact, error) {
	out := make(map[string][]clientContact, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := a.db.Query(ctx, `
		SELECT id, client_id, name, email, mobile, role, is_primary, is_active
		FROM client_contacts
		WHERE client_id = ANY($1) AND ($2::boolean OR is_active=true)
		ORDER BY is_primary DESC, name ASC`, ids, includeInactive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c clientContact
		if err := rows.Scan(&c.ID, &c.ClientID, &c.Name, &c.Email, &c.Mobile, &c.Role, &c.IsPrimary, &c.IsActive); err != nil {
			return nil, err
		}
		out[c.ClientID] = append(out[c.ClientID], c)
	}
	return out, rows.Err()
}

func replaceClientContacts(ctx context.Context, tx pgx.Tx, clientID string, contacts []clientContactWrite) error {
	if _, err := tx.Exec(ctx, `DELETE FROM client_contacts WHERE client_id=$1`, clientID); err != nil {
		return err
	}
	for _, contact := range contacts {
		isPrimary := contact.IsPrimary != nil && *contact.IsPrimary
		if _, err := tx.Exec(ctx, `
			INSERT INTO client_contacts (id, client_id, name, email, mobile, role, is_primary, is_active)
			VALUES ($1,$2,$3,$4,$5,$6,$7,true)`,
			uuid.NewString(), clientID, contact.Name, contact.Email, contact.Mobile, contact.Role, isPrimary); err != nil {
			return err
		}
	}
	return nil
}
