package e2e_test

import (
	"context"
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

	handler := api.ApiKeyMiddleware(mux)
	handler = api.IdempotencyMiddleware(handler)

	return httptest.NewServer(handler)
}

func TestE2E_PreviewAccounts_ReturnsHTMLWithExpectedData(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/preview/accounts")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/xhtml+xml; charset=utf-8", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "Acme Widgets Limited")
	assert.Contains(t, bodyStr, "12345678")
	assert.Contains(t, bodyStr, "1234567890")
	assert.Contains(t, bodyStr, "10 Commerce Street")
	assert.Contains(t, bodyStr, "Manchester")
	assert.Contains(t, bodyStr, "M1 1AA")
	assert.Contains(t, bodyStr, "Manufacture and sale of industrial widgets")
	assert.Contains(t, bodyStr, "Jane Doe")
	assert.Contains(t, bodyStr, "01 January 2024")
	assert.Contains(t, bodyStr, "31 December 2024")
	assert.Contains(t, bodyStr, "250,000")
	assert.Contains(t, bodyStr, "120,500")
	assert.Contains(t, bodyStr, "190,000")
	assert.Contains(t, bodyStr, "124,500")
}

func TestE2E_PreviewAccounts_ContainsIXBRLTags(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/preview/accounts")
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "xmlns:ix=")
	assert.Contains(t, bodyStr, "ix:nonFraction")
	assert.Contains(t, bodyStr, "ix:nonNumeric")
	assert.Contains(t, bodyStr, "xbrli:context")
	assert.Contains(t, bodyStr, "xbrli:unit")
}

func TestE2E_PreviewAccounts_ContainsFRC2024SchemaRef(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/preview/accounts")
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "https://xbrl.frc.org.uk/FRS-102/2024-01-01/FRS-102-2024-01-01.xsd")
	assert.Contains(t, bodyStr, "https://www.hmrc.gov.uk/schemas/ct/comp/2024-01-01/ct-comp-2024.xsd")
	assert.Contains(t, bodyStr, "https://xbrl.frc.org.uk/dpl/2024-01-01/dpl-2024-01-01.xsd")
}

func TestE2E_PreviewCHAccounts_ReturnsHTMLWithExpectedData(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	os.Setenv("KEA_TEST_KEY", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")
	defer os.Unsetenv("KEA_TEST_KEY")

	req, err := http.NewRequest(http.MethodGet, server.URL+"/preview/ch-accounts", nil)
	require.NoError(t, err)
	req.Header.Set("X-API-Key", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/xhtml+xml; charset=utf-8", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "Acme Widgets Limited")
	assert.Contains(t, bodyStr, "12345678")
	assert.Contains(t, bodyStr, "250,000")
	assert.Contains(t, bodyStr, "190,000")
}

func TestE2E_PreviewCHAccounts_ExcludePL(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	os.Setenv("KEA_TEST_KEY", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")
	defer os.Unsetenv("KEA_TEST_KEY")

	req, err := http.NewRequest(http.MethodGet, server.URL+"/preview/ch-accounts?include_pl=false", nil)
	require.NoError(t, err)
	req.Header.Set("X-API-Key", "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "Acme Widgets Limited")
	assert.Contains(t, bodyStr, "190,000")
}

func TestE2E_PreviewCHAccounts_RequiresAuth(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/preview/ch-accounts")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestE2E_Health_ReturnsOK(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/health")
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

	req := httptest.NewRequest(http.MethodPost, "/prefill", strings.NewReader(payload))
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

func TestE2E_PreviewIXBRL_ReturnsIXBRLFromJSON(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	payload := `{
		"company_name": "Test Corp Ltd",
		"company_number": "99887766",
		"utr": "9876543210",
		"filed_at": "2025-06-01",
		"approval_date": "1 June 2025",
		"address": {
			"line1": "42 Test Avenue",
			"city": "Birmingham",
			"postal_code": "B1 1BB"
		},
		"principal_activities": "Software development",
		"director_name": "John Smith",
		"director_status": "Director",
		"dates": {
			"period_start": "2024-01-01",
			"period_end": "2024-12-31",
			"prior_year_start": "2023-01-01",
			"prior_year_end": "2023-12-31",
			"period_start_short": "1.1.24",
			"period_end_short": "31.12.24",
			"period_start_long": "01 January 2024",
			"period_end_long": "31 December 2024",
			"period_end_en": "31 December 2024",
			"period_start_slash": "01/01/2024",
			"period_end_slash": "31/12/2024",
			"current_year": "2024",
			"prior_year": "2023"
		},
		"pl": {
			"turnover": 500000,
			"other_income": 10000,
			"staff_costs": 200000,
			"other_operating_expenses": 100000,
			"tax_charge": 30000,
			"profit_for_period": 180000
		},
		"pl_prior": {
			"turnover": 450000,
			"other_income": 8000,
			"staff_costs": 180000,
			"other_operating_expenses": 90000,
			"tax_charge": 27000,
			"profit_for_period": 161000
		},
		"bs": {
			"fixed_assets": 75000,
			"current_assets": 300000,
			"creditors_within_one_year": 50000,
			"net_current_assets": 250000,
			"total_net_assets": 325000,
			"total_equity": 325000
		},
		"bs_prior": {
			"fixed_assets": 80000,
			"current_assets": 280000,
			"creditors_within_one_year": 60000,
			"net_current_assets": 220000,
			"total_net_assets": 300000,
			"total_equity": 300000
		},
		"average_employees": 15,
		"off_balance_sheet_disclosure": "No",
		"comp": {
			"gross_profit": 400000,
			"interest_received": 5000,
			"directors_pension": 20000,
			"directors_remuneration": 80000,
			"bank_charges": 1000,
			"insurance": 5000,
			"travel_subsistence": 8000,
			"admin_expenses": 15000,
			"sundry_expenses": 6000,
			"total_expenses": 135000,
			"profit_before_tax": 270000,
			"loss_on_sale_of_fixed_assets": 0,
			"non_trade_interest_received": 5000,
			"net_capital_allowances": 10000,
			"adjusted_trading_profit": 260000,
			"net_trading_profits": 260000,
			"profits_from_non_trading_loan": 5000,
			"profits_before_other_deductions": 265000,
			"qualifying_donations": 5000,
			"total_profits_chargeable": 260000
		}
	}`

	req, err := http.NewRequest(http.MethodPost, server.URL+"/preview/ixbrl", strings.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "test-ixbrl-key-1")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/xhtml+xml; charset=utf-8", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "Test Corp Ltd")
	assert.Contains(t, bodyStr, "99887766")
	assert.Contains(t, bodyStr, "9876543210")
	assert.Contains(t, bodyStr, "42 Test Avenue")
	assert.Contains(t, bodyStr, "Birmingham")
	assert.Contains(t, bodyStr, "B1 1BB")
	assert.Contains(t, bodyStr, "Software development")
	assert.Contains(t, bodyStr, "John Smith")
	assert.Contains(t, bodyStr, "500,000")
	assert.Contains(t, bodyStr, "180,000")
	assert.Contains(t, bodyStr, "325,000")
	assert.Contains(t, bodyStr, "260,000")
}

func TestE2E_PreviewIXBRL_ContainsIXBRLTags(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	payload := `{
		"company_name": "IXBRL Test Ltd",
		"company_number": "11223344",
		"utr": "1122334455",
		"dates": {
			"period_start": "2024-01-01",
			"period_end": "2024-12-31",
			"prior_year_start": "2023-01-01",
			"prior_year_end": "2023-12-31",
			"period_start_short": "1.1.24",
			"period_end_short": "31.12.24",
			"period_start_long": "01 January 2024",
			"period_end_long": "31 December 2024",
			"period_end_en": "31 December 2024",
			"period_start_slash": "01/01/2024",
			"period_end_slash": "31/12/2024",
			"current_year": "2024",
			"prior_year": "2023"
		},
		"pl": {
			"turnover": 100000,
			"profit_for_period": 50000
		},
		"bs": {
			"total_net_assets": 150000,
			"total_equity": 150000
		},
		"comp": {
			"total_profits_chargeable": 50000
		}
	}`

	req, err := http.NewRequest(http.MethodPost, server.URL+"/preview/ixbrl", strings.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "test-ixbrl-key-2")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	bodyStr := string(body)

	assert.Contains(t, bodyStr, "xmlns:ix=")
	assert.Contains(t, bodyStr, "ix:nonFraction")
	assert.Contains(t, bodyStr, "ix:nonNumeric")
	assert.Contains(t, bodyStr, "xbrli:context")
	assert.Contains(t, bodyStr, "xbrli:unit")
	assert.Contains(t, bodyStr, "https://xbrl.frc.org.uk/FRS-102/2024-01-01/FRS-102-2024-01-01.xsd")
	assert.Contains(t, bodyStr, "https://www.hmrc.gov.uk/schemas/ct/comp/2024-01-01/ct-comp-2024.xsd")
}

func TestE2E_PreviewIXBRL_InvalidJSON(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL+"/preview/ixbrl", strings.NewReader(`{invalid json}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "test-ixbrl-key-3")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"success":false`)
}

func TestE2E_PreviewIXBRL_MissingCompanyName(t *testing.T) {
	server := setupTestServer(t)
	defer server.Close()

	payload := `{"company_number": "12345678"}`

	req, err := http.NewRequest(http.MethodPost, server.URL+"/preview/ixbrl", strings.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "test-ixbrl-key-4")

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "company_name is required")
}
