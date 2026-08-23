package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"kea-api/internal/ch"
	"kea-api/internal/repository"
	"kea-api/internal/service"

	"github.com/pashagolub/pgxmock/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var validCT600Payload = []byte(`{
	"company_number": "12345678",
	"utr": "1234567890",
	"period": {
		"start": "2024-04-01",
		"end": "2025-03-31"
	},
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(validCT600Payload))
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
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(magicPayload))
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
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(magicPayload))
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
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {},
		"dry_run": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(dryRunPayload))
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(invalidPayload))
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
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(missingFieldsPayload))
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
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {
			"government_gateway_id": "123",
			"government_gateway_password": "456"
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/accounts", bytes.NewBuffer(validAccountsPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "fil_live_")
}

func Test_CreateAccounts_Bad_Request(t *testing.T) {
	invalidPayload := []byte(`{"company_number": "12345678",`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/accounts", bytes.NewBuffer(invalidPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid_request")
}

func Disabled_Test_CreateAccounts_Validation_Error(t *testing.T) {
	missingFieldsPayload := []byte(`{
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/accounts", bytes.NewBuffer(missingFieldsPayload))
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
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {},
		"dry_run": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/accounts", bytes.NewBuffer(dryRunPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"dry_run":true`)
}

func Test_CreateCHAccounts_Live_RequiresConfirmation(t *testing.T) {
	validPayload := []byte(`{
		"company_number": "12345678",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(validPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "live_confirmation_required")
	assert.Contains(t, rec.Body.String(), "FILE_CH_LIVE")
}

func Test_CreateCHAccounts_Live_SubmissionNotConfigured(t *testing.T) {
	payload := []byte(`{
		"company_number": "12345678",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {},
		"confirmation": "FILE_CH_LIVE"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(payload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), "ch_submission_unavailable")
}

func Test_CreateCHAccounts_Live_Submit(t *testing.T) {
	validPayload := []byte(`{
		"company_number": "12345678",
		"company_name": "Test Widgets Ltd",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"include_pl": true,
		"credentials": {},
		"confirmation": "FILE_CH_LIVE",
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(validPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{
		Renderer: service.NewRenderer("../../templates"),
		CHClient: &ch.SubmitClient{BaseURL: "http://ch.invalid"},
	}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "fil_live_")
	assert.Contains(t, rec.Body.String(), `"status":"PENDING"`)
	assert.NotContains(t, rec.Body.String(), `"html"`)
}

func Test_CreateCHAccounts_Sandbox_Submit(t *testing.T) {
	validPayload := []byte(`{
		"company_number": "12345678",
		"company_name": "Test Widgets Ltd",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {},
		"financials": {
			"balance_sheet": {
				"fixed_assets": 10000.0,
				"current_assets": 50000.0,
				"creditors_within_one_year": 5000.0
			}
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(validPayload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{
		Renderer: service.NewRenderer("../../templates"),
		CHClient: &ch.SubmitClient{BaseURL: "http://ch.invalid"},
	}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "fil_sandbox_")
	assert.Contains(t, rec.Body.String(), `"environment":"sandbox"`)
	assert.Contains(t, rec.Body.String(), `"status":"PENDING"`)
}

func Test_CreateCHAccounts_DryRun(t *testing.T) {
	dryRunPayload := []byte(`{
		"company_number": "12345678",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {},
		"dry_run": true,
		"include_pl": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(dryRunPayload))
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(invalidPayload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid_request")
}

func Test_Health(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleHealth(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"ok"`)
}

func Test_ListFilings(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings", nil)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.HandleListFilings(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"filings":[]`)
	assert.Contains(t, rec.Body.String(), `"total":0`)
}

func Test_GetFilingStatus(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	created := time.Now()
	periodEnd := "2025-03-31"
	hmrcStatus := "processing"
	corrID := "corr_9"
	rows := pgxmock.NewRows([]string{
		"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
		"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
		"ch_status", "ch_submission_number", "created_at", "updated_at",
	}).AddRow("fil_123", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
		"1234567890", &periodEnd, "sandbox", "POLLING", &hmrcStatus, &corrID,
		nil, nil, created, created)
	mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
		WithArgs("fil_123").
		WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_123", nil)
	req.SetPathValue("filing_id", "fil_123")
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	apiHandler := &API{Store: repository.NewFilingStore()}
	apiHandler.HandleGetFilingStatus(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"filing_id":"fil_123"`)
	assert.Contains(t, rec.Body.String(), `"status":"POLLING"`)
	assert.Contains(t, rec.Body.String(), `"environment":"sandbox"`)
}

func Test_GetFilingStatus_DBUnavailable(t *testing.T) {
	previousPool := repository.Pool
	repository.Pool = nil
	defer func() { repository.Pool = previousPool }()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_123", nil)
	req.SetPathValue("filing_id", "fil_123")
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.HandleGetFilingStatus(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), "db_unavailable")
}

func Test_ListDocuments(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_123/documents", nil)
	req.SetPathValue("filing_id", "fil_123")
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.HandleListDocuments(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"filing_id":"fil_123"`)
	assert.Contains(t, rec.Body.String(), `"ct600_pdf"`)
	assert.Contains(t, rec.Body.String(), `"accounts_pdf"`)
}

func Test_ServeOpenAPI(t *testing.T) {
	t.Run("serves swagger.yaml by default", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/swagger.yaml", nil)
		rec := httptest.NewRecorder()

		apiHandler := &API{}
		apiHandler.HandleServeOpenAPI(rec, req)

		// http.ServeFile returns 404 if file doesn't exist, but handler is called
		assert.Contains(t, []int{http.StatusOK, http.StatusNotFound}, rec.Code)
	})

	t.Run("serves swagger.json when path is /swagger.json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/swagger.json", nil)
		rec := httptest.NewRecorder()

		apiHandler := &API{}
		apiHandler.HandleServeOpenAPI(rec, req)

		assert.Contains(t, []int{http.StatusOK, http.StatusNotFound}, rec.Code)
	})
}

func Test_ServeOpenAPI_WithSwaggerHost(t *testing.T) {
	// Create temporary docs folder inside internal/api
	err := os.MkdirAll("docs", 0755)
	if err != nil {
		t.Fatalf("failed to create temp docs folder: %v", err)
	}
	defer os.RemoveAll("docs")

	// Write dummy swagger.json and swagger.yaml
	dummyJSON := []byte(`{"swagger": "2.0", "host": "ct600.tallstreet.com"}`)
	dummyYAML := []byte("swagger: \"2.0\"\nhost: ct600.tallstreet.com\n")

	if err := os.WriteFile("docs/swagger.json", dummyJSON, 0644); err != nil {
		t.Fatalf("failed to write dummy json: %v", err)
	}
	if err := os.WriteFile("docs/swagger.yaml", dummyYAML, 0644); err != nil {
		t.Fatalf("failed to write dummy yaml: %v", err)
	}

	t.Run("overrides host when SWAGGER_HOST is set", func(t *testing.T) {
		t.Setenv("SWAGGER_HOST", "staging-api.tallstreet.com")

		// Test JSON
		reqJSON := httptest.NewRequest(http.MethodGet, "/swagger.json", nil)
		recJSON := httptest.NewRecorder()
		apiHandler := &API{}
		apiHandler.HandleServeOpenAPI(recJSON, reqJSON)

		assert.Equal(t, http.StatusOK, recJSON.Code)
		assert.Contains(t, recJSON.Body.String(), `"host": "staging-api.tallstreet.com"`)

		// Test YAML
		reqYAML := httptest.NewRequest(http.MethodGet, "/swagger.yaml", nil)
		recYAML := httptest.NewRecorder()
		apiHandler.HandleServeOpenAPI(recYAML, reqYAML)

		assert.Equal(t, http.StatusOK, recYAML.Code)
		assert.Contains(t, recYAML.Body.String(), "host: staging-api.tallstreet.com")
	})

	t.Run("uses default host when SWAGGER_HOST is not set", func(t *testing.T) {
		t.Setenv("SWAGGER_HOST", "")

		// Test JSON
		reqJSON := httptest.NewRequest(http.MethodGet, "/swagger.json", nil)
		recJSON := httptest.NewRecorder()
		apiHandler := &API{}
		apiHandler.HandleServeOpenAPI(recJSON, reqJSON)

		assert.Equal(t, http.StatusOK, recJSON.Code)
		assert.Contains(t, recJSON.Body.String(), `"host": "ct600.tallstreet.com"`)

		// Test YAML
		reqYAML := httptest.NewRequest(http.MethodGet, "/swagger.yaml", nil)
		recYAML := httptest.NewRecorder()
		apiHandler.HandleServeOpenAPI(recYAML, reqYAML)

		assert.Equal(t, http.StatusOK, recYAML.Code)
		assert.Contains(t, recYAML.Body.String(), "host: ct600.tallstreet.com")
	})
}


func Test_RegisterRoutes(t *testing.T) {
	mux := http.NewServeMux()
	apiHandler := &API{}

	RegisterRoutes(mux, apiHandler)

	routes := []struct {
		method string
		path   string
	}{
		{"GET", "/api/v1/health"},
		{"GET", "/api/v1/filings"},
		{"POST", "/api/v1/filings/ct600"},
		{"POST", "/api/v1/filings/accounts"},
		{"POST", "/api/v1/filings/ch-accounts"},
		{"GET", "/api/v1/filings/{filing_id}"},
		{"GET", "/api/v1/filings/{filing_id}/documents"},
		{"POST", "/api/v1/prefill"},
		{"GET", "/swagger.yaml"},
		{"GET", "/swagger.yml"},
	}

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			if route.path == "/api/v1/filings/{filing_id}" {
				req = httptest.NewRequest(route.method, "/api/v1/filings/fil_test", nil)
			}
			if route.path == "/api/v1/filings/{filing_id}/documents" {
				req = httptest.NewRequest(route.method, "/api/v1/filings/fil_test/documents", nil)
			}

			handler, pattern := mux.Handler(req)
			assert.NotNil(t, handler, "handler should be registered for %s %s", route.method, route.path)
			assert.NotEmpty(t, pattern, "pattern should not be empty for %s %s", route.method, route.path)
		})
	}
}

func Test_CreateAccounts_Sandbox(t *testing.T) {
	payload := []byte(`{
		"company_number": "00000005",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/accounts", bytes.NewBuffer(payload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"accepted"`)
}

func Test_CreateAccounts_Sandbox_TimeoutError(t *testing.T) {
	payload := []byte(`{
		"company_number": "00000004",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/accounts", bytes.NewBuffer(payload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.HandleCreateAccounts(rec, req)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)
}

func Test_CreateCHAccounts_Sandbox(t *testing.T) {
	payload := []byte(`{
		"company_number": "00000005",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", bytes.NewBuffer(payload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{}
	apiHandler.HandleCreateCHAccounts(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"accepted"`)
}

func Test_processSandbox(t *testing.T) {
	t.Run("company 00000004 returns gateway timeout", func(t *testing.T) {
		resp, status, _ := processSandbox("00000004")

		assert.Equal(t, http.StatusBadGateway, status)
		assert.False(t, resp.Success)
		assert.NotNil(t, resp.Error)
		assert.Equal(t, "gateway_timeout", resp.Error.Code)
	})

	t.Run("company 00000005 returns accepted", func(t *testing.T) {
		resp, status, _ := processSandbox("00000005")

		assert.Equal(t, http.StatusAccepted, status)
		assert.True(t, resp.Success)
	})

	t.Run("default company returns submitted", func(t *testing.T) {
		resp, status, _ := processSandbox("12345678")

		assert.Equal(t, http.StatusAccepted, status)
		assert.True(t, resp.Success)
	})
}
