package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/google/uuid"
)

func applyClientsMigration(t *testing.T) {
	t.Helper()
	pool := getTestDB(t)
	defer pool.Close()
	sqlBytes, err := os.ReadFile(filepath.Join(findRepoRoot(t), "backend-go", "migrations", "000009_clients.up.sql"))
	if err != nil {
		t.Fatalf("read clients migration: %v", err)
	}
	if _, err := pool.Exec(context.Background(), string(sqlBytes)); err != nil {
		t.Fatalf("apply clients migration: %v", err)
	}
}

func loginCookie(t *testing.T, app *App, email, password, role string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{
		"email":         email,
		"password":      password,
		"expected_role": role,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			return c
		}
	}
	t.Fatalf("session cookie missing for %s", email)
	return nil
}

func TestClientDirectoryPersistenceAndRoles(t *testing.T) {
	applyClientsMigration(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()

	password := "ClientDirPass123!"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}

	type account struct {
		email string
		role  string
	}
	accounts := []account{
		{fmt.Sprintf("fm-clients-%s@transitops.com", uuid.NewString()[:8]), "Fleet Manager"},
		{fmt.Sprintf("admin-clients-%s@transitops.com", uuid.NewString()[:8]), "Admin"},
		{fmt.Sprintf("driver-clients-%s@transitops.com", uuid.NewString()[:8]), "Driver"},
	}
	for _, acc := range accounts {
		_, err = db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, created_at, updated_at)
			VALUES ($1,$2,$3,$4,true,now(),now())`, uuid.NewString(), acc.email, hash, acc.role)
		if err != nil {
			t.Fatal(err)
		}
	}
	code := "CL-E2E-" + uuid.NewString()[:8]
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM clients WHERE code = $1`, code)
		for _, acc := range accounts {
			_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email = $1`, acc.email)
			_, _ = db.Exec(ctx, `DELETE FROM users WHERE email = $1`, acc.email)
		}
	}()

	fmCookie := loginCookie(t, app, accounts[0].email, password, "Fleet Manager")
	adminCookie := loginCookie(t, app, accounts[1].email, password, "Admin")
	driverCookie := loginCookie(t, app, accounts[2].email, password, "Driver")

	createBody, _ := json.Marshal(map[string]any{
		"name":    "Northwind Depot",
		"code":    code,
		"type":    "Customer",
		"city":    "Pune",
		"email":   "ops@northwind.example",
		"mobile":  "9000000001",
		"ledgers": []map[string]string{{"name": "Northwind Meta", "code": "NW-1", "opening_balance": "1000"}},
	})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(fmCookie)
	createRec := httptest.NewRecorder()
	app.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create client: %d %s", createRec.Code, createRec.Body.String())
	}
	var created clientRecord
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Code != code || len(created.Contacts) == 0 {
		t.Fatalf("unexpected create payload: %+v", created)
	}
	if len(created.Ledgers) != 1 || created.Ledgers[0].OpeningBalance != "1000" {
		t.Fatalf("ledger metadata not stored: %+v", created.Ledgers)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/clients?q="+code, nil)
	listReq.AddCookie(adminCookie)
	listRec := httptest.NewRecorder()
	app.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("second session list: %d %s", listRec.Code, listRec.Body.String())
	}
	var listed PaginatedResponse[clientRecord]
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range listed.Items {
		if item.ID == created.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("created client missing from second authorized session: %s", listRec.Body.String())
	}

	updateBody, _ := json.Marshal(map[string]any{
		"name":  "Northwind Depot Updated",
		"code":  code,
		"type":  "Consignee",
		"city":  "Pune",
		"email": "ops@northwind.example",
	})
	updateReq := httptest.NewRequest(http.MethodPatch, "/api/v1/clients/"+created.ID, bytes.NewReader(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	updateReq.AddCookie(fmCookie)
	updateRec := httptest.NewRecorder()
	app.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update client: %d %s", updateRec.Code, updateRec.Body.String())
	}

	reloadReq := httptest.NewRequest(http.MethodGet, "/api/v1/clients/"+created.ID, nil)
	reloadReq.AddCookie(adminCookie)
	reloadRec := httptest.NewRecorder()
	app.ServeHTTP(reloadRec, reloadReq)
	if reloadRec.Code != http.StatusOK {
		t.Fatalf("reload client: %d %s", reloadRec.Code, reloadRec.Body.String())
	}
	var reloaded clientRecord
	if err := json.Unmarshal(reloadRec.Body.Bytes(), &reloaded); err != nil {
		t.Fatal(err)
	}
	if reloaded.Name != "Northwind Depot Updated" || reloaded.Type != "Consignee" {
		t.Fatalf("update did not persist: %+v", reloaded)
	}

	deactReq := httptest.NewRequest(http.MethodPost, "/api/v1/clients/"+created.ID+"/deactivate", nil)
	deactReq.AddCookie(fmCookie)
	deactRec := httptest.NewRecorder()
	app.ServeHTTP(deactRec, deactReq)
	if deactRec.Code != http.StatusOK {
		t.Fatalf("deactivate: %d %s", deactRec.Code, deactRec.Body.String())
	}

	activeListReq := httptest.NewRequest(http.MethodGet, "/api/v1/clients?q="+code, nil)
	activeListReq.AddCookie(fmCookie)
	activeListRec := httptest.NewRecorder()
	app.ServeHTTP(activeListRec, activeListReq)
	var activeListed PaginatedResponse[clientRecord]
	_ = json.Unmarshal(activeListRec.Body.Bytes(), &activeListed)
	for _, item := range activeListed.Items {
		if item.ID == created.ID {
			t.Fatal("deactivated client still listed as active")
		}
	}

	inactiveReq := httptest.NewRequest(http.MethodGet, "/api/v1/clients?q="+code+"&include_inactive=true", nil)
	inactiveReq.AddCookie(adminCookie)
	inactiveRec := httptest.NewRecorder()
	app.ServeHTTP(inactiveRec, inactiveReq)
	var inactiveListed PaginatedResponse[clientRecord]
	if err := json.Unmarshal(inactiveRec.Body.Bytes(), &inactiveListed); err != nil {
		t.Fatal(err)
	}
	stillThere := false
	for _, item := range inactiveListed.Items {
		if item.ID == created.ID && !item.IsActive {
			stillThere = true
		}
	}
	if !stillThere {
		t.Fatal("deactivated client missing from include_inactive listing")
	}

	driverReq := httptest.NewRequest(http.MethodGet, "/api/v1/clients", nil)
	driverReq.AddCookie(driverCookie)
	driverRec := httptest.NewRecorder()
	app.ServeHTTP(driverRec, driverReq)
	if driverRec.Code != http.StatusForbidden {
		t.Fatalf("driver should be forbidden, got %d %s", driverRec.Code, driverRec.Body.String())
	}
}
