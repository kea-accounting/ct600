package api

import (
	"bytes"
	"context"
	"kea-api/internal/service"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

var validCT600Payload = []byte(`{
	"company_number": "12345678",
	"utr": "1234567890",
	"period_end": "2025-03-31",
	"credentials": {
		"government_gateway_id": "123",
		"government_gateway_password": "456"
	}
}`)

func setContext(req *http.Request, isSandbox bool) *http.Request {
	ctx := context.WithValue(req.Context(), SandboxContextKey, isSandbox)
	return req.WithContext(ctx)
}

func Test_CreateCT600_Live(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(validCT600Payload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code, "Expected HTTP 202 Accepted")
	assert.Contains(t, rec.Body.String(), "fil_live_")
}

func Test_CreateCT600_Sandbox_AcceptedImmediate(t *testing.T) {
	magicPayload := []byte(`{
		"company_number": "00000005",
		"utr": "1234567890",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(magicPayload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"accepted"`)
}

func Test_CreateCT600_Sandbox_TimeoutError(t *testing.T) {
	magicPayload := []byte(`{
		"company_number": "00000004",
		"utr": "1234567890",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(magicPayload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)
}

func Test_DryRun_CT600(t *testing.T) {
	dryRunPayload := []byte(`{
		"company_number": "12345678",
		"utr": "1234567890",
		"period_end": "2025-03-31",
		"credentials": {},
		"dry_run": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(dryRunPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"dry_run":true`)
	assert.Contains(t, rec.Body.String(), `"validation":"passed"`)
}

func Test_CreateCT600_Bad_Request(t *testing.T) {
	// Invalid JSON payload
	invalidPayload := []byte(`{"company_number": "12345678", "utr": "1234567890",`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(invalidPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid_request")
}

func Disabled_Test_CreateCT600_Validation_Error(t *testing.T) {
	// Missing required company_number
	missingFieldsPayload := []byte(`{
		"utr": "1234567890",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(missingFieldsPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "validation_error")
}

func Test_CreateAccounts_Live(t *testing.T) {
	validAccountsPayload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"credentials": {
			"government_gateway_id": "123",
			"government_gateway_password": "456"
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(validAccountsPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "fil_live_")
}

func Test_CreateAccounts_Bad_Request(t *testing.T) {
	invalidPayload := []byte(`{"company_number": "12345678",`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(invalidPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid_request")
}

func Disabled_Test_CreateAccounts_Validation_Error(t *testing.T) {
	missingFieldsPayload := []byte(`{
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(missingFieldsPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "validation_error")
}

func Test_CreateAccounts_DryRun(t *testing.T) {
	dryRunPayload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"credentials": {},
		"dry_run": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(dryRunPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"dry_run":true`)
}

func Test_CreateCHAccounts_Live(t *testing.T) {
	validPayload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ch-accounts", bytes.NewBuffer(validPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "fil_live_ch_")
}

func Test_CreateCHAccounts_Live_WithPL(t *testing.T) {
	validPayload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"include_pl": true,
		"credentials": {},
		"financials": {
			"profit_and_loss": {
				"turnover": 100000.0,
				"staff_costs": 30000.0,
				"other_operating_expenses": 20000.0
			},
			"balance_sheet": {
				"fixed_assets": 10000.0,
				"current_assets": 50000.0,
				"creditors_within_one_year": 5000.0
			}
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ch-accounts", bytes.NewBuffer(validPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "fil_live_ch_")
	assert.Contains(t, rec.Body.String(), "html")
}

func Test_CreateCHAccounts_DryRun(t *testing.T) {
	dryRunPayload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"credentials": {},
		"dry_run": true,
		"include_pl": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ch-accounts", bytes.NewBuffer(dryRunPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"dry_run":true`)
	assert.Contains(t, rec.Body.String(), `"filing_type":"ch-accounts"`)
	assert.Contains(t, rec.Body.String(), `"include_pl":true`)
}

func Test_CreateCHAccounts_Bad_Request(t *testing.T) {
	invalidPayload := []byte(`{"company_number": "12345678",`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ch-accounts", bytes.NewBuffer(invalidPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid_request")
}

func Test_Health(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleHealth(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"ok"`)
}
