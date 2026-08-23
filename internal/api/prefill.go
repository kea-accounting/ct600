package api

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"kea-api/internal/ch"
	"kea-api/internal/models"
)

type PrefillRequest struct {
	CompanyNumber string `json:"company_number"`
}

type PrefillResponse struct {
	CompanyName         string            `json:"company_name"`
	Address             *models.Address   `json:"address,omitempty"`
	PrincipalActivities string            `json:"principal_activities,omitempty"`
	PriorYear           *models.PriorYear `json:"prior_year,omitempty"`
	Period              *PrefillPeriod    `json:"period,omitempty"`
}

type PrefillPeriod struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// HandlePrefill godoc
// @Summary Fetch Prefill Data
// @Description Fetches structural company data and prior year financials from Companies House.
// @Tags Prefill
// @Accept json
// @Produce json
// @Param request body PrefillRequest true "Prefill Request"
// @Success 200 {object} models.ApiSuccessResponse{data=PrefillResponse}
// @Failure 400 {object} models.ApiResponse
// @Failure 500 {object} models.ApiResponse
// @Router /prefill [post]
func (api *API) HandlePrefill(w http.ResponseWriter, r *http.Request) {
	var payload PrefillRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		log.Printf("prefill: invalid request body: %v", err)
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}
	log.Printf("prefill: request company_number=%q", payload.CompanyNumber)

	if payload.CompanyNumber == "" {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: "company_number is required"},
		})
		return
	}

	// Session callers always carry SandboxContextKey=false (see auth.go);
	// sandbox API keys get the static mock instead of live Companies House.
	isSandbox, _ := r.Context().Value(SandboxContextKey).(bool)
	if isSandbox {
		log.Printf("prefill: company %s: sandbox context — returning mock data, not hitting Companies House", payload.CompanyNumber)
		// Mock response for sandbox
		resp := PrefillResponse{
			CompanyName: "SANDBOX TEST LTD",
			Address: &models.Address{
				Line1:      "1 Sandbox Lane",
				City:       "London",
				PostalCode: "SB1 1SB",
			},
			PrincipalActivities: "62012 - Business and domestic software development",
			PriorYear: &models.PriorYear{
				FixedAssets:   floatPtr(1000.0),
				CurrentAssets: floatPtr(500.0),
			},
			Period: &PrefillPeriod{
				Start: "2024-04-01",
				End:   "2025-03-31",
			},
		}
		writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
		return
	}

	resp, err := fetchCompanyPrefill(payload.CompanyNumber)
	if err != nil {
		log.Printf("prefill: company %s: failed: %v", payload.CompanyNumber, err)
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "companies_house_error", Message: "Failed to fetch company profile"},
		})
		return
	}

	log.Printf("prefill: company %s: success company_name=%q has_address=%t sic=%q has_period=%t has_prior_year=%t",
		payload.CompanyNumber, resp.CompanyName, resp.Address != nil, resp.PrincipalActivities,
		resp.Period != nil, resp.PriorYear != nil)
	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
}

// fetchCompanyPrefill fetches company profile, SIC codes and prior-year
// iXBRL figures from Companies House for one company number.
func fetchCompanyPrefill(companyNumber string) (*PrefillResponse, error) {
	client := ch.NewClient()
	log.Printf("prefill: company %s: COMPANIES_HOUSE_API_KEY configured=%t", companyNumber, os.Getenv("COMPANIES_HOUSE_API_KEY") != "")

	profile, err := client.GetCompanyProfile(companyNumber)
	if err != nil {
		return nil, err
	}
	log.Printf("prefill: company %s: profile name=%q sic=%v next_accounts=%s..%s",
		companyNumber, profile.CompanyName, profile.SICCodes,
		profile.Accounts.NextAccounts.PeriodStartOn, profile.Accounts.NextAccounts.PeriodEndOn)

	resp := &PrefillResponse{
		CompanyName: profile.CompanyName,
		Address: &models.Address{
			Line1:      profile.RegisteredOfficeAddress.AddressLine1,
			Line2:      profile.RegisteredOfficeAddress.AddressLine2,
			City:       profile.RegisteredOfficeAddress.Locality,
			PostalCode: profile.RegisteredOfficeAddress.PostalCode,
		},
		PrincipalActivities: strings.Join(profile.SICCodes, ", "),
	}
	if profile.Accounts.NextAccounts.PeriodStartOn != "" && profile.Accounts.NextAccounts.PeriodEndOn != "" {
		resp.Period = &PrefillPeriod{
			Start: profile.Accounts.NextAccounts.PeriodStartOn,
			End:   profile.Accounts.NextAccounts.PeriodEndOn,
		}
	} else {
		log.Printf("prefill: company %s: profile has no next_accounts period — accounting period will not be prefilled", companyNumber)
	}

	filing, err := client.GetLatestAccountsFiling(companyNumber)
	if err != nil {
		log.Printf("prefill: company %s: no prior-year figures: latest accounts filing lookup failed: %v", companyNumber, err)
		return resp, nil
	}
	log.Printf("prefill: company %s: latest accounts filing type=%s document_metadata=%s", companyNumber, filing.Type, filing.Links.DocumentMetadata)
	doc, err := client.DownloadDocument(filing.Links.DocumentMetadata)
	if err != nil {
		log.Printf("prefill: company %s: no prior-year figures: accounts document download failed: %v", companyNumber, err)
		return resp, nil
	}
	priorYear, err := ch.ExtractPriorYearFinancials(doc)
	if err != nil {
		log.Printf("prefill: company %s: no prior-year figures: extracting financials from iXBRL failed: %v", companyNumber, err)
		return resp, nil
	}
	resp.PriorYear = priorYear
	log.Printf("prefill: company %s: prior-year figures: turnover=%v fixed_assets=%v current_assets=%v creditors_within_one_year=%v profit_before_tax=%v profit_for_period=%v",
		companyNumber, priorYear.Turnover, priorYear.FixedAssets, priorYear.CurrentAssets,
		priorYear.CreditorsWithinOneYear, priorYear.ProfitBeforeTax, priorYear.ProfitForPeriod)

	return resp, nil
}

func floatPtr(f float64) *float64 {
	return &f
}
