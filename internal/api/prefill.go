package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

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
	PeriodStart         string            `json:"period_start,omitempty"`
	PeriodEnd           string            `json:"period_end,omitempty"`
	PriorYear           *models.PriorYear `json:"prior_year,omitempty"`
}

// HandlePrefill godoc
// @Summary Fetch Prefill Data
// @Description Fetches structural company data and prior year financials from Companies House.
// @Tags Prefill
// @Accept json
// @Produce json
// @Param request body PrefillRequest true "Prefill Request"
// @Success 200 {object} models.ApiResponse{data=PrefillResponse}
// @Failure 400 {object} models.ApiResponse
// @Failure 500 {object} models.ApiResponse
// @Router /prefill [post]
func (api *API) HandlePrefill(w http.ResponseWriter, r *http.Request) {
	var payload PrefillRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if payload.CompanyNumber == "" {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: "company_number is required"},
		})
		return
	}

	// For Sandbox/dry-run checks if needed, skip for now or use the Sandbox context
	isSandbox, _ := r.Context().Value(SandboxContextKey).(bool)
	if isSandbox {
		// Mock response for sandbox
		resp := PrefillResponse{
			CompanyName: "SANDBOX TEST LTD",
			Address: &models.Address{
				Line1:      "1 Sandbox Lane",
				City:       "London",
				PostalCode: "SB1 1SB",
			},
			PrincipalActivities: "62012 - Business and domestic software development",
			PeriodStart:         "2024-01-01",
			PeriodEnd:           "2024-12-31",
			PriorYear: &models.PriorYear{
				FixedAssets:   floatPtr(1000.0),
				CurrentAssets: floatPtr(500.0),
			},
		}
		writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
		return
	}

	resp, err := fetchCompanyPrefill(payload.CompanyNumber)
	if err != nil {
		log.Printf("prefill: company %s: %v", payload.CompanyNumber, err)
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "companies_house_error", Message: "Failed to fetch company profile"},
		})
		return
	}

	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
}

// fetchCompanyPrefill fetches company profile, SIC codes and prior-year
// iXBRL figures from Companies House for one company number.
func fetchCompanyPrefill(companyNumber string) (*PrefillResponse, error) {
	client := ch.NewClient()

	profile, err := client.GetCompanyProfile(companyNumber)
	if err != nil {
		return nil, err
	}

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

	if profile.Accounts != nil {
		if profile.Accounts.NextAccounts != nil && profile.Accounts.NextAccounts.PeriodStartOn != "" && profile.Accounts.NextAccounts.PeriodEndOn != "" {
			resp.PeriodStart = profile.Accounts.NextAccounts.PeriodStartOn
			resp.PeriodEnd = profile.Accounts.NextAccounts.PeriodEndOn
		} else if profile.Accounts.LastAccounts != nil && profile.Accounts.LastAccounts.PeriodEndOn != "" {
			if lastEnd, err := time.Parse("2006-01-02", profile.Accounts.LastAccounts.PeriodEndOn); err == nil {
				nextStart := lastEnd.AddDate(0, 0, 1)
				nextEnd := nextStart.AddDate(1, 0, -1)
				resp.PeriodStart = nextStart.Format("2006-01-02")
				resp.PeriodEnd = nextEnd.Format("2006-01-02")
			}
		}
	}

	filing, err := client.GetLatestAccountsFiling(companyNumber)
	if err == nil && filing != nil && filing.Links.DocumentMetadata != "" {
		if doc, err := client.DownloadDocument(filing.Links.DocumentMetadata); err == nil {
			if priorYear, err := ch.ExtractPriorYearFinancials(doc); err == nil {
				resp.PriorYear = priorYear
			}
		}
	}

	return resp, nil
}

func floatPtr(f float64) *float64 {
	return &f
}
