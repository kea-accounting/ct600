package e2e_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kea-api/internal/api"
	"kea-api/internal/service"
)

func setupTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	templateDir := "../../templates"
	if _, err := os.Stat(templateDir); os.IsNotExist(err) {
		templateDir = "templates"
	}

	apiHandler := &api.API{
		Renderer: service.NewRenderer(templateDir),
	}

	mux := http.NewServeMux()
	api.RegisterRoutes(mux, apiHandler)

	handler := api.ApiKeyMiddleware(nil)(mux)
	handler = api.IdempotencyMiddleware(handler)

	return httptest.NewServer(handler)
}

// requireOK fails immediately on a non-200, including the response body.
// Asserting the status and then carrying on leaves the failure to surface as a
// nil type assertion on an error payload several lines later, which panics the
// whole test binary and hides what the server actually said.
func requireOK(t *testing.T, resp *http.Response, body []byte) {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got HTTP %d %s, want 200; response body: %s",
			resp.StatusCode, http.StatusText(resp.StatusCode), body)
	}
}

// responseData unwraps the standard {"success":bool,"data":{...}} envelope,
// reporting the offending body rather than panicking on a missing field.
func responseData(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &result),
		"response is not JSON; body: %s", body)

	success, ok := result["success"].(bool)
	require.True(t, ok, "response has no boolean 'success'; body: %s", body)
	require.True(t, success, "response reported failure; body: %s", body)

	data, ok := result["data"].(map[string]interface{})
	require.True(t, ok, "response has no 'data' object; body: %s", body)
	return data
}

// stringField pulls a string out of the data object, reporting the body if the
// field is absent or of the wrong type.
func stringField(t *testing.T, data map[string]interface{}, key string, body []byte) string {
	t.Helper()
	value, ok := data[key].(string)
	require.True(t, ok, "response field %q missing or not a string; body: %s", key, body)
	return value
}

func TestE2E_Health_ReturnsOK(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/v1/health")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"status":"ok"`)
}

func TestE2E_Prefill_ReturnsPrefilledData(t *testing.T) {
	apiHandler := &api.API{}

	payload := `{"company_number": "12345678"}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/prefill", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), api.SandboxContextKey, true)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()

	apiHandler.HandlePrefill(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	bodyStr := rr.Body.String()
	assert.Contains(t, bodyStr, `"success":true`)
	assert.Contains(t, bodyStr, "SANDBOX TEST LTD")
	assert.Contains(t, bodyStr, "1 Sandbox Lane")
}

func TestE2E_CT600DryRun_ReturnsIXBRL(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	os.Setenv("KEA_TEST_KEY", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")
	defer os.Unsetenv("KEA_TEST_KEY")

	payload := `{
		"company_number": "99887766",
		"utr": "9876543210",
		"dry_run": true,
		"period": {
			"start": "2024-01-01",
			"end": "2024-12-31"
		},
		"declarant": {"name": "John Smith", "status": "Director", "date": "2024-12-31"},
		"financials": {
			"profit_and_loss": {"turnover": 500000},
			"balance_sheet": {
				"fixed_assets": 100000,
				"current_assets": 200000,
				"creditors_within_one_year": 50000,
				"share_capital": 1000,
				"profit_and_loss_account": 249000
			}
		},
		"ct600": {
			"company_info": {
				"company_name": "Test Corp Ltd",
				"type_of_company": "Private limited by shares"
			},
			"income": {
				"turnover_from_trade": 500000,
				"bank_interest_and_non_trading_profits": 5000
			},
			"chargeable_gains": {
				"gross_chargeable_gains": 0,
				"allowable_losses_including_brought_forward": 0
			},
			"deductions_and_reliefs": {
				"qualifying_donations": 5000
			},
			"capital_allowances": {
				"annual_investment_allowance": 10000,
				"machinery_and_plant_main_pool_allowance": 10000
			},
			"declaration": {
				"name": "John Smith",
				"company_name": "Test Corp Ltd",
				"date": "2025-06-01"
			}
		}
	}`

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/filings/ct600", strings.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	requireOK(t, resp, body)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

	data := responseData(t, body)
	dryRun, ok := data["dry_run"].(bool)
	require.True(t, ok, "dry_run should be a boolean; body: %s", body)
	assert.True(t, dryRun)
	assert.Equal(t, "ct600", data["filing_type"])

	ixbrlBase64 := stringField(t, data, "ixbrl", body)

	ixbrlBytes, err := base64.StdEncoding.DecodeString(ixbrlBase64)
	require.NoError(t, err)
	ixbrlStr := string(ixbrlBytes)

	assert.Contains(t, ixbrlStr, "Test Corp Ltd")
	assert.Contains(t, ixbrlStr, "99887766")
	assert.Contains(t, ixbrlStr, "9876543210")
}

func TestE2E_CT600DryRun_ContainsIXBRLTags(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	os.Setenv("KEA_TEST_KEY", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")
	defer os.Unsetenv("KEA_TEST_KEY")

	payload := `{
		"company_number": "11223344",
		"utr": "1122334455",
		"dry_run": true,
		"period": {
			"start": "2024-01-01",
			"end": "2024-12-31"
		},
		"declarant": {"name": "Jane Roe", "status": "Director", "date": "2024-12-31"},
		"financials": {
			"profit_and_loss": {"turnover": 100000},
			"balance_sheet": {"fixed_assets": 10000}
		},
		"ct600": {
			"company_info": {
				"company_name": "IXBRL Test Ltd"
			},
			"income": {
				"turnover_from_trade": 100000
			},
			"declaration": {
				"name": "Jane Roe",
				"date": "2025-06-01"
			}
		}
	}`

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/filings/ct600", strings.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	requireOK(t, resp, body)

	data := responseData(t, body)
	ixbrlBase64 := stringField(t, data, "ixbrl", body)

	ixbrlBytes, err := base64.StdEncoding.DecodeString(ixbrlBase64)
	require.NoError(t, err)
	ixbrlStr := string(ixbrlBytes)

	assert.Contains(t, ixbrlStr, "xmlns:ix=")
	assert.Contains(t, ixbrlStr, "ix:nonFraction")
	assert.Contains(t, ixbrlStr, "ix:nonNumeric")
	assert.Contains(t, ixbrlStr, "xbrli:context")
	assert.Contains(t, ixbrlStr, "xbrli:unit")
	assert.Contains(t, ixbrlStr, "https://xbrl.frc.org.uk/FRS-102/2026-01-01/FRS-102-2026-01-01.xsd")
}

func TestE2E_CT600DryRun_InvalidJSON(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	os.Setenv("KEA_TEST_KEY", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")
	defer os.Unsetenv("KEA_TEST_KEY")

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/filings/ct600", strings.NewReader(`{invalid json}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"success":false`)
}
