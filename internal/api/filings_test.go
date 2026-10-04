package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/repository"
	"kea-api/internal/service"

	"github.com/pashagolub/pgxmock/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requiredFieldsJSON satisfies every hard-validation requirement except
// company_number/utr/period, which fixtures supply individually.
const requiredFieldsJSON = `
	"declarant": {"name": "Jane Doe", "status": "Director", "date": "2025-03-31"},
	"financials": {
		"profit_and_loss": {"turnover": 50000},
		"balance_sheet": {"fixed_assets": 1000, "current_assets": 4000,
			"creditors_within_one_year": 1000, "share_capital": 1000,
			"profit_and_loss_account": 3000}
	}`

var validCT600Payload = []byte(`{
	"company_number": "12345678",
	"utr": "1234567890",
	"period": {
		"start": "2024-04-01",
		"end": "2025-03-31"
	},` + requiredFieldsJSON + `,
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
		},` + requiredFieldsJSON + `,
		"credentials": {
			"government_gateway_id": "123",
			"government_gateway_password": "456"
		}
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
		},` + requiredFieldsJSON + `,
		"credentials": {
			"government_gateway_id": "123",
			"government_gateway_password": "456"
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(magicPayload))
	req = setContext(req, true)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":false`)
}

// Sandbox envelopes carry <GatewayTest>1, which only the test gateway (ETS)
// accepts; the production gateway rejects them with HMRC Error 1001. Both
// gateways are exercised here to prove the API routes each environment to
// its own endpoint.
func Test_CreateCT600_RoutesByEnvironment(t *testing.T) {
	gatewayEnvelope := `<GovTalkMessage><Header><MessageDetails><CorrelationID>corr_1</CorrelationID><PollInterval>0</PollInterval></MessageDetails></Header><GovTalkDetails/></GovTalkMessage>`
	liveHit := make(chan []byte, 8)
	sandboxHit := make(chan []byte, 8)
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case liveHit <- body:
		default:
		}
		io.WriteString(w, gatewayEnvelope)
	}))
	defer live.Close()
	sandbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case sandboxHit <- body:
		default:
		}
		io.WriteString(w, gatewayEnvelope)
	}))
	defer sandbox.Close()

	newAPI := func() *API {
		return &API{
			Renderer:          service.NewRenderer("../../templates"),
			Store:             repository.NewMemoryFilingStore(),
			HMRCClient:        hmrc.NewClient(live.URL),
			HMRCSandboxClient: hmrc.NewClient(sandbox.URL),
		}
	}

	// Environment comes from the API-key context; credentials are supplied
	// in the payload exactly as a live submission would.
	payload := []byte(`{
	"company_number": "12345678",
	"utr": "1234567890",
	"period": {
		"start": "2024-04-01",
		"end": "2025-03-31"
	},` + requiredFieldsJSON + `,
	"credentials": {
		"government_gateway_id": "123",
		"government_gateway_password": "456"
	}
}`)

	t.Run("sandbox filing posts to the test gateway", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(payload))
		req = setContext(req, true)
		rec := httptest.NewRecorder()

		newAPI().HandleCreateCT600(rec, req)

		assert.Equal(t, http.StatusAccepted, rec.Code)
		assert.Contains(t, rec.Body.String(), "fil_sandbox_")

		select {
		case body := <-sandboxHit:
			assert.Contains(t, string(body), "<GatewayTest>1</GatewayTest>")
		case <-time.After(10 * time.Second):
			t.Fatal("test gateway never received the sandbox filing")
		}
	})

	t.Run("live filing posts to the live gateway", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(payload))
		req = setContext(req, false)
		rec := httptest.NewRecorder()

		newAPI().HandleCreateCT600(rec, req)

		assert.Equal(t, http.StatusAccepted, rec.Code)
		assert.Contains(t, rec.Body.String(), "fil_live_")

		select {
		case body := <-liveHit:
			assert.NotContains(t, string(body), "<GatewayTest>1</GatewayTest>")
		case <-time.After(10 * time.Second):
			t.Fatal("live gateway never received the live filing")
		}
	})
}

// setSessionIdentity marks the request as coming from a signed-in web session
// with the given WorkOS feature flags.
func setSessionIdentity(req *http.Request, featureFlags []string) *http.Request {
	ctx := context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "session", OrgID: "org_1", FeatureFlags: featureFlags})
	return req.WithContext(ctx)
}

func Test_CreateCT600_Sandbox_GatedByFeatureFlag(t *testing.T) {
	sandboxPayload := []byte(`{
	"company_number": "12345678",
	"utr": "1234567890",
	"period": {
		"start": "2024-04-01",
		"end": "2025-03-31"
	},` + requiredFieldsJSON + `,
	"credentials": {
		"government_gateway_id": "123",
		"government_gateway_password": "456"
	},
	"environment": "sandbox"
}`)

	t.Run("web session without the flag gets 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(sandboxPayload))
		req = setSessionIdentity(req, nil)
		rec := httptest.NewRecorder()

		apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
		apiHandler.HandleCreateCT600(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), "sandbox_not_enabled")
	})

	t.Run("web session with the flag submits to the sandbox", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(sandboxPayload))
		req = setSessionIdentity(req, []string{FeatureFlagSandboxSubmissions})
		rec := httptest.NewRecorder()

		apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
		apiHandler.HandleCreateCT600(rec, req)

		assert.Equal(t, http.StatusAccepted, rec.Code)
		assert.Contains(t, rec.Body.String(), "fil_sandbox_")
	})

	t.Run("other flags do not grant sandbox access", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(sandboxPayload))
		req = setSessionIdentity(req, []string{"some-other-flag"})
		rec := httptest.NewRecorder()

		apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
		apiHandler.HandleCreateCT600(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("flag does not gate live filings", func(t *testing.T) {
		livePayload := []byte(`{
	"company_number": "12345678",
	"utr": "1234567890",
	"period": {
		"start": "2024-04-01",
		"end": "2025-03-31"
	},` + requiredFieldsJSON + `,
	"credentials": {
		"government_gateway_id": "123",
		"government_gateway_password": "456"
	},
	"environment": "live",
	"confirmation": "FILE_LIVE"
}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(livePayload))
		req = setSessionIdentity(req, nil)
		rec := httptest.NewRecorder()

		apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
		apiHandler.HandleCreateCT600(rec, req)

		assert.Equal(t, http.StatusAccepted, rec.Code)
		assert.Contains(t, rec.Body.String(), "fil_live_")
	})
}

func Test_DryRun_CT600(t *testing.T) {
	dryRunPayload := []byte(`{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},` + requiredFieldsJSON + `,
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

	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			Ixbrl string `json:"ixbrl"`
		} `json:"data"`
	}
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	require.NoError(t, err)

	decoded, err := base64.StdEncoding.DecodeString(resp.Data.Ixbrl)
	require.NoError(t, err)
	assert.Contains(t, string(decoded), "content draft")
	assert.NotContains(t, string(decoded), "Filed successfully on")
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

func Test_CreateCT600_Validation_Error(t *testing.T) {
	// Missing required company_number and accounts/declaration fields.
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
	assert.Contains(t, rec.Body.String(), `"field":"company_number"`)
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
	periodEnd := time.Date(2025, 3, 31, 0, 0, 0, 0, time.UTC)
	hmrcStatus := "processing"
	corrID := "corr_9"
	rows := pgxmock.NewRows([]string{
		"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
		"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
		"payload", "hmrc_response", "ch_submission_id", "ch_status",
		"created_at", "updated_at",
	}).AddRow("fil_123", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
		"1234567890", &periodEnd, "sandbox", "POLLING", &hmrcStatus, &corrID,
		nil, nil, nil, nil, created, created)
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
		{"POST", "/api/v1/filings/drafts"},
		{"GET", "/api/v1/filings/{filing_id}"},
		{"DELETE", "/api/v1/filings/{filing_id}"},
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

			handler, pattern := mux.Handler(req)
			assert.NotNil(t, handler, "handler should be registered for %s %s", route.method, route.path)
			assert.NotEmpty(t, pattern, "pattern should not be empty for %s %s", route.method, route.path)
		})
	}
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

func Test_SaveDraft(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	apiHandler := &API{Store: repository.NewFilingStore()}

	body := `{"company_id":"cmp_1","company_number":"12345678","utr":"1234567890","period":{"end":"2025-03-31"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/drafts", bytes.NewBufferString(body))
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "session", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	mock.ExpectExec("INSERT INTO filings").
		WithArgs(pgxmock.AnyArg(), "ct600", "org_1", "cmp_1", "12345678", "",
			"1234567890", "2025-03-31", "live", "DRAFT", []byte(body)).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	apiHandler.HandleSaveDraft(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)
	assert.Contains(t, rec.Body.String(), `"status":"DRAFT"`)
	assert.NotContains(t, rec.Body.String(), `"filing_id":""`)
}

func Test_DeleteFiling(t *testing.T) {
	t.Run("draft is deleted", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()

		previousPool := repository.Pool
		repository.Pool = mock
		defer func() { repository.Pool = previousPool }()

		created := time.Now()
		rows := pgxmock.NewRows([]string{
			"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
			"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
			"payload", "hmrc_response", "ch_submission_id", "ch_status",
			"created_at", "updated_at",
		}).AddRow("fil_d1", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
			"1234567890", nil, "sandbox", "DRAFT", nil, nil,
			nil, nil, nil, nil, created, created)
		mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_d1").
			WillReturnRows(rows)
		mock.ExpectExec("DELETE FROM filings WHERE filing_id = \\$1 AND org_id = \\$2 AND status = 'DRAFT'").
			WithArgs("fil_d1", "org_1").
			WillReturnResult(pgxmock.NewResult("DELETE", 1))

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/filings/fil_d1", nil)
		req.SetPathValue("filing_id", "fil_d1")
		req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
		rec := httptest.NewRecorder()

		apiHandler := &API{Store: repository.NewFilingStore()}
		apiHandler.HandleDeleteFiling(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"deleted":true`)
	})

	t.Run("submitted filing is refused", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		require.NoError(t, err)
		defer mock.Close()

		previousPool := repository.Pool
		repository.Pool = mock
		defer func() { repository.Pool = previousPool }()

		created := time.Now()
		rows := pgxmock.NewRows([]string{
			"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
			"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
			"payload", "hmrc_response", "ch_submission_id", "ch_status",
			"created_at", "updated_at",
		}).AddRow("fil_s1", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
			"1234567890", nil, "sandbox", "POLLING", nil, nil,
			nil, nil, nil, nil, created, created)
		mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_s1").
			WillReturnRows(rows)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/filings/fil_s1", nil)
		req.SetPathValue("filing_id", "fil_s1")
		req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
		rec := httptest.NewRecorder()

		apiHandler := &API{Store: repository.NewFilingStore()}
		apiHandler.HandleDeleteFiling(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "not_deletable")
	})
}

func Test_SaveDraft_RedactsCredentials(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	apiHandler := &API{Store: repository.NewFilingStore()}

	body := `{"company_number":"12345678","period":{"end":"2025-03-31"},"credentials":{"government_gateway_id":"GWID","government_gateway_password":"secret"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/drafts", bytes.NewBufferString(body))
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "session", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	redacted, err := json.Marshal(map[string]json.RawMessage{
		"company_number": json.RawMessage(`"12345678"`),
		"period":         json.RawMessage(`{"end":"2025-03-31"}`),
		"credentials":    json.RawMessage(`{}`),
	})
	require.NoError(t, err)
	mock.ExpectExec("INSERT INTO filings").
		WithArgs(pgxmock.AnyArg(), "ct600", "org_1", "", "12345678", "",
			"", "2025-03-31", "live", "DRAFT", redacted).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	apiHandler.HandleSaveDraft(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func Test_GetFilingStatus_DraftCarriesSnapshot(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	created := time.Now()
	snapshot := []byte(`{"company_number":"12345678"}`)
	rows := pgxmock.NewRows([]string{
		"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
		"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
		"payload", "hmrc_response", "ch_submission_id", "ch_status",
		"created_at", "updated_at",
	}).AddRow("fil_d9", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
		"1234567890", nil, "sandbox", "DRAFT", nil, nil,
		snapshot, nil, nil, nil, created, created)
	mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
		WithArgs("fil_d9").
		WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_d9", nil)
	req.SetPathValue("filing_id", "fil_d9")
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	apiHandler := &API{Store: repository.NewFilingStore()}
	apiHandler.HandleGetFilingStatus(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"draft_data":{"company_number":"12345678"}`)
}

func Test_CreateCT600_Submitted_StoresRedactedSnapshot(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	redacted, err := json.Marshal(map[string]json.RawMessage{
		"company_number": json.RawMessage(`"12345678"`),
		"utr":            json.RawMessage(`"1234567890"`),
		"period":         json.RawMessage(`{"start":"2024-04-01","end":"2025-03-31"}`),
		"declarant":      json.RawMessage(`{"name":"Jane Doe","status":"Director","date":"2025-03-31"}`),
		"financials":     json.RawMessage(`{"profit_and_loss":{"turnover":50000},"balance_sheet":{"fixed_assets":1000,"current_assets":4000,"creditors_within_one_year":1000,"share_capital":1000,"profit_and_loss_account":3000}}`),
		"credentials":    json.RawMessage(`{}`),
	})
	require.NoError(t, err)

	mock.ExpectExec("INSERT INTO filings").
		WithArgs(pgxmock.AnyArg(), "ct600", "", "", "12345678", "",
			"1234567890", "2025-03-31", "live", "PENDING", redacted).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBuffer(validCT600Payload))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{Renderer: service.NewRenderer("../../templates"), Store: repository.NewFilingStore()}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}

func Test_GetFilingStatus_SubmittedCarriesSnapshot(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	created := time.Now()
	snapshot := []byte(`{"company_number":"12345678"}`)
	hmrcStatus := "accepted"
	corrID := "corr-1"
	rows := pgxmock.NewRows([]string{
		"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
		"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
		"payload", "hmrc_response", "ch_submission_id", "ch_status",
		"created_at", "updated_at",
	}).AddRow("fil_snap1", "ct600", "org_1", "cmp_1", "12345678", "Acme Ltd",
		"1234567890", nil, "sandbox", "ACCEPTED", &hmrcStatus, &corrID,
		snapshot, nil, nil, nil, created, created)
	mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
		WithArgs("fil_snap1").
		WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_snap1", nil)
	req.SetPathValue("filing_id", "fil_snap1")
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	apiHandler := &API{Store: repository.NewFilingStore()}
	apiHandler.HandleGetFilingStatus(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"submitted_data":{"company_number":"12345678"}`)
	assert.NotContains(t, rec.Body.String(), "draft_data")
}

func Test_HandleViewFiling(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	created := time.Now()
	payload := []byte(`{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},` + requiredFieldsJSON + `}`)

	hmrcStatus := "accepted"
	corrID := "corr-view-1"
	rows := pgxmock.NewRows([]string{
		"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
		"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
		"payload", "hmrc_response", "ch_submission_id", "ch_status",
		"created_at", "updated_at",
	}).AddRow("fil_view1", "ct600", "org_1", "", "12345678", "Acme Ltd",
		"1234567890", nil, "sandbox", "ACCEPTED", &hmrcStatus, &corrID,
		payload, nil, nil, nil, created, created)

	mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
		WithArgs("fil_view1").
		WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_view1/view", nil)
	req.SetPathValue("filing_id", "fil_view1")
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	apiHandler := &API{
		Renderer: service.NewRenderer("../../templates"),
		Store:    repository.NewFilingStore(),
	}
	apiHandler.HandleViewFiling(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			FilingID   string `json:"filing_id"`
			FilingType string `json:"filing_type"`
			Ixbrl      string `json:"ixbrl"`
		} `json:"data"`
	}
	err = json.Unmarshal(rec.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "fil_view1", resp.Data.FilingID)
	assert.Equal(t, "ct600", resp.Data.FilingType)
	assert.NotEmpty(t, resp.Data.Ixbrl)

	decoded, err := base64.StdEncoding.DecodeString(resp.Data.Ixbrl)
	require.NoError(t, err)
	assert.Contains(t, string(decoded), "Acme Ltd")
	assert.Contains(t, string(decoded), "Filed successfully on "+created.UTC().Format("02 January 2006"))
	assert.NotContains(t, string(decoded), "content draft")
}

func Test_HandleViewFiling_AccountsType(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	created := time.Now()
	payload := []byte(`{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},` + requiredFieldsJSON + `}`)

	hmrcStatus := "accepted"
	corrID := "corr-view-accounts"

	t.Run("accounts type with include_pl=true includes Profit and Loss section", func(t *testing.T) {
		rows := pgxmock.NewRows([]string{
			"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
			"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
			"payload", "hmrc_response", "ch_submission_id", "ch_status",
			"created_at", "updated_at",
		}).AddRow("fil_acc1", "ct600", "org_1", "", "12345678", "Acme Ltd",
			"1234567890", nil, "sandbox", "ACCEPTED", &hmrcStatus, &corrID,
			payload, nil, nil, nil, created, created)

		mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_acc1").
			WillReturnRows(rows)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_acc1/view?type=accounts&include_pl=true", nil)
		req.SetPathValue("filing_id", "fil_acc1")
		req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
		rec := httptest.NewRecorder()

		apiHandler := &API{
			Renderer: service.NewRenderer("../../templates"),
			Store:    repository.NewFilingStore(),
		}
		apiHandler.HandleViewFiling(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				Ixbrl string `json:"ixbrl"`
			} `json:"data"`
		}
		err = json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)

		decoded, err := base64.StdEncoding.DecodeString(resp.Data.Ixbrl)
		require.NoError(t, err)
		assert.Contains(t, string(decoded), "Profit and Loss Account")
		assert.Contains(t, string(decoded), "Balance sheet")
		assert.NotContains(t, string(decoded), "CT600")
	})

	t.Run("accounts type with include_pl=false excludes Profit and Loss section", func(t *testing.T) {
		rows := pgxmock.NewRows([]string{
			"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
			"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
			"payload", "hmrc_response", "ch_submission_id", "ch_status",
			"created_at", "updated_at",
		}).AddRow("fil_acc2", "ct600", "org_1", "", "12345678", "Acme Ltd",
			"1234567890", nil, "sandbox", "ACCEPTED", &hmrcStatus, &corrID,
			payload, nil, nil, nil, created, created)

		mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
			WithArgs("fil_acc2").
			WillReturnRows(rows)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_acc2/view?type=accounts&include_pl=false", nil)
		req.SetPathValue("filing_id", "fil_acc2")
		req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
		rec := httptest.NewRecorder()

		apiHandler := &API{
			Renderer: service.NewRenderer("../../templates"),
			Store:    repository.NewFilingStore(),
		}
		apiHandler.HandleViewFiling(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				Ixbrl string `json:"ixbrl"`
			} `json:"data"`
		}
		err = json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)

		decoded, err := base64.StdEncoding.DecodeString(resp.Data.Ixbrl)
		require.NoError(t, err)
		assert.NotContains(t, string(decoded), "Profit and Loss Account")
		assert.Contains(t, string(decoded), "Balance sheet")
		assert.NotContains(t, string(decoded), "CT600")
	})
}

func Test_HandleViewFiling_Draft_ShowsWatermark(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	previousPool := repository.Pool
	repository.Pool = mock
	defer func() { repository.Pool = previousPool }()

	created := time.Now()
	payload := []byte(`{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},` + requiredFieldsJSON + `}`)

	rows := pgxmock.NewRows([]string{
		"filing_id", "type", "org_id", "company_id", "company_number", "company_name",
		"utr", "period_end", "environment", "status", "hmrc_status", "hmrc_correlation_id",
		"payload", "hmrc_response", "ch_submission_id", "ch_status",
		"created_at", "updated_at",
	}).AddRow("fil_draft1", "ct600", "org_1", "", "12345678", "Acme Ltd",
		"1234567890", nil, "sandbox", "DRAFT", nil, nil,
		payload, nil, nil, nil, created, created)

	mock.ExpectQuery("SELECT .* FROM filings WHERE filing_id = \\$1").
		WithArgs("fil_draft1").
		WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings/fil_draft1/view", nil)
	req.SetPathValue("filing_id", "fil_draft1")
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_1"}))
	rec := httptest.NewRecorder()

	apiHandler := &API{
		Renderer: service.NewRenderer("../../templates"),
		Store:    repository.NewFilingStore(),
	}
	apiHandler.HandleViewFiling(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			Ixbrl string `json:"ixbrl"`
		} `json:"data"`
	}
	err = json.Unmarshal(rec.Body.Bytes(), &resp)
	require.NoError(t, err)

	decoded, err := base64.StdEncoding.DecodeString(resp.Data.Ixbrl)
	require.NoError(t, err)
	assert.Contains(t, string(decoded), "content draft")
	assert.NotContains(t, string(decoded), "Filed successfully on")
}

func Test_CreateCT600_DryRun_RendersCompanyAddress(t *testing.T) {
	memCompanies := repository.NewMemoryCompanyStore()
	memCompanies.SeedMockData("org_test")

	payload := `{
		"company_id": "cmp_mock_1",
		"company_number": "12345678",
		"utr": "1234567890",
		"dry_run": true,
		"period": {
			"start": "2024-04-01",
			"end": "2025-03-31"
		},
		"credentials": {
			"government_gateway_id": "123",
			"government_gateway_password": "456"
		},
		"declarant": {"name": "Jane Doe", "status": "Director", "date": "2025-03-31"},
		"financials": {
			"profit_and_loss": {"turnover": 50000},
			"balance_sheet": {
				"fixed_assets": 1000,
				"current_assets": 4000,
				"creditors_within_one_year": 1000,
				"share_capital": 1000,
				"profit_and_loss_account": 3000
			}
		}
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", bytes.NewBufferString(payload))
	req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, &Identity{Kind: "api_key", OrgID: "org_test"}))
	req = setContext(req, false)
	rec := httptest.NewRecorder()

	apiHandler := &API{
		Renderer:  service.NewRenderer("../../templates"),
		Companies: memCompanies,
	}
	apiHandler.HandleCreateCT600(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			DryRun bool   `json:"dry_run"`
			IXBRL  string `json:"ixbrl"`
		} `json:"data"`
	}
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.True(t, resp.Success)

	// Decode base64 ixbrl and check address rendered from seeded company (12 Foundry Road, Sheffield, S3 8AL)
	decoded, err := base64.StdEncoding.DecodeString(resp.Data.IXBRL)
	require.NoError(t, err)
	assert.Contains(t, string(decoded), "12 Foundry Road")
	assert.Contains(t, string(decoded), "Sheffield")
	assert.Contains(t, string(decoded), "S3 8AL")
}
