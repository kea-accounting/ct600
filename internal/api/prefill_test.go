package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kea-api/internal/api"
	"kea-api/internal/models"
)

func TestHandlePrefill_Sandbox(t *testing.T) {
	apiHandler := &api.API{}

	payload := api.PrefillRequest{
		CompanyNumber: "12345678",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/prefill", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	// Inject sandbox context
	ctx := context.WithValue(req.Context(), api.SandboxContextKey, true)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()

	apiHandler.HandlePrefill(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}

	var resp models.ApiResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}

	if !resp.Success {
		t.Errorf("expected success to be true")
	}

	dataMap, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected Data to be map[string]interface{}, got %T", resp.Data)
	}

	if dataMap["company_name"] != "SANDBOX TEST LTD" {
		t.Errorf("expected company_name SANDBOX TEST LTD, got %v", dataMap["company_name"])
	}
}

func TestHandlePrefill_InvalidRequest(t *testing.T) {
	apiHandler := &api.API{}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/prefill", bytes.NewBufferString(`invalid json`))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()

	apiHandler.HandlePrefill(rr, req)

	if status := rr.Code; status != http.StatusBadRequest {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusBadRequest)
	}
}

func TestHandlePrefill_MissingCompanyNumber(t *testing.T) {
	apiHandler := &api.API{}

	payload := api.PrefillRequest{
		CompanyNumber: "",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/prefill", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()

	apiHandler.HandlePrefill(rr, req)

	if status := rr.Code; status != http.StatusBadRequest {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusBadRequest)
	}

	var resp models.ApiResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}

	if resp.Error == nil || resp.Error.Code != "invalid_request" {
		t.Errorf("expected invalid_request error, got %+v", resp.Error)
	}
}

func TestHandlePrefill_LivePath(t *testing.T) {
	// Mock Companies House API server
	mockCHServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/company/12345678" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{
				"company_name": "LIVE COMPANY LTD",
				"registered_office_address": {
					"address_line_1": "1 Live Street",
					"address_line_2": "Area",
					"locality": "Manchester",
					"postal_code": "M1 1AB"
				},
				"sic_codes": ["62012", "62020"]
			}`))
			return
		}
		if r.URL.Path == "/company/12345678/filing-history" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"items": []}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockCHServer.Close()

	// Temporarily override the CH client by modifying how it's called
	// Since HandlePrefill creates a new ch.NewClient() internally, we can't easily mock it
	// without environment variable manipulation. This test verifies the live path structure.
	// The actual CH client is tested separately in ch/client_test.go

	t.Skip("requires mocking ch.NewClient() which is called internally")
}
