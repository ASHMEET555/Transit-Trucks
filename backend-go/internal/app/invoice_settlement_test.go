package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ASHMEET555/Transit-Trucks/backend-go/internal/auth"
	"github.com/google/uuid"
)

func TestInvoiceIssuePaymentAndSettlementApproval(t *testing.T) {
	applyLaunchMigrations(t)
	db := getTestDB(t)
	defer db.Close()
	app := setupTestApp(t, db, true)
	ctx := context.Background()

	password := "InvoicePayPass123!"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	suffix := uuid.NewString()[:8]
	financeEmail := "fin-" + suffix + "@transitops.com"
	driverEmail := "drv-" + suffix + "@transitops.com"
	otherDriverEmail := "drv2-" + suffix + "@transitops.com"
	license := "DL-INV-" + suffix
	otherLicense := "DL-INV2-" + suffix
	vehicle := "VH-INV-" + suffix
	hubA := "InvHubA-" + suffix
	hubB := "InvHubB-" + suffix
	clientID := "inv-client-" + suffix

	_, err = db.Exec(ctx, `INSERT INTO users (id, email, password_hash, role, is_active, driver_license, created_at, updated_at) VALUES
		($1,$2,$3,'Financial Analyst',true,NULL,now(),now()),
		($4,$5,$3,'Driver',true,$6,now(),now()),
		($7,$8,$3,'Driver',true,$9,now(),now())`,
		uuid.NewString(), financeEmail, hash,
		uuid.NewString(), driverEmail, license,
		uuid.NewString(), otherDriverEmail, otherLicense)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO destinations (name, region) VALUES ($1,'West'), ($2,'West')`, hubA, hubB)
	_, _ = db.Exec(ctx, `INSERT INTO vehicles (registration_number, model, type, max_load_capacity, odometer, acquisition_cost, status) VALUES ($1,'Test','Semi',20000,1000,100000,'Available')`, vehicle)
	_, _ = db.Exec(ctx, `INSERT INTO drivers (license_number, name, license_category, license_expiry_date, contact_number, status) VALUES ($1,'Inv Driver','CDL-A','2030-01-01','5550003333','Available'), ($2,'Inv Other','CDL-A','2030-01-01','5550004444','Available')`, license, otherLicense)
	_, _ = db.Exec(ctx, `INSERT INTO clients (id, code, name, type, is_active) VALUES ($1,$2,'Acme Traders','Customer',true)`, clientID, "CL-INV-"+suffix)

	var tripID int
	err = db.QueryRow(ctx, `INSERT INTO trips (source_name, destination_name, vehicle_reg, driver_license, cargo_weight, planned_distance, revenue, status, start_odometer, final_odometer, completed_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,1200,400,1850,'Completed',1000,1400,'2019-06-15', '2019-06-15', '2019-06-15') RETURNING id`,
		hubA, hubB, vehicle, license).Scan(&tripID)
	if err != nil {
		t.Fatal(err)
	}
	docID := uuid.NewString()
	_, err = db.Exec(ctx, `INSERT INTO documents (id, trip_id, uploader_id, uploader_email, doc_type, original_filename, content_type, size_bytes, storage_key, digest, job_state, review_status)
		VALUES ($1,$2,'seed',$3,'pod','pod.pdf','application/pdf',12,$4,'digest-inv','succeeded','reviewed')`,
		docID, tripID, financeEmail, docID+".pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO trip_commercials (trip_id, document_id, external_ref, bill_to_client_id, amount_minor, currency)
		VALUES ($1,$2,'RC-INV', $3, 185000, 'USD')`, tripID, docID, clientID)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM invoice_payments`)
		_, _ = db.Exec(ctx, `DELETE FROM invoice_lines`)
		_, _ = db.Exec(ctx, `DELETE FROM invoices WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM settlement_lines WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM settlement_runs`)
		_, _ = db.Exec(ctx, `DELETE FROM driver_pay_rules`)
		_, _ = db.Exec(ctx, `DELETE FROM trip_commercials WHERE trip_id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM documents WHERE id = $1`, docID)
		_, _ = db.Exec(ctx, `DELETE FROM trips WHERE id = $1`, tripID)
		_, _ = db.Exec(ctx, `DELETE FROM vehicles WHERE registration_number = $1`, vehicle)
		_, _ = db.Exec(ctx, `DELETE FROM drivers WHERE license_number IN ($1,$2)`, license, otherLicense)
		_, _ = db.Exec(ctx, `DELETE FROM destinations WHERE name IN ($1,$2)`, hubA, hubB)
		_, _ = db.Exec(ctx, `DELETE FROM clients WHERE id = $1`, clientID)
		_, _ = db.Exec(ctx, `DELETE FROM sessions WHERE user_email IN ($1,$2,$3)`, financeEmail, driverEmail, otherDriverEmail)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE email IN ($1,$2,$3)`, financeEmail, driverEmail, otherDriverEmail)
	}()

	financeCookie := loginCookie(t, app, financeEmail, password, "Financial Analyst")
	driverCookie := loginCookie(t, app, driverEmail, password, "Driver")
	otherCookie := loginCookie(t, app, otherDriverEmail, password, "Driver")

	createReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/invoice", tripID), bytes.NewReader([]byte("{}")))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(financeCookie)
	createRec := httptest.NewRecorder()
	app.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create invoice: %d %s", createRec.Code, createRec.Body.String())
	}
	var draft invoiceRecord
	_ = json.Unmarshal(createRec.Body.Bytes(), &draft)

	replayReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/invoice", tripID), bytes.NewReader([]byte("{}")))
	replayReq.Header.Set("Content-Type", "application/json")
	replayReq.AddCookie(financeCookie)
	replayRec := httptest.NewRecorder()
	app.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusOK {
		t.Fatalf("replay invoice: %d %s", replayRec.Code, replayRec.Body.String())
	}

	driverInv := httptest.NewRequest(http.MethodGet, "/api/v1/invoices", nil)
	driverInv.AddCookie(driverCookie)
	driverInvRec := httptest.NewRecorder()
	app.ServeHTTP(driverInvRec, driverInv)
	if driverInvRec.Code != http.StatusForbidden {
		t.Fatalf("driver invoice list should be forbidden, got %d", driverInvRec.Code)
	}

	issueReq := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+draft.ID+"/issue", bytes.NewReader([]byte("{}")))
	issueReq.Header.Set("Content-Type", "application/json")
	issueReq.AddCookie(financeCookie)
	issueRec := httptest.NewRecorder()
	app.ServeHTTP(issueRec, issueReq)
	if issueRec.Code != http.StatusOK {
		t.Fatalf("issue: %d %s", issueRec.Code, issueRec.Body.String())
	}
	var issued invoiceRecord
	_ = json.Unmarshal(issueRec.Body.Bytes(), &issued)
	if issued.InvoiceNumber == nil || *issued.InvoiceNumber == "" {
		t.Fatal("issued invoice missing number")
	}

	issueAgain := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+draft.ID+"/issue", bytes.NewReader([]byte("{}")))
	issueAgain.Header.Set("Content-Type", "application/json")
	issueAgain.AddCookie(financeCookie)
	issueAgainRec := httptest.NewRecorder()
	app.ServeHTTP(issueAgainRec, issueAgain)
	var issuedAgain invoiceRecord
	_ = json.Unmarshal(issueAgainRec.Body.Bytes(), &issuedAgain)
	if issuedAgain.InvoiceNumber == nil || *issuedAgain.InvoiceNumber != *issued.InvoiceNumber {
		t.Fatalf("repeat issue changed invoice number")
	}

	pdfReq := httptest.NewRequest(http.MethodGet, "/api/v1/invoices/"+draft.ID+"/pdf", nil)
	pdfReq.AddCookie(financeCookie)
	pdfRec := httptest.NewRecorder()
	app.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusOK || !bytes.HasPrefix(pdfRec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("pdf: %d", pdfRec.Code)
	}

	payBody, _ := json.Marshal(map[string]any{"amount_minor": 85000, "reference": "CHK-1", "paid_on": time.Now().UTC().Format("2006-01-02")})
	payReq := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+draft.ID+"/record-payment", bytes.NewReader(payBody))
	payReq.Header.Set("Content-Type", "application/json")
	payReq.AddCookie(financeCookie)
	payRec := httptest.NewRecorder()
	app.ServeHTTP(payRec, payReq)
	if payRec.Code != http.StatusOK {
		t.Fatalf("partial payment: %d %s", payRec.Code, payRec.Body.String())
	}
	var partial invoiceRecord
	_ = json.Unmarshal(payRec.Body.Bytes(), &partial)
	if partial.DisplayStatus != "partial" || partial.BalanceMinor != 100000 {
		t.Fatalf("expected partial balance, got %+v", partial)
	}

	payReplay := httptest.NewRequest(http.MethodPost, "/api/v1/invoices/"+draft.ID+"/record-payment", bytes.NewReader(payBody))
	payReplay.Header.Set("Content-Type", "application/json")
	payReplay.AddCookie(financeCookie)
	payReplayRec := httptest.NewRecorder()
	app.ServeHTTP(payReplayRec, payReplay)
	var replayedPay invoiceRecord
	_ = json.Unmarshal(payReplayRec.Body.Bytes(), &replayedPay)
	if replayedPay.PaidMinor != 85000 {
		t.Fatalf("repeat payment duplicated amount: %+v", replayedPay)
	}

	ruleBody, _ := json.Marshal(map[string]any{"rule_type": "per_trip", "rate_minor": 25000, "currency": "USD", "effective_from": "2019-01-01"})
	ruleReq := httptest.NewRequest(http.MethodPost, "/api/v1/pay-rules", bytes.NewReader(ruleBody))
	ruleReq.Header.Set("Content-Type", "application/json")
	ruleReq.AddCookie(financeCookie)
	ruleRec := httptest.NewRecorder()
	app.ServeHTTP(ruleRec, ruleReq)
	if ruleRec.Code != http.StatusCreated {
		t.Fatalf("pay rule: %d %s", ruleRec.Code, ruleRec.Body.String())
	}

	runBody, _ := json.Marshal(map[string]any{"period_start": "2019-06-01", "period_end": "2019-06-30"})
	runReq := httptest.NewRequest(http.MethodPost, "/api/v1/settlement-runs", bytes.NewReader(runBody))
	runReq.Header.Set("Content-Type", "application/json")
	runReq.AddCookie(financeCookie)
	runRec := httptest.NewRecorder()
	app.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusCreated {
		t.Fatalf("settlement run: %d %s", runRec.Code, runRec.Body.String())
	}
	var run map[string]any
	_ = json.Unmarshal(runRec.Body.Bytes(), &run)
	runID := run["id"].(string)

	approveReq := httptest.NewRequest(http.MethodPost, "/api/v1/settlement-runs/"+runID+"/approve", bytes.NewReader([]byte("{}")))
	approveReq.Header.Set("Content-Type", "application/json")
	approveReq.AddCookie(financeCookie)
	approveRec := httptest.NewRecorder()
	app.ServeHTTP(approveRec, approveReq)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", approveRec.Code, approveRec.Body.String())
	}

	approveAgain := httptest.NewRequest(http.MethodPost, "/api/v1/settlement-runs/"+runID+"/approve", bytes.NewReader([]byte("{}")))
	approveAgain.Header.Set("Content-Type", "application/json")
	approveAgain.AddCookie(financeCookie)
	approveAgainRec := httptest.NewRecorder()
	app.ServeHTTP(approveAgainRec, approveAgain)
	if approveAgainRec.Code != http.StatusOK {
		t.Fatalf("repeat approve: %d %s", approveAgainRec.Code, approveAgainRec.Body.String())
	}

	secondRun := httptest.NewRequest(http.MethodPost, "/api/v1/settlement-runs", bytes.NewReader(runBody))
	secondRun.Header.Set("Content-Type", "application/json")
	secondRun.AddCookie(financeCookie)
	secondRunRec := httptest.NewRecorder()
	app.ServeHTTP(secondRunRec, secondRun)
	var second map[string]any
	_ = json.Unmarshal(secondRunRec.Body.Bytes(), &second)
	secondID, _ := second["id"].(string)
	secondApprove := httptest.NewRequest(http.MethodPost, "/api/v1/settlement-runs/"+secondID+"/approve", bytes.NewReader([]byte("{}")))
	secondApprove.Header.Set("Content-Type", "application/json")
	secondApprove.AddCookie(financeCookie)
	secondApproveRec := httptest.NewRecorder()
	app.ServeHTTP(secondApproveRec, secondApprove)
	if secondApproveRec.Code != http.StatusConflict {
		t.Fatalf("overlapping approval should not pay the trip twice, got %d %s", secondApproveRec.Code, secondApproveRec.Body.String())
	}
	var paidTwice int
	_ = db.QueryRow(ctx, `SELECT COUNT(*) FROM settlement_lines WHERE trip_id = $1 AND approved = true`, tripID).Scan(&paidTwice)
	if paidTwice != 1 {
		t.Fatalf("trip should have exactly one approved settlement line, got %d", paidTwice)
	}

	csvReq := httptest.NewRequest(http.MethodGet, "/api/v1/settlement-runs/"+runID+"/csv", nil)
	csvReq.AddCookie(driverCookie)
	csvRec := httptest.NewRecorder()
	app.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("driver csv: %d %s", csvRec.Code, csvRec.Body.String())
	}
	if !bytes.Contains(csvRec.Body.Bytes(), []byte(license)) {
		t.Fatalf("driver csv missing own line: %s", csvRec.Body.String())
	}

	otherCSV := httptest.NewRequest(http.MethodGet, "/api/v1/settlement-runs/"+runID+"/csv", nil)
	otherCSV.AddCookie(otherCookie)
	otherCSVRec := httptest.NewRecorder()
	app.ServeHTTP(otherCSVRec, otherCSV)
	if bytes.Contains(otherCSVRec.Body.Bytes(), []byte(license)) {
		t.Fatalf("other driver saw another driver's pay: %s", otherCSVRec.Body.String())
	}
}
