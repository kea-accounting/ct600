package e2e_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kea-api/internal/api"
	"kea-api/internal/models"
	"kea-api/internal/repository"
)

// chAccountsDocument is a minimal inline-XBRL accounts document. The endpoint
// checks for the inline XBRL namespace and nothing deeper, so this is enough to
// exercise the route end to end without Companies House.
var chAccountsDocument = []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:ix="http://www.xbrl.org/2013/inlineXBRL"
      xmlns:xbrli="http://www.xbrl.org/2003/instance">
  <body><p>Statutory accounts for the period ended 31 March 2025.</p></body>
</html>`)

// setupCHServer builds a real server with the filing routes mounted, backed by
// in-memory stores and MOCK_MODE so nothing leaves the process.
//
// An organization identity is injected on every request because the filing
// routes fail closed: a caller with no resolved org cannot read a filing back,
// and the test needs to read the filing it just created.
func setupCHServer(t *testing.T) *httptest.Server {
	t.Helper()

	store := repository.NewMemoryFilingStore()
	apiHandler := &api.API{
		Store:      store,
		CHCounters: store,
		Mock:       true,
	}

	mux := http.NewServeMux()
	api.RegisterRoutes(mux, apiHandler)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), api.IdentityContextKey, &api.Identity{
			Kind:  "api_key",
			OrgID: "org_e2e",
		})
		mux.ServeHTTP(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func chRequestBody(t *testing.T, mutate func(*models.CHAccountsRequest)) []byte {
	t.Helper()
	req := models.CHAccountsRequest{
		CompanyNumber:             "01234567",
		CompanyAuthenticationCode: "ABCD1234",
		CompanyName:               "TEST COMPANY LIMITED",
		MadeUpDate:                "2025-03-31",
		DateSigned:                "2026-01-15",
		AccountsIXBRL:             base64.StdEncoding.EncodeToString(chAccountsDocument),
		Confirmation:              models.LiveConfirmation,
	}
	if mutate != nil {
		mutate(&req)
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return body
}

// TestE2E_CHAccounts_SubmitsAndRecords runs the whole route in mock mode and
// checks the submission number comes back and the filing can be read back.
func TestE2E_CHAccounts_SubmitsAndRecords(t *testing.T) {
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	srv := setupCHServer(t)

	resp, err := http.Post(srv.URL+"/api/v1/filings/ch-accounts", "application/json",
		bytes.NewReader(chRequestBody(t, nil)))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}

	var created struct {
		Success bool                             `json:"success"`
		Data    models.CHAccountsCreatedResponse `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !created.Success {
		t.Fatal("expected success")
	}
	if created.Data.SubmissionID != "S00001" {
		t.Errorf("submission_id = %q, want S00001", created.Data.SubmissionID)
	}
	if created.Data.CompanyNumber != "01234567" {
		t.Errorf("company_number = %q", created.Data.CompanyNumber)
	}
	if created.Data.FilingID == "" {
		t.Fatal("expected a filing_id")
	}

	// The filing must be readable through the normal status route, carrying the
	// Companies House identifiers.
	getResp, err := http.Get(srv.URL + "/api/v1/filings/" + created.Data.FilingID)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer getResp.Body.Close()

	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", getResp.StatusCode)
	}

	var status struct {
		Data models.FilingStatusResponse `json:"data"`
	}
	if err := json.NewDecoder(getResp.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Data.FilingType != "ch_accounts" {
		t.Errorf("filing_type = %q, want ch_accounts", status.Data.FilingType)
	}
	if status.Data.CHSubmissionID != "S00001" {
		t.Errorf("ch_submission_id = %q, want S00001", status.Data.CHSubmissionID)
	}
	if status.Data.CHStatus == "" {
		t.Error("expected a ch_status on the filing")
	}
}

// TestE2E_CHAccounts_DryRun covers the preflight path used to integration-test
// a client before the rollout flag is enabled.
func TestE2E_CHAccounts_DryRun(t *testing.T) {
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	srv := setupCHServer(t)

	resp, err := http.Post(srv.URL+"/api/v1/filings/ch-accounts", "application/json",
		bytes.NewReader(chRequestBody(t, func(r *models.CHAccountsRequest) {
			r.DryRun = true
			r.Confirmation = ""
		})))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var created struct {
		Data models.CHAccountsCreatedResponse `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !created.Data.DryRun {
		t.Error("expected dry_run to be reported")
	}
	if created.Data.SubmissionID != "" {
		t.Errorf("dry run returned a submission number %q; it must not", created.Data.SubmissionID)
	}
}

// TestE2E_CHAccounts_RejectsInvalidRequest proves the route validates before
// anything is recorded.
func TestE2E_CHAccounts_RejectsInvalidRequest(t *testing.T) {
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	srv := setupCHServer(t)

	resp, err := http.Post(srv.URL+"/api/v1/filings/ch-accounts", "application/json",
		bytes.NewReader(chRequestBody(t, func(r *models.CHAccountsRequest) {
			r.CompanyNumber = ""
			r.CompanyAuthenticationCode = ""
		})))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}

	var out struct {
		Error *models.ApiError `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Error == nil || out.Error.Code != "validation_error" {
		t.Errorf("error = %v, want validation_error", out.Error)
	}
}
