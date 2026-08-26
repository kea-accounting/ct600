package api

import (
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"kea-api/internal/service"
)

// Smoke tests for the comprehensive web filing flow: validation errors,
// warning reporting on dry runs, and the rendered combined document.
type apiResponse struct {
	Success bool `json:"success"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Issues  []struct {
			Field   string `json:"field"`
			Box     string `json:"box,omitempty"`
			Message string `json:"message"`
		} `json:"issues,omitempty"`
	} `json:"error"`
	Data *struct {
		DryRun     bool   `json:"dry_run"`
		Validation string `json:"validation"`
		Ixbrl      string `json:"ixbrl"`
		Warnings   []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"warnings,omitempty"`
	} `json:"data"`
}

func postCT600(t *testing.T, body string) (*httptest.ResponseRecorder, *apiResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ct600", strings.NewReader(body))
	req = setContext(req, false)
	rec := httptest.NewRecorder()
	apiHandler := &API{Renderer: service.NewRenderer("../../templates")}
	apiHandler.HandleCreateCT600(rec, req)
	resp := &apiResponse{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), resp))
	return rec, resp
}

func TestDryRun_ComprehensiveFiling(t *testing.T) {
	payload := `{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {"start": "2024-04-01", "end": "2025-03-31"},
		"dry_run": true,
		"declarant": {"name": "Jane Doe", "status": "Director"},
		"financials": {
			"profit_and_loss": {"turnover": 100000, "staff_costs": 40000},
			"balance_sheet": {
				"fixed_assets": 10000,
				"current_assets": 30000,
				"creditors_within_one_year": 5000,
				"share_capital": 1000,
				"profit_and_loss_account": 34000,
				"prior_year": {
					"fixed_assets": 9000, "current_assets": 28000,
					"creditors_within_one_year": 4500,
					"share_capital": 1000, "profit_and_loss_account": 31500,
					"turnover": 95000, "staff_costs": 38000
				}
			}
		},
		"ct600": {
			"declaration": {"nominated_person_name": "Jane Doe", "date": "2025-04-01"},
			"income": {"bank_interest_and_non_trading_profits": 250},
			"chargeable_gains": {"gross_chargeable_gains": 1000,
				"allowable_losses_including_brought_forward": 200,
				"net_chargeable_gains": 800}
		}
	}`

	rec, resp := postCT600(t, payload)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, resp.Data)
	assert.True(t, resp.Data.DryRun)
	html, err := base64.StdEncoding.DecodeString(resp.Data.Ixbrl)
	require.NoError(t, err)
	assert.Contains(t, string(html), `id="microAccounts"`, "combined document must contain the accounts")
	assert.Contains(t, string(html), `id="CT600Section"`, "combined document must contain the CT600 form")

	decoder := xml.NewDecoder(strings.NewReader(string(html)))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			break
		}
		require.NoError(t, err, "rendered iXBRL XHTML must be well-formed XML")
	}
}

func DryRun_WarningsReported(t *testing.T) {}

func TestDryRun_ReportsWarningsWithoutBlocking(t *testing.T) {
	payload := `{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {"start": "2024-04-01", "end": "2025-03-31"},
		"dry_run": true,
		"declarant": {"name": "Jane Doe", "status": "Director"},
		"financials": {
			"profit_and_loss": {"turnover": 700000},
			"balance_sheet": {
				"fixed_assets": 100000,
				"current_assets": 300000,
				"share_capital": 1000,
				"profit_and_loss_account": 999
			}
		},
		"ct600": {"declaration": {"nominated_person_name": "Jane Doe", "date": "2025-04-01"}}
	}`

	rec, resp := postCT600(t, payload)
	require.Equal(t, http.StatusOK, rec.Code, "size/balance problems warn but never block")
	require.NotNil(t, resp.Data)

	topics := make(map[string]bool)
	for _, w := range resp.Data.Warnings {
		topics[w.Message] = true
	}
	assert.True(t, len(topics) >= 2, "expected micro-entity and balance warnings, got %v", resp.Data.Warnings)
}

func TestSubmit_SupplementaryPageRefused(t *testing.T) {
	payload := `{
		"company_number": "12345678",
		"utr": "1234567890",
		"period": {"start": "2024-04-01", "end": "2025-03-31"},
		"declarant": {"name": "Jane Doe", "status": "Director"},
		"financials": {"profit_and_loss": {"turnover": 50000}},
		"ct600": {
			"about_this_return": {"supplementary_pages": {"ct600_a": true}},
			"declaration": {"nominated_person_name": "Jane Doe", "date": "2025-04-01"}
		},
		"credentials": {"government_gateway_id": "gw", "government_gateway_password": "pw"}
	}`

	rec, resp := postCT600(t, payload)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	require.NotNil(t, resp.Error)
	assert.Equal(t, "validation_error", resp.Error.Code)

	found := false
	for _, issue := range resp.Error.Issues {
		if strings.Contains(issue.Field, "supplementary_pages.ct600_a") && issue.Box == "95" {
			found = true
		}
	}
	assert.True(t, found, "expected a box-95 refusal issue, got %+v", resp.Error.Issues)
}

func TestDryRun_FieldLevelIssuesDeepLinkable(t *testing.T) {
	payload := `{
		"company_number": "",
		"utr": "12",
		"period": {"start": "", "end": ""},
		"dry_run": true
	}`

	rec, resp := postCT600(t, payload)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	require.NotNil(t, resp.Error)
	assert.Equal(t, "validation_error", resp.Error.Code)

	fields := make(map[string]string)
	for _, issue := range resp.Error.Issues {
		fields[issue.Field] = issue.Message
	}
	for _, want := range []string{"company_number", "utr", "period.start", "period.end",
		"declarant.name", "declarant.status",
		"ct600.declaration.nominated_person_name", "ct600.declaration.date",
		"financials.profit_and_loss.turnover"} {
		assert.Containsf(t, fields, want, "expected issue for %q", want)
	}
}
