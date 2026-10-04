package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/repository"
	"kea-api/internal/service"
	"kea-api/internal/workos"
)

type API struct {
	HMRCClient *hmrc.Client
	// HMRCSandboxClient posts sandbox filings to the test gateway
	// (test-transaction-engine); HMRCClient carries live filings.
	HMRCSandboxClient *hmrc.Client
	Store             repository.FilingRepository
	Renderer          *service.Renderer
	Companies         repository.CompanyRepository
	// CHCounters hands out the Companies House Software Filing transaction and
	// submission identifiers. It is separate from Store because the counters
	// are platform-wide rather than per-organization, and must be durable
	// across restarts.
	CHCounters   repository.CHCounterRepository
	WorkOSClient workos.WorkOSClient
	AuthKit      workos.AuthKit
	Sessions     workos.SessionValidator

	// Mock enables MOCK_MODE: nothing leaves the process — WorkOS is a stub,
	// stores are in-memory dummies, and submissions land on ACCEPTED without
	// contacting HMRC.
	Mock bool

	// InsecureCookies drops the Secure attribute from session cookies so the
	// dummy sign-in flow works over plain http://localhost.
	InsecureCookies bool
}

func RegisterRoutes(mux *http.ServeMux, api *API) {
	const v1 = "/api/v1"
	mux.HandleFunc("GET "+v1+"/health", api.HandleHealth)
	mux.HandleFunc("GET "+v1+"/filings", api.HandleListFilings)
	mux.HandleFunc("POST "+v1+"/filings/ct600", api.HandleCreateCT600)
	mux.HandleFunc("POST "+v1+"/filings/ch-accounts", api.HandleCreateCHAccounts)
	mux.HandleFunc("POST "+v1+"/filings/drafts", api.HandleSaveDraft)
	mux.HandleFunc("GET "+v1+"/filings/{filing_id}", api.HandleGetFilingStatus)
	mux.HandleFunc("GET "+v1+"/filings/{filing_id}/view", api.HandleViewFiling)
	mux.HandleFunc("DELETE "+v1+"/filings/{filing_id}", api.HandleDeleteFiling)
	mux.HandleFunc("POST "+v1+"/prefill", api.HandlePrefill)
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
	mux.HandleFunc("GET /auth/mock-login", api.HandleMockLogin)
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
// @Success 200 {object} models.ApiSuccessResponse{data=models.FilingListResponse}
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

	if api.Store == nil || !api.Store.Ready() || orgID == "" {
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
	out := models.FilingStatusResponse{
		FilingID:          f.FilingID,
		FilingType:        f.FilingType,
		CompanyNumber:     f.CompanyNumber,
		CompanyName:       f.CompanyName,
		Status:            f.Status,
		Environment:       f.Environment,
		HMRCStatus:        f.HMRCStatus,
		HMRCCorrelationID: f.HMRCCorrelationID,
		CHSubmissionID:    f.CHSubmissionID,
		CHStatus:          f.CHStatus,
		CreatedAt:         f.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         f.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if f.Status == string(service.StateDraft) {
		out.DraftData = f.Payload
	} else if len(f.Payload) > 0 {
		out.SubmittedData = f.Payload
	}
	if len(f.HMRCResponse) > 0 {
		out.HMRCResponse = f.HMRCResponse
	}
	return out
}

// redactCredentials strips the government_gateway_id/password from a raw
// CT600 request body before it's persisted. Gateway credentials are
// collected at filing time and never stored (see CONTEXT.md); the rest of
// the request is kept so the return can be resumed (drafts) or
// reconstructed for viewing/printing (submitted filings).
func redactCredentials(body []byte) []byte {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(body, &stored); err != nil {
		return body
	}
	if creds, ok := stored["credentials"]; ok && len(creds) > 0 {
		stripped, _ := json.Marshal(struct{}{})
		stored["credentials"] = stripped
		if redacted, err := json.Marshal(stored); err == nil {
			return redacted
		}
	}
	return body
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
			Data: models.FilingCreatedResponse{
				FilingID:    id,
				Environment: models.EnvSandbox,
				Status:      "accepted",
			},
		}, http.StatusAccepted, id
	default:
		return models.ApiResponse{
			Success: true,
			Data: models.FilingCreatedResponse{
				FilingID:    id,
				Environment: models.EnvSandbox,
				Status:      "submitted",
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
	if id := identityFromContext(r); id != nil && id.UserID != "" {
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
// @Description environment selects the target gateway ("sandbox" or "live"); it defaults from the API key (keys containing "test" are sandbox). Sandbox filings from web sessions require the "sandbox-submissions" WorkOS feature flag, else 403 sandbox_not_enabled. Live filings require "confirmation": "FILE_LIVE". Web callers also send company_id to file against a saved company; company_number must match it.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param Idempotency-Key header string true "Idempotency Key"
// @Param request body models.WebCT600Request true "CT600 Filing Request"
// @Success 200 {object} models.ApiSuccessResponse{data=models.CT600DryRunResponse} "Dry run (dry_run: true)"
// @Success 202 {object} models.ApiSuccessResponse{data=models.FilingCreatedResponse} "Submitted (dry_run: false)"
// @Failure 400 {object} models.ApiResponse
// @Router /filings/ct600 [post]
func (api *API) HandleCreateCT600(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}
	var payload models.WebCT600Request
	if err := json.Unmarshal(body, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	// Validate before anything else. Real submissions also require Gateway
	// credentials; dry runs render without them.
	validation := models.ValidateCT600(payload.CT600Request, !payload.DryRun)
	if len(validation.Errors) > 0 {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error: &models.ApiError{
				Code:    "validation_error",
				Message: fmt.Sprintf("Filing failed validation with %d error(s)", len(validation.Errors)),
				Issues:  validation.Errors,
			},
		})
		return
	}

	// Resolve the caller's organization (session or API key).
	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	// Look up the saved company when the web app files against one. Both
	// paths need the company name for rendering.
	companyID := payload.CompanyID
	companyName := ""
	var companyAddress *models.Address
	var companyActivities string
	if companyID != "" {
		if api.Companies == nil || !api.Companies.Ready() {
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
		companyAddress = company.Address
		companyActivities = company.PrincipalActivities
		if payload.UTR == "" {
			payload.UTR = company.UTR
		}
	} else if payload.CT600 != nil && payload.CT600.CompanyInfo != nil && payload.CT600.CompanyInfo.CompanyName != nil {
		companyName = *payload.CT600.CompanyInfo.CompanyName
	}

	if isAddressEmpty(payload.Address) {
		payload.Address = companyAddress
	}
	if payload.PrincipalActivities == "" {
		payload.PrincipalActivities = companyActivities
	}

	// If address, principal activities, or company name is still missing and company number is provided,
	// fetch prefill from Companies House so the registered office is rendered in the statutory accounts.
	if (isAddressEmpty(payload.Address) || payload.PrincipalActivities == "" || companyName == "") && payload.CompanyNumber != "" {
		if prefill, err := fetchCompanyPrefill(payload.CompanyNumber); err == nil && prefill != nil {
			if companyName == "" {
				companyName = prefill.CompanyName
			}
			if isAddressEmpty(payload.Address) {
				payload.Address = prefill.Address
			}
			if payload.PrincipalActivities == "" {
				payload.PrincipalActivities = prefill.PrincipalActivities
			}
		}
	}

	environment := resolveEnvironment(r, payload.Environment)

	if !payload.DryRun {
		// Sandbox submissions are gated behind the WorkOS feature flag for
		// web-session callers; without it a sandbox filing is rejected,
		// never silently re-routed to live.
		if environment == models.EnvSandbox {
			if id := identityFromContext(r); id != nil && id.Kind == "session" && !id.HasFeatureFlag(FeatureFlagSandboxSubmissions) {
				writeJSON(w, http.StatusForbidden, models.ApiResponse{
					Success: false,
					Error:   &models.ApiError{Code: "sandbox_not_enabled", Message: "Sandbox submissions are not enabled for this account"},
				})
				return
			}
		}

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
	}

	// Render the combined accounts/computations/CT600 iXBRL document — the
	// same document a real submission carries, so preview equals submission.
	var accountHtml string
	var computationHtml string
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
		if payload.DryRun {
			view.IsDraft = true
		}
		if view.CT600 == nil {
			view.CT600 = &models.CT600Data{}
		}
		if view.Comp.TotalProfitsChargeable > 0 {
			if err := service.CalculateCT600Tax(view.Dates.PeriodStart, view.Dates.PeriodEnd, view.Comp.ProfitsBeforeOtherDeductions, view.Comp.TotalProfitsChargeable, view.CT600); err != nil {
				writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
					Success: false,
					Error:   &models.ApiError{Code: "tax_calculation_error", Message: err.Error()},
				})
				return
			}
		}
		html, err := api.Renderer.GenerateAllHtml(&view)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
			})
			return
		}
		ixbrlBase64 = base64.StdEncoding.EncodeToString([]byte(html))

		view.IncludeComputationMeasurements = true
		accountHtml, err = api.Renderer.GenerateAccountsHtml(&view)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
			})
			return
		}

		computationHtml, err = api.Renderer.GenerateComputationsHtml(&view)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
			})
			return
		}
	}

	if payload.DryRun {
		writeJSON(w, http.StatusOK, models.ApiResponse{
			Success: true,
			Data: models.CT600DryRunResponse{
				DryRun:     true,
				Validation: "passed",
				FilingType: "ct600",
				Ixbrl:      ixbrlBase64,
				Warnings:   validation.Warnings,
			},
		})
		return
	}

	// Build the GovTalk envelope routed for the chosen environment.
	payload.ProductID = os.Getenv("HMRC_PRODUCT_ID")
	payload.VendorID = os.Getenv("HMRC_VENDOR_ID")
	payload.ProductVersion = os.Getenv("HMRC_PRODUCT_VERSION")
	xmlPayload, err := service.BuildRoutedGovTalkMessage(payload.CT600Request, payload.CT600, computationHtml, accountHtml, environment)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "render_error", Message: err.Error()},
		})
		return
	}

	// Persistence (skipped when the database is not configured). The
	// submitted request snapshot (credentials stripped) is stored alongside
	// so the filing can be reconstructed and reprinted later.
	filingID := newFilingID(environment)
	submittedSnapshot := redactCredentials(body)
	if api.Store != nil && api.Store.Ready() {
		if err := api.Store.CreateFiling(r.Context(), filingID, "ct600", orgID, companyID, payload.CompanyNumber, companyName, payload.UTR, payload.Period.End, environment, string(service.StatePending), submittedSnapshot); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "db_unavailable", Message: "Failed to record filing"},
			})
			return
		}
	}

	// Fire the async dispatcher with the fraud-prevention headers. Under
	// MOCK_MODE nothing is transmitted: the filing lands directly on ACCEPTED
	// so polling clients see a terminal state immediately.
	client := api.HMRCClient
	if environment == models.EnvSandbox {
		client = api.HMRCSandboxClient
	}
	if api.Store != nil && api.Store.Ready() && client != nil {
		if api.Mock {
			_ = api.Store.UpdateState(r.Context(), filingID, string(service.StateAccepted), "accepted", "mock-correlation-id")
		} else {
			go service.RunPollingCycle(context.Background(), filingID, xmlPayload, client, api.Store, collectFraudHeaders(r))
		}
	}
	status := service.StatePending
	if api.Mock {
		status = service.StateAccepted
	}
	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: models.FilingCreatedResponse{
			FilingID:    filingID,
			Environment: environment,
			Status:      string(status),
		},
	})
}

// HandleViewFiling godoc
// @Summary View Filing iXBRL Preview
// @Description Regenerate and return the base64-encoded iXBRL preview document from a filing's saved request payload.
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Param filing_id path string true "Filing ID"
// @Param type query string false "Document type to render (all, accounts)"
// @Param include_pl query boolean false "Include Profit & Loss account (applies when type=accounts)"
// @Success 200 {object} models.ApiSuccessResponse{data=models.FilingViewResponse}
// @Router /filings/{filing_id}/view [get]
func (api *API) HandleViewFiling(w http.ResponseWriter, r *http.Request) {
	filingID := r.PathValue("filing_id")
	docType := r.URL.Query().Get("type")
	includePLParam := r.URL.Query().Get("include_pl")

	includePL := true
	if includePLParam == "false" || includePLParam == "0" {
		includePL = false
	}

	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	if api.Store == nil || !api.Store.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("db_unavailable", "Filing store is not configured"))
		return
	}

	record, err := api.Store.GetFiling(r.Context(), filingID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Filing not found"))
		return
	}

	if orgID == "" || record.OrgID == "" || record.OrgID != orgID {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Filing not found"))
		return
	}

	if len(record.Payload) == 0 {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_filing", "Filing has no saved payload to render"))
		return
	}

	var payload models.WebCT600Request
	if err := json.Unmarshal(record.Payload, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_payload", "Failed to parse saved filing payload"))
		return
	}

	companyID := payload.CompanyID
	companyName := record.CompanyName
	var companyAddress *models.Address
	var companyActivities string
	if companyID != "" && api.Companies != nil && api.Companies.Ready() {
		if company, err := api.Companies.GetCompany(r.Context(), orgID, companyID); err == nil {
			if companyName == "" {
				companyName = company.CompanyName
			}
			companyAddress = company.Address
			companyActivities = company.PrincipalActivities
			if payload.UTR == "" {
				payload.UTR = company.UTR
			}
		}
	}
	if companyName == "" && payload.CT600 != nil && payload.CT600.CompanyInfo != nil && payload.CT600.CompanyInfo.CompanyName != nil {
		companyName = *payload.CT600.CompanyInfo.CompanyName
	}

	if isAddressEmpty(payload.Address) {
		payload.Address = companyAddress
	}
	if payload.PrincipalActivities == "" {
		payload.PrincipalActivities = companyActivities
	}

	if (isAddressEmpty(payload.Address) || payload.PrincipalActivities == "" || companyName == "") && payload.CompanyNumber != "" {
		if prefill, err := fetchCompanyPrefill(payload.CompanyNumber); err == nil && prefill != nil {
			if companyName == "" {
				companyName = prefill.CompanyName
			}
			if isAddressEmpty(payload.Address) {
				payload.Address = prefill.Address
			}
			if payload.PrincipalActivities == "" {
				payload.PrincipalActivities = prefill.PrincipalActivities
			}
		}
	}

	if api.Renderer == nil {
		writeJSON(w, http.StatusInternalServerError, apiErr("renderer_unavailable", "HTML renderer is not configured"))
		return
	}

	view, err := models.BuildCT600View(payload.CT600Request, companyName)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", err.Error()))
		return
	}
	if record.Status == string(service.StateDraft) {
		view.IsDraft = true
	} else {
		view.FiledAt = record.CreatedAt.UTC().Format("02 January 2006")
	}
	if view.CT600 == nil {
		view.CT600 = &models.CT600Data{}
	}
	if view.Comp.TotalProfitsChargeable > 0 {
		if err := service.CalculateCT600Tax(view.Dates.PeriodStart, view.Dates.PeriodEnd, view.Comp.ProfitsBeforeOtherDeductions, view.Comp.TotalProfitsChargeable, view.CT600); err != nil {
			writeJSON(w, http.StatusInternalServerError, apiErr("tax_calculation_error", err.Error()))
			return
		}
	}

	var html string
	if docType == "accounts" {
		view.IncludePL = includePL
		html, err = api.Renderer.GenerateAccountsHtml(&view)
	} else {
		html, err = api.Renderer.GenerateAllHtml(&view)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, apiErr("render_error", err.Error()))
		return
	}

	ixbrlBase64 := base64.StdEncoding.EncodeToString([]byte(html))

	writeJSON(w, http.StatusOK, okResponse(models.FilingViewResponse{
		FilingID:   record.FilingID,
		FilingType: record.FilingType,
		Ixbrl:      ixbrlBase64,
	}))
}

// HandleGetFilingStatus godoc
// @Summary Get Filing Status
// @Description Retrieve the current status of a filing.
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Param filing_id path string true "Filing ID"
// @Success 200 {object} models.ApiSuccessResponse{data=models.FilingStatusResponse}
// @Router /filings/{filing_id} [get]
func (api *API) HandleGetFilingStatus(w http.ResponseWriter, r *http.Request) {
	filingID := r.PathValue("filing_id")

	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	if api.Store == nil || !api.Store.Ready() {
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

// HandleSaveDraft godoc
// @Summary Save CT600 Draft
// @Description Store the current state of a CT600 return as a DRAFT filing so
// @Description it can be resumed or discarded later. No validation is applied —
// @Description drafts are incomplete by nature and never reach HMRC. Sending a
// @Description previously returned "draft_id" updates that draft in place;
// @Description omit it to create a new one. The request body is stored
// @Description verbatim as the draft snapshot.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param request body json.RawMessage true "Partial CT600 Filing Request"
// @Success 200 {object} models.ApiSuccessResponse{data=models.DraftSavedResponse}
// @Failure 401 {object} models.ApiResponse
// @Router /filings/drafts [post]
func (api *API) HandleSaveDraft(w http.ResponseWriter, r *http.Request) {
	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}
	if orgID == "" {
		writeJSON(w, http.StatusUnauthorized, apiErr("unauthenticated", "Sign-in required"))
		return
	}
	if api.Store == nil || !api.Store.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("db_unavailable", "Filing store is not configured"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", err.Error()))
		return
	}

	var partial struct {
		DraftID       string `json:"draft_id"`
		CompanyID     string `json:"company_id"`
		CompanyNumber string `json:"company_number"`
		UTR           string `json:"utr"`
		Period        *struct {
			End string `json:"end"`
		} `json:"period"`
		Environment string `json:"environment"`
	}
	if err := json.Unmarshal(body, &partial); err != nil {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", err.Error()))
		return
	}

	companyName := ""
	if partial.CompanyID != "" && api.Companies != nil {
		if company, err := api.Companies.GetCompany(r.Context(), orgID, partial.CompanyID); err == nil {
			companyName = company.CompanyName
			if partial.UTR == "" {
				partial.UTR = company.UTR
			}
			if partial.CompanyNumber == "" {
				partial.CompanyNumber = company.CompanyNumber
			}
		}
	}

	environment := resolveEnvironment(r, partial.Environment)

	filingID := partial.DraftID
	if filingID != "" {
		existing, err := api.Store.GetFiling(r.Context(), filingID)
		if err != nil || existing.OrgID != orgID || existing.Status != string(service.StateDraft) {
			writeJSON(w, http.StatusNotFound, apiErr("not_found", "Draft not found"))
			return
		}
	} else {
		filingID = newFilingID(environment)
	}

	record := &repository.FilingRecord{
		FilingID:      filingID,
		FilingType:    "ct600",
		OrgID:         orgID,
		CompanyID:     partial.CompanyID,
		CompanyNumber: partial.CompanyNumber,
		CompanyName:   companyName,
		UTR:           partial.UTR,
		Environment:   environment,
		Status:        string(service.StateDraft),
	}
	if partial.Period != nil {
		record.PeriodEnd = partial.Period.End
	}
	body = redactCredentials(body)
	if err := api.Store.UpsertDraft(r.Context(), record, body); err != nil {
		log.Printf("save draft: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, apiErr("db_unavailable", "Failed to save draft"))
		return
	}

	writeJSON(w, http.StatusOK, okResponse(models.DraftSavedResponse{
		FilingID: filingID,
		Status:   string(service.StateDraft),
	}))
}

// HandleDeleteFiling godoc
// @Summary Delete a Draft Filing
// @Description Permanently remove a filing. Only filings still in DRAFT state
// @Description can be deleted; anything submitted to HMRC is part of the audit
// @Description trail and returns 409.
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Param filing_id path string true "Filing ID"
// @Success 200 {object} models.ApiSuccessResponse{data=models.FilingDeletedResponse}
// @Failure 404 {object} models.ApiResponse
// @Failure 409 {object} models.ApiResponse
// @Router /filings/{filing_id} [delete]
func (api *API) HandleDeleteFiling(w http.ResponseWriter, r *http.Request) {
	filingID := r.PathValue("filing_id")
	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}
	if api.Store == nil || !api.Store.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("db_unavailable", "Filing store is not configured"))
		return
	}

	record, err := api.Store.GetFiling(r.Context(), filingID)
	if err != nil || orgID == "" || record.OrgID == "" || record.OrgID != orgID {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "Filing not found"))
		return
	}
	if record.Status != string(service.StateDraft) {
		writeJSON(w, http.StatusConflict, apiErr("not_deletable", "Only draft filings can be deleted"))
		return
	}

	deleted, err := api.Store.DeleteDraft(r.Context(), orgID, filingID)
	if err != nil {
		log.Printf("delete draft: %v", err)
		writeJSON(w, http.StatusInternalServerError, apiErr("db_error", "Failed to delete filing"))
		return
	}
	if !deleted {
		writeJSON(w, http.StatusConflict, apiErr("not_deletable", "Only draft filings can be deleted"))
		return
	}
	writeJSON(w, http.StatusOK, okResponse(models.FilingDeletedResponse{FilingID: filingID, Deleted: true}))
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
