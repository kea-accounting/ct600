package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"kea-api/internal/models"
	"kea-api/internal/repository"
)

// CreateCompanyRequest is the payload for POST /companies. All fields except
// company_number are optional: missing details are prefilled from Companies
// House.
type CreateCompanyRequest struct {
	CompanyNumber       string          `json:"company_number"`
	CompanyName         string          `json:"company_name"`
	UTR                 string          `json:"utr"`
	Address             *models.Address `json:"address"`
	PrincipalActivities string          `json:"principal_activities"`
}

func companyToModel(c *repository.CompanyRecord) models.Company {
	return models.Company{
		ID:                  c.ID,
		OrgID:               c.OrgID,
		CompanyNumber:       c.CompanyNumber,
		CompanyName:         c.CompanyName,
		UTR:                 c.UTR,
		Address:             c.Address,
		PrincipalActivities: c.PrincipalActivities,
		CreatedAt:           c.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (api *API) requireCompanyStore(w http.ResponseWriter) bool {
	if api.Companies == nil || !api.Companies.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("db_unavailable", "Company store is not configured"))
		return false
	}
	return true
}

// HandleListCompanies returns the caller's saved companies.
func (api *API) HandleListCompanies(w http.ResponseWriter, r *http.Request) {
	if !api.requireCompanyStore(w) {
		return
	}
	id := identityFromContext(r)

	records, err := api.Companies.ListCompanies(r.Context(), id.OrgID)
	if err != nil {
		log.Printf("companies list: %v", err)
		writeJSON(w, http.StatusInternalServerError, apiErr("db_error", "Failed to load companies"))
		return
	}

	companies := make([]models.Company, 0, len(records))
	for i := range records {
		companies = append(companies, companyToModel(&records[i]))
	}
	writeJSON(w, http.StatusOK, okResponse(map[string]interface{}{"companies": companies}))
}

func isAddressEmpty(addr *models.Address) bool {
	if addr == nil {
		return true
	}
	return strings.TrimSpace(addr.Line1) == "" &&
		strings.TrimSpace(addr.Line2) == "" &&
		strings.TrimSpace(addr.Line3) == "" &&
		strings.TrimSpace(addr.City) == "" &&
		strings.TrimSpace(addr.PostalCode) == ""
}

// HandleCreateCompany saves a company profile, prefilling missing details
// from Companies House. Re-creating an existing company number returns the
// saved record.
func (api *API) HandleCreateCompany(w http.ResponseWriter, r *http.Request) {
	if !api.requireCompanyStore(w) {
		return
	}
	id := identityFromContext(r)

	var payload CreateCompanyRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", err.Error()))
		return
	}
	payload.CompanyNumber = strings.ToUpper(strings.TrimSpace(payload.CompanyNumber))
	if len(payload.CompanyNumber) != 8 {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", "company_number must be 8 characters"))
		return
	}

	// Already saved? Return the existing record.
	if existing, err := api.Companies.GetCompanyByNumber(r.Context(), id.OrgID, payload.CompanyNumber); err == nil {
		writeJSON(w, http.StatusOK, okResponse(companyToModel(existing)))
		return
	}

	// Prefill missing details from Companies House.
	if payload.CompanyName == "" || isAddressEmpty(payload.Address) || payload.PrincipalActivities == "" {
		prefill, err := fetchCompanyPrefill(payload.CompanyNumber)
		if err != nil {
			log.Printf("companies create: company %s: Companies House prefill failed: %v", payload.CompanyNumber, err)
		} else {
			if payload.CompanyName == "" {
				payload.CompanyName = prefill.CompanyName
			}
			if isAddressEmpty(payload.Address) {
				payload.Address = prefill.Address
			}
			if payload.PrincipalActivities == "" {
				payload.PrincipalActivities = prefill.PrincipalActivities
			}
		}
	}
	if payload.CompanyName == "" {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", "company_name is required (Companies House prefill failed)"))
		return
	}

	record := &repository.CompanyRecord{
		ID:                  uuid.NewString(),
		OrgID:               id.OrgID,
		CompanyNumber:       payload.CompanyNumber,
		CompanyName:         payload.CompanyName,
		UTR:                 payload.UTR,
		Address:             payload.Address,
		PrincipalActivities: payload.PrincipalActivities,
	}
	if err := api.Companies.CreateCompany(r.Context(), record); err != nil {
		log.Printf("companies create: %v", err)
		writeJSON(w, http.StatusInternalServerError, apiErr("db_error", "Failed to save company"))
		return
	}
	record.CreatedAt = time.Now()
	writeJSON(w, http.StatusCreated, okResponse(companyToModel(record)))
}

// HandlePrefillCompany exposes Companies House prefill to the signed-in app.
// It reuses the public /prefill handler; session callers carry a non-sandbox
// context so they always hit live Companies House data.
func (api *API) HandlePrefillCompany(w http.ResponseWriter, r *http.Request) {
	api.HandlePrefill(w, r)
}

// HandleGetCompany returns one saved company.
func (api *API) HandleGetCompany(w http.ResponseWriter, r *http.Request) {
	if !api.requireCompanyStore(w) {
		return
	}
	id := identityFromContext(r)

	record, err := api.Companies.GetCompany(r.Context(), id.OrgID, r.PathValue("company_id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Company not found"))
		return
	}
	writeJSON(w, http.StatusOK, okResponse(companyToModel(record)))
}

// HandleDeleteCompany removes a saved company.
func (api *API) HandleDeleteCompany(w http.ResponseWriter, r *http.Request) {
	if !api.requireCompanyStore(w) {
		return
	}
	id := identityFromContext(r)

	if err := api.Companies.DeleteCompany(r.Context(), id.OrgID, r.PathValue("company_id")); err != nil {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Company not found"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
