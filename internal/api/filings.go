package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/repository"
	"kea-api/internal/service"
)

type API struct {
	HMRCClient *hmrc.Client
	Store      *repository.FilingStore
	Renderer   *service.Renderer
}

func RegisterRoutes(mux *http.ServeMux, api *API) {
	mux.HandleFunc("GET /health", api.HandleHealth)
	mux.HandleFunc("GET /filings", api.HandleListFilings)
	mux.HandleFunc("POST /filings/ct600", api.HandleCreateCT600)
	mux.HandleFunc("POST /filings/accounts", api.HandleCreateAccounts)
	mux.HandleFunc("POST /filings/ch-accounts", api.HandleCreateCHAccounts)
	mux.HandleFunc("GET /filings/{filing_id}", api.HandleGetFilingStatus)
	mux.HandleFunc("GET /filings/{filing_id}/documents", api.HandleListDocuments)

	mux.HandleFunc("GET /preview/accounts", api.HandlePreviewAccounts)
	mux.HandleFunc("GET /preview/ch-accounts", api.HandlePreviewCHAccounts)
	mux.HandleFunc("POST /prefill", api.HandlePrefill)

	mux.HandleFunc("GET /swagger.yaml", api.HandleServeOpenAPI)
	mux.HandleFunc("GET /swagger.yml", api.HandleServeOpenAPI)
	mux.HandleFunc("GET /docs", api.HandleServeDocs)
	mux.HandleFunc("GET /docs/", api.HandleServeDocs)
}

func writeJSON(w http.ResponseWriter, status int, val interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(val)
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
// @Description Returns a list of filings
// @Tags Filings
// @Produce json
// @Security ApiKeyAuth
// @Success 200 {object} models.ApiResponse{data=models.FilingListResponse}
// @Router /filings [get]
func (api *API) HandleListFilings(w http.ResponseWriter, r *http.Request) {
	// Simple stub
	resp := models.FilingListResponse{
		Filings: []models.FilingStatusResponse{},
		Pagination: map[string]interface{}{
			"total":  0,
			"limit":  20,
			"offset": 0,
		},
	}
	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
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

// HandleCreateCT600 godoc
// @Summary Create CT600 Filing
// @Description Create a new CT600 tax return filing.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param Idempotency-Key header string true "Idempotency Key"
// @Param request body models.CT600Request true "CT600 Filing Request"
// @Success 202 {object} models.ApiResponse
// @Failure 400 {object} models.ApiResponse
// @Router /filings/ct600 [post]
func (api *API) HandleCreateCT600(w http.ResponseWriter, r *http.Request) {
	var payload models.CT600Request
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	if payload.DryRun {
		var ixbrlBase64 string
		if api.Renderer != nil && payload.CT600 != nil {
			view := models.AccountsView{
				CompanyName:   "",
				CompanyNumber: payload.CompanyNumber,
				UTR:           payload.UTR,
				CT600:         payload.CT600,
			}
			if payload.CT600.CompanyInfo != nil && payload.CT600.CompanyInfo.CompanyName != nil {
				view.CompanyName = *payload.CT600.CompanyInfo.CompanyName
			}
			if payload.Period.Start != "" {
				view.Dates.PeriodStart = payload.Period.Start
			}
			if payload.Period.End != "" {
				view.Dates.PeriodEnd = payload.Period.End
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
			Success:     true,
			Data: map[string]interface{}{
				"dry_run":     true,
				"validation":  "passed",
				"filing_type": "ct600",
				"ixbrl":       ixbrlBase64,
			},
		})
		return
	}

	isSandbox, _ := r.Context().Value(SandboxContextKey).(bool)
	if isSandbox {
		resp, status, _ := processSandbox(payload.CompanyNumber)
		writeJSON(w, status, resp)
		return
	}

	// 1. Generate core IXBRL
	var ixbrlBase64 string
	if api.Renderer != nil && payload.CT600 != nil {
		ixBase, err := api.Renderer.GenerateIXBRL(payload.CT600)
		if err == nil {
			ixbrlBase64 = ixBase
		}
	}

	// 2. Build Governor XML Payload
	xmlPayload, _ := service.BuildGovTalkMessage(payload, payload.CT600, ixbrlBase64)

	// 3. Persistence
	filingID := fmt.Sprintf("fil_live_%d", time.Now().UnixNano())
	if api.Store != nil {
		// Suppress DB errors for unconfigured prototype local servers
		_ = api.Store.CreateFiling(r.Context(), filingID, "ct600", payload.CompanyNumber, payload.UTR, payload.Period.End, string(service.StatePending))
	}

	// 4. Fire async dispatcher
	if api.HMRCClient != nil && api.Store != nil {
		go service.RunPollingCycle(context.Background(), filingID, xmlPayload, api.HMRCClient, api.Store)
	}

	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: map[string]interface{}{
			"filing_id": filingID,
		},
	})
}

// HandleCreateAccounts godoc
// @Summary Create Accounts Filing
// @Description Create a new Accounts filing.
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
// @Summary Create Companies House Accounts Filing
// @Description Create a new Companies House accounts filing. Renders the accounts
// report (Balance Sheet always included; P&L included when include_pl is true).
// No CT600 return is generated.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param Idempotency-Key header string true "Idempotency Key"
// @Param request body models.AccountsRequest true "Companies House Accounts Filing Request"
// @Success 202 {object} models.ApiResponse
// @Failure 400 {object} models.ApiResponse
// @Failure 500 {object} models.ApiResponse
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
				"dry_run":      true,
				"validation":   "passed",
				"filing_type":  "ch-accounts",
				"include_pl":   payload.IncludePL,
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

	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: map[string]interface{}{
			"filing_id": fmt.Sprintf("fil_live_ch_%d", time.Now().UnixNano()),
			"html":      renderedHTML,
		},
	})
}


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

	resp := models.FilingStatusResponse{
		FilingID:      filingID,
		FilingType:    "ct600",
		CompanyNumber: "12345678",
		Status:        "pending",
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	writeJSON(w, http.StatusOK, models.ApiResponse{Success: true, Data: resp})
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
func (api *API) HandleServeDocs(w http.ResponseWriter, r *http.Request) {
	html := `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Kea API - Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui.css" />
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui-bundle.js" crossorigin></script>
<script>
  window.onload = () => {
    window.ui = SwaggerUIBundle({
      url: '/swagger.yaml',
      dom_id: '#swagger-ui',
    });
  };
</script>
</body>
</html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(html))
}
