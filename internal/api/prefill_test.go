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

	req := httptest.NewRequest(http.MethodPost, "/prefill", bytes.NewBuffer(body))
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
