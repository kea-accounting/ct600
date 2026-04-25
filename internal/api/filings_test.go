package api

import (
	"bytes"
	"context"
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

	apiHandler := &API{}
	apiHandler.handleCreateCT600(rec, req)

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

	apiHandler := &API{}
	apiHandler.handleCreateCT600(rec, req)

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

	apiHandler := &API{}
	apiHandler.handleCreateCT600(rec, req)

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

	apiHandler := &API{}
	apiHandler.handleCreateCT600(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"dry_run":true`)
	assert.Contains(t, rec.Body.String(), `"validation":"passed"`)
}

func Test_HandleHealth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleHealth(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"ok"`)
	assert.Contains(t, rec.Body.String(), `"version":"2.0.0"`)
}

func Test_HandleListFilings(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/filings", nil)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleListFilings(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"filings"`)
}

func Test_HandleGetFilingStatus(t *testing.T) {
	mux := http.NewServeMux()
	apiHandler := &API{}
	RegisterRoutes(mux, apiHandler)

	req := httptest.NewRequest(http.MethodGet, "/filings/fil_abc123", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `"success":true`)
	assert.Contains(t, body, `"fil_abc123"`)
	assert.Contains(t, body, `"status"`)
}

func Test_HandleListDocuments(t *testing.T) {
	mux := http.NewServeMux()
	apiHandler := &API{}
	RegisterRoutes(mux, apiHandler)

	req := httptest.NewRequest(http.MethodGet, "/filings/fil_abc123/documents", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `"success":true`)
	assert.Contains(t, body, `"fil_abc123"`)
	assert.Contains(t, body, `"documents"`)
}

func Test_CreateCT600_InvalidJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBufferString(`{invalid`))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleCreateCT600(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)
}

func Test_CreateCT600_Sandbox_DefaultCase(t *testing.T) {
	payload := []byte(`{
		"company_number": "99999999",
		"utr": "1234567890",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/ct600", bytes.NewBuffer(payload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleCreateCT600(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"status":"submitted"`)
}

func Test_CreateAccounts_DryRun(t *testing.T) {
	payload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"credentials": {},
		"dry_run": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(payload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"dry_run":true`)
	assert.Contains(t, rec.Body.String(), `"filing_type":"accounts"`)
}

func Test_CreateAccounts_Sandbox_Timeout(t *testing.T) {
	payload := []byte(`{
		"company_number": "00000004",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(payload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)
}

func Test_CreateAccounts_Live(t *testing.T) {
	payload := []byte(`{
		"company_number": "12345678",
		"period_end": "2025-03-31",
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBuffer(payload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
}

func Test_CreateAccounts_InvalidJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/filings/accounts", bytes.NewBufferString(`{bad`))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.handleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)
}

func Test_DownloadDocumentMock(t *testing.T) {
	mux := http.NewServeMux()
	apiHandler := &API{}
	RegisterRoutes(mux, apiHandler)

	req := httptest.NewRequest(http.MethodGet, "/filings/fil_123/documents/ct600_pdf", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/pdf", rec.Header().Get("Content-Type"))
	assert.Contains(t, string(rec.Body.Bytes()), "%PDF-1.")
}
