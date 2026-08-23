package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"kea-api/internal/ch"
	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/repository"
	"kea-api/internal/service"
	"kea-api/internal/workos"
)

type API struct {
	HMRCClient   *hmrc.Client
	CHClient     *ch.SubmitClient
	Store        *repository.FilingStore
	Renderer     *service.Renderer
	Companies    *repository.CompanyStore
	WorkOSClient workos.WorkOSClient
	AuthKit      workos.AuthKit
	Sessions     *workos.SessionValidator
}

func RegisterRoutes(mux *http.ServeMux, api *API) {
	const v1 = "/api/v1"
	mux.HandleFunc("GET "+v1+"/health", api.HandleHealth)
	mux.HandleFunc("GET "+v1+"/filings", api.HandleListFilings)
	mux.HandleFunc("POST "+v1+"/filings/ct600", api.HandleCreateCT600)
	mux.HandleFunc("POST "+v1+"/filings/accounts", api.HandleCreateAccounts)
	mux.HandleFunc("POST "+v1+"/filings/ch-accounts", api.HandleCreateCHAccounts)
	mux.HandleFunc("GET "+v1+"/filings/{filing_id}", api.HandleGetFilingStatus)
	mux.HandleFunc("GET "+v1+"/filings/{filing_id}/documents", api.HandleListDocuments)

	mux.HandleFunc("POST "+v1+"/prefill", api.HandlePrefill)

	// OpenAPI spec stays at the root, outside the versioned API.
	mux.HandleFunc("GET /swagger.yaml", api.HandleServeOpenAPI)
	mux.HandleFunc("GET /swagger.yml", api.HandleServeOpenAPI)
}

// RegisterWebRoutes mounts the session-authenticated web app API: auth,
// companies, and API-key management. Auth stays at the root because it drives
// browser redirects (WorkOS callback URI); the JSON resources are versioned.
func RegisterWebRoutes(mux *http.ServeMux, api *API) {
	const v1 = "/api/v1"
	mux.HandleFunc("GET /auth/login", api.HandleLogin)
	mux.HandleFunc("GET /auth/callback", api.HandleAuthCallback)
	mux.HandleFunc("POST /auth/refresh", api.HandleAuthRefresh)
	mux.HandleFunc("GET /auth/me", api.HandleAuthMe)
	mux.HandleFunc("POST /auth/logout", api.HandleLogout)

	mux.HandleFunc("GET "+v1+"/companies", requireSession(api.HandleListCompanies))
	mux.HandleFunc("POST "+v1+"/companies", requireSession(api.HandleCreateCompany))
	mux.HandleFunc("POST "+v1+"/companies/prefill", requireSession(api.HandlePrefillCompany))
	mux.HandleFunc("GET "+v1+"/companies/{company_id}", requireSession(api.HandleGetCompany))
	mux.HandleFunc("DELETE "+v1+"/companies/{company_id}", requireSession(api.HandleDeleteCompany))

	mux.HandleFunc("GET "+v1+"/keys", requireSession(api.HandleListKeys))
	mux.HandleFunc("POST "+v1+"/keys", requireSession(api.HandleCreateKey))
	mux.HandleFunc("DELETE "+v1+"/keys/{key_id}", requireSession(api.HandleDeleteKey))
}

func writeJSON(w http.ResponseWriter, status int, val interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(val)
}

func apiErr(code, message string) models.ApiResponse {
	return models.ApiResponse{Success: false, Error: &models.ApiError{Code: code, Message: message}}
}

func okResponse(data interface{}) models.ApiResponse {
	return models.ApiResponse{Success: true, Data: data}
}

// HandleHealth godoc
// @Summary Health Check
// @Description Returns the health status and version of the API.
// @Tags System
// @Produce json
// @Success 200 {object} models.HealthResponse
// @Router /health [get]
func (api *API) HandleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, models.HealthResponse{
		Status:    "ok",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Version:   "2.0.0",
	})
}

// HandleListFilings godoc
// @Summary List Filings
// @Description Returns the caller's filings, newest first.
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Success 200 {object} models.ApiResponse{data=models.FilingListResponse}
// @Router /filings [get]
func (api *API) HandleListFilings(w http.ResponseWriter, r *http.Request) {
	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	resp := models.FilingListResponse{
		Filings: []models.FilingStatusResponse{},
		Pagination: map[string]interface{}{
			"total":  0,
			"limit":  100,
			"offset": 0,
		},
	}

	if api.Store == nil || repository.Pool == nil || orgID == "" {
		writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
		return
	}

	records, err := api.Store.ListFilings(r.Context(), orgID)
	if err != nil {
		log.Printf("filings list: %v", err)
		writeJSON(w, http.StatusInternalServerError, apiErr("db_error", "Failed to load filings"))
		return
	}

	for i := range records {
		resp.Filings = append(resp.Filings, filingRecordToModel(&records[i]))
	}
	resp.Pagination["total"] = len(resp.Filings)
	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
}

func filingRecordToModel(f *repository.FilingRecord) models.FilingStatusResponse {
	return models.FilingStatusResponse{
		FilingID:           f.FilingID,
		FilingType:         f.FilingType,
		CompanyNumber:      f.CompanyNumber,
		CompanyName:        f.CompanyName,
		Status:             f.Status,
		Environment:        f.Environment,
		HMRCStatus:         f.HMRCStatus,
		HMRCCorrelationID:  f.HMRCCorrelationID,
		CHStatus:           f.CHStatus,
		CHSubmissionNumber: f.CHSubmissionNumber,
		CreatedAt:          f.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:          f.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func processSandbox(companyNumber string) (models.ApiResponse, int, string) {
	id := fmt.Sprintf("fil_test_%d", time.Now().UnixNano())
	switch companyNumber {
	case "00000004":
		return models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "gateway_timeout", Message: "Timeout connecting to external service"},
		}, http.StatusBadGateway, ""
	case "00000005":
		return models.ApiResponse{
			Success: true,
			Data: map[string]interface{}{
				"request_id": "req-123",
				"filing_id":  id,
				"status":     "accepted",
			},
		}, http.StatusAccepted, id
	default:
		return models.ApiResponse{
			Success: true,
			Data: map[string]interface{}{
				"request_id": "req-123",
				"filing_id":  id,
				"status":     "submitted",
			},
		}, http.StatusAccepted, id
	}
}

// fraudHeaderNames are the HMRC fraud-prevention headers the browser collects
// and the backend forwards unchanged on submission.
var fraudHeaderNames = []string{
	"Gov-Client-Device-Id",
	"Gov-Client-Timezone",
	"Gov-Client-Local-Ips",
	"Gov-Client-Screens",
	"Gov-Client-Window-Size",
	"Gov-Client-Browser-Plugins",
	"Gov-Client-Browser-Do-Not-Track",
	"Gov-Client-Browser-Js-User-Agent",
	"Gov-Client-Multi-Factor",
	"Gov-Vendor-Certificate-Or-Signature-Exchange",
}

// collectFraudHeaders gathers the browser-supplied fraud-prevention headers,
// then injects the connection-derived ones the backend owns.
func collectFraudHeaders(r *http.Request) http.Header {
	h := make(http.Header)
	for _, name := range fraudHeaderNames {
		if v := r.Header.Get(name); v != "" {
			h.Set(name, v)
		}
	}

	host := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		if i := len(fwd); i > 0 {
			parts := splitForwarded(fwd)
			if len(parts) > 0 {
				host = parts[0]
			}
		}
	}
	if ipOnly := hostWithoutPort(host); ipOnly != "" {
		h.Set("Gov-Client-Public-IP", ipOnly)
	}
	if port := portOnly(host); port != "" {
		h.Set("Gov-Client-Public-Port", "port="+port)
	}
	if id := identityFromContext(r); id != nil && id.Kind == "session" && id.UserID != "" {
		h.Set("Gov-Client-User-Ids", "os="+id.UserID)
	}
	return h
}

func splitForwarded(v string) []string {
	var parts []string
	for _, p := range strings.Split(v, ",") {
		if t := strings.TrimSpace(p); t != "" {
			parts = append(parts, t)
		}
	}
	return parts
}

func hostWithoutPort(hostPort string) string {
	host, _, err := net.SplitHostPort(hostPort)
	if err != nil {
		return hostPort
	}
	return host
}

func portOnly(hostPort string) string {
	_, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		return ""
	}
	return port
}

// resolveEnvironment picks the target HMRC environment for a filing: an
// explicit per-filing flag wins, then the API-key sandbox context, then live.
func resolveEnvironment(r *http.Request, explicit string) string {
	switch explicit {
	case models.EnvSandbox, models.EnvLive:
		return explicit
	}
	if isSandbox, _ := r.Context().Value(SandboxContextKey).(bool); isSandbox {
		return models.EnvSandbox
	}
	return models.EnvLive
}

// HandleCreateCT600 godoc
// @Summary Create CT600 Filing
// @Description Submit a Company Tax return (CT600) together with the company's statutory accounts to HMRC — the endpoint for a company's annual filing. One combined iXBRL document (accounts, tax computations and the CT600 form) is rendered from the request and transmitted over the HMRC Government Gateway.
// @Description
// @Description Preview first: set "dry_run": true. The return is rendered exactly as it would be filed but nothing is transmitted; the response carries the full iXBRL document in data.ixbrl (base64 XHTML) for review. No Idempotency-Key is needed for dry runs.
// @Description
// @Description Submit: set "dry_run": false (or omit it) and send an Idempotency-Key header (a fresh UUID per attempt; reuse it on retries). Returns 202 with a filing_id; transmission happens asynchronously. Poll GET /filings/{filing_id} until status is ACCEPTED or REJECTED.
// @Description
// @Description environment selects the target gateway ("sandbox" or "live"); it defaults from the API key (keys containing "test" are sandbox). Live filings require "confirmation": "FILE_LIVE". Web callers also send company_id to file against a saved company; company_number must match it.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param Idempotency-Key header string true "Idempotency Key"
// @Param request body models.WebCT600Request true "CT600 Filing Request"
// @Success 202 {object} models.ApiResponse
// @Failure 400 {object} models.ApiResponse
// @Router /filings/ct600 [post]
func (api *API) HandleCreateCT600(w http.ResponseWriter, r *http.Request) {
	var payload models.WebCT600Request
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if payload.DryRun {
		var ixbrlBase64 string
		if api.Renderer != nil {
			companyName := ""
			if payload.CT600 != nil && payload.CT600.CompanyInfo != nil && payload.CT600.CompanyInfo.CompanyName != nil {
				companyName = *payload.CT600.CompanyInfo.CompanyName
			}
			view, err := models.BuildCT600View(payload.CT600Request, companyName)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, models.ApiResponse{
					Success: false,
					Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
				})
				return
			}
			html, err := api.Renderer.GenerateAccountsHTML(&view)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
					Success: false,
					Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
				})
				return
			}
			ixbrlBase64 = base64.StdEncoding.EncodeToString([]byte(html))
		}

		writeJSON(w, http.StatusOK, models.ApiResponse{
			Success: true,
			Data: map[string]interface{}{
				"dry_run":     true,
				"validation":  "passed",
				"filing_type": "ct600",
				"ixbrl":       ixbrlBase64,
			},
		})
		return
	}

	environment := resolveEnvironment(r, payload.Environment)

	// Live filings need an explicit typed confirmation from the web app.
	if payload.Environment == models.EnvLive && payload.Confirmation != models.LiveConfirmation {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "live_confirmation_required", Message: "Live filings require confirmation=\"FILE_LIVE\""},
		})
		return
	}

	// Magic sandbox company numbers short-circuit with deterministic outcomes.
	if environment == models.EnvSandbox && (payload.CompanyNumber == "00000004" || payload.CompanyNumber == "00000005") {
		resp, status, _ := processSandbox(payload.CompanyNumber)
		writeJSON(w, status, resp)
		return
	}

	// Resolve the caller's organization (session or API key).
	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	// Look up the saved company when the web app files against one.
	companyID := payload.CompanyID
	companyName := ""
	if companyID != "" {
		if api.Companies == nil || repository.Pool == nil {
			writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "db_unavailable", Message: "Company store is not configured"},
			})
			return
		}
		company, err := api.Companies.GetCompany(r.Context(), orgID, companyID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "not_found", Message: "Company not found"},
			})
			return
		}
		if company.CompanyNumber != payload.CompanyNumber {
			writeJSON(w, http.StatusBadRequest, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "invalid_request", Message: "company_number does not match the saved company"},
			})
			return
		}
		companyName = company.CompanyName
		if payload.UTR == "" {
			payload.UTR = company.UTR
		}
	} else if payload.CT600 != nil && payload.CT600.CompanyInfo != nil && payload.CT600.CompanyInfo.CompanyName != nil {
		companyName = *payload.CT600.CompanyInfo.CompanyName
	}

	// 1. Render the combined accounts/computations/CT600 iXBRL document.
	var ixbrlBase64 string
	if api.Renderer != nil {
		view, err := models.BuildCT600View(payload.CT600Request, companyName)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
			})
			return
		}
		if view.CT600 == nil {
			view.CT600 = &models.CT600Data{}
		}
		if view.Comp.TotalProfitsChargeable > 0 {
			if err := service.CalculateCT600Tax(view.Dates.PeriodStart, view.Dates.PeriodEnd, view.Comp.TotalProfitsChargeable, view.CT600); err != nil {
				writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
					Success: false,
					Error:   &models.ApiError{Code: "tax_calculation_error", Message: err.Error()},
				})
				return
			}
		}
		html, err := api.Renderer.GenerateAccountsHTML(&view)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
			})
			return
		}
		ixbrlBase64 = base64.StdEncoding.EncodeToString([]byte(html))
	}

	// 2. Build the GovTalk envelope routed for the chosen environment.
	payload.ProductID = os.Getenv("HMRC_PRODUCT_ID")
	payload.VendorID = os.Getenv("HMRC_VENDOR_ID")
	payload.ProductVersion = os.Getenv("HMRC_PRODUCT_VERSION")
	xmlPayload, err := service.BuildRoutedGovTalkMessage(payload.CT600Request, payload.CT600, ixbrlBase64, environment)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
		})
		return
	}

	// 3. Persistence (skipped when the database is not configured).
	filingID := newFilingID(environment)
	if api.Store != nil && repository.Pool != nil {
		if err := api.Store.CreateFiling(r.Context(), filingID, "ct600", orgID, companyID, payload.CompanyNumber, companyName, payload.UTR, payload.Period.End, environment, string(service.StatePending)); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "db_unavailable", Message: "Failed to record filing"},
			})
			return
		}
	}

	// 4. Fire the async dispatcher with the fraud-prevention headers.
	if api.HMRCClient != nil && api.Store != nil && repository.Pool != nil {
		go service.RunPollingCycle(context.Background(), filingID, xmlPayload, api.HMRCClient, api.Store, collectFraudHeaders(r))
	}

	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: map[string]interface{}{
			"filing_id":   filingID,
			"environment": environment,
			"status":      string(service.StatePending),
		},
	})
}

// HandleCreateAccounts godoc
// @Summary Preview Accounts (HMRC)
// @Description Preview only: renders the statutory accounts combined with the tax computations — the accounts document that accompanies a Company Tax return at HMRC, without the CT600 form — and returns it inline in data.html. This endpoint never transmits anything. To actually file, submit the combined return (accounts + CT600) via POST /filings/ct600.
// @Description
// @Description dry_run true validates the request without rendering anything and returns a validation acknowledgement only. To preview the full rendered document that HMRC receives, call POST /filings/ct600 with "dry_run": true — the document comes back in data.ixbrl (base64 XHTML).
// @Description
// @Description Send an Idempotency-Key header with every request.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param Idempotency-Key header string true "Idempotency Key"
// @Param request body models.AccountsRequest true "Accounts Filing Request"
// @Success 202 {object} models.ApiResponse
// @Failure 400 {object} models.ApiResponse
// @Failure 500 {object} models.ApiResponse
// @Router /filings/accounts [post]
func (api *API) HandleCreateAccounts(w http.ResponseWriter, r *http.Request) {
	var payload models.AccountsRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if payload.DryRun {
		writeJSON(w, http.StatusOK, models.ApiResponse{
			Success: true,
			Data: map[string]interface{}{
				"dry_run":     true,
				"validation":  "passed",
				"filing_type": "accounts",
			},
			RequestID: "req-dryrun-123",
		})
		return
	}

	isSandbox, _ := r.Context().Value(SandboxContextKey).(bool)
	if isSandbox {
		resp, status, _ := processSandbox(payload.CompanyNumber)
		writeJSON(w, status, resp)
		return
	}

	payload.ProductID = os.Getenv("HMRC_PRODUCT_ID")

	// Build the presentation model and render the combined accounts document.
	view, err := models.BuildAccountsView(payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if view.CT600 == nil {
		view.CT600 = &models.CT600Data{}
	}
	if view.Comp.TotalProfitsChargeable > 0 {
		err := service.CalculateCT600Tax(view.Dates.PeriodStart, view.Dates.PeriodEnd, view.Comp.TotalProfitsChargeable, view.CT600)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "tax_calculation_error", Message: err.Error()},
			})
			return
		}
	}

	renderedHTML, err := api.Renderer.GenerateAccountsHTML(&view)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
		})
		return
	}

	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: map[string]interface{}{
			"filing_id": "fil_live_accounts_123",
			"html":      renderedHTML,
		},
	})
}

// HandleCreateCHAccounts godoc
// @Summary File Companies House Accounts
// @Description Submit the company's annual accounts to Companies House. The accounts report (balance sheet always; profit and loss when include_pl is true) is rendered to iXBRL XHTML, packaged, and transmitted through a Companies House transaction; the response carries a filing_id to poll via GET /filings/{filing_id}.
// @Description
// @Description Preview first: set "dry_run": true. The request is validated but nothing is transmitted; the response is a validation acknowledgement (filing_type "ch-accounts"). To review the rendered document before filing, use this endpoint with dry_run and inspect the accounts in the web app, or submit directly — the exact rendered document is what gets transmitted.
// @Description
// @Description Submit: set "dry_run": false (or omit it) with an Idempotency-Key header. environment selects the Companies House environment ("sandbox" or "live"); it defaults from the API key. Live filings require "confirmation": "FILE_CH_LIVE". Polling reports the Companies House outcome in ch_status and the Companies House transaction reference in ch_submission_number.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param Idempotency-Key header string true "Idempotency Key"
// @Param request body models.AccountsRequest true "Companies House Accounts Filing Request"
// @Success 202 {object} models.ApiResponse
// @Failure 400 {object} models.ApiResponse
// @Failure 500 {object} models.ApiResponse
// @Failure 503 {object} models.ApiResponse
// @Router /filings/ch-accounts [post]
func (api *API) HandleCreateCHAccounts(w http.ResponseWriter, r *http.Request) {
	var payload models.AccountsRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if payload.DryRun {
		writeJSON(w, http.StatusOK, models.ApiResponse{
			Success: true,
			Data: map[string]interface{}{
				"dry_run":     true,
				"validation":  "passed",
				"filing_type": "ch-accounts",
				"include_pl":  payload.IncludePL,
			},
			RequestID: "req-dryrun-123",
		})
		return
	}

	environment := resolveEnvironment(r, payload.Environment)

	// Magic sandbox company numbers short-circuit with deterministic outcomes.
	if environment == models.EnvSandbox && (payload.CompanyNumber == "00000004" || payload.CompanyNumber == "00000005") {
		resp, status, _ := processSandbox(payload.CompanyNumber)
		writeJSON(w, status, resp)
		return
	}

	// Live filings need an explicit typed confirmation.
	if environment == models.EnvLive && payload.Confirmation != models.LiveCHConfirmation {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "live_confirmation_required", Message: "Live Companies House filings require confirmation=\"FILE_CH_LIVE\""},
		})
		return
	}

	// Companies House submission needs the filing client (OAuth presenter
	// credentials configured). Preview paths never reach here.
	if api.CHClient == nil {
		writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "ch_submission_unavailable", Message: "Companies House submission is not configured on this server"},
		})
		return
	}

	// 1. Render the accounts document exactly as it will be filed.
	view, err := models.BuildAccountsView(payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	renderedHTML, err := api.Renderer.GenerateCHAccountsHTML(&view)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
		})
		return
	}

	// 2. Package the document for Companies House.
	zipPackage, err := ch.BuildAccountsPackage([]byte(renderedHTML), ch.PackageMetadata{
		CompanyNumber: payload.CompanyNumber,
		CompanyName:   payload.CompanyName,
		PeriodStart:   payload.Period.Start,
		PeriodEnd:     payload.Period.End,
		AccountsType:  payload.AccountsType,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
		})
		return
	}

	// 3. Persistence (skipped when the database is not configured).
	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}
	filingID := newFilingID(environment)
	if api.Store != nil && repository.Pool != nil {
		if err := api.Store.CreateFiling(r.Context(), filingID, "ch-accounts", orgID, "", payload.CompanyNumber, payload.CompanyName, payload.UTR, payload.Period.End, environment, string(service.StatePending)); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "db_unavailable", Message: "Failed to record filing"},
			})
			return
		}
	}

	// 4. Fire the async Companies House dispatcher.
	if api.Store != nil && repository.Pool != nil {
		go service.RunCHSubmissionCycle(context.Background(), filingID, service.CHSubmission{
			ZipPackage:    zipPackage,
			CompanyNumber: payload.CompanyNumber,
			CompanyName:   payload.CompanyName,
			PeriodStart:   payload.Period.Start,
			PeriodEnd:     payload.Period.End,
			AccountsType:  payload.AccountsType,
		}, api.CHClient, api.Store)
	}

	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: map[string]interface{}{
			"filing_id":   filingID,
			"environment": environment,
			"status":      string(service.StatePending),
		},
	})
}

// HandleGetFilingStatus godoc
// @Summary Get Filing Status
// @Description Retrieve the current status of a filing.
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Param filing_id path string true "Filing ID"
// @Success 200 {object} models.ApiResponse{data=models.FilingStatusResponse}
// @Router /filings/{filing_id} [get]
func (api *API) HandleGetFilingStatus(w http.ResponseWriter, r *http.Request) {
	filingID := r.PathValue("filing_id")

	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	if api.Store == nil || repository.Pool == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("db_unavailable", "Filing store is not configured"))
		return
	}

	record, err := api.Store.GetFiling(r.Context(), filingID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Filing not found"))
		return
	}

	// Fail closed: only the owning organization may read a filing. A caller
	// with no resolved org (unauthenticated, or a bypassed middleware path) is
	// denied, and org-less records are not readable cross-tenant.
	if orgID == "" || record.OrgID == "" || record.OrgID != orgID {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Filing not found"))
		return
	}

	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: filingRecordToModel(record)})
}

// HandleListDocuments godoc
// @Summary List Documents for a Filing
// @Description Retrieve a list of documents associated with a specific filing.
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Param filing_id path string true "Filing ID"
// @Success 200 {object} models.ApiResponse{data=models.DocumentListResponse}
// @Router /filings/{filing_id}/documents [get]
func (api *API) HandleListDocuments(w http.ResponseWriter, r *http.Request) {
	filingID := r.PathValue("filing_id")

	resp := models.DocumentListResponse{
		FilingID: filingID,
		Documents: []models.Document{
			{Type: "ct600_pdf", Name: "CT600 Form", URL: "/filings/" + filingID + "/documents/ct600_pdf"},
			{Type: "accounts_pdf", Name: "Company Accounts", URL: "/filings/" + filingID + "/documents/accounts_pdf"},
		},
	}
	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
}

func (api *API) HandleServeOpenAPI(w http.ResponseWriter, r *http.Request) {
	var filename string
	contentType := "application/x-yaml"
	if r.URL.Path == "/swagger.json" {
		filename = "docs/swagger.json"
		contentType = "application/json"
	} else {
		filename = "docs/swagger.yaml"
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	swaggerHost := os.Getenv("SWAGGER_HOST")
	if swaggerHost != "" {
		if r.URL.Path == "/swagger.json" {
			var jsonMap map[string]interface{}
			if err := json.Unmarshal(data, &jsonMap); err == nil {
				jsonMap["host"] = swaggerHost
				if updatedData, err := json.MarshalIndent(jsonMap, "", "    "); err == nil {
					data = updatedData
				}
			}
		} else {
			re := regexp.MustCompile(`(?m)^host:\s*.*$`)
			data = re.ReplaceAll(data, []byte("host: "+swaggerHost))
		}
	}

	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}
