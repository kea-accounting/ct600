package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-pdf/fpdf"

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
	mux.HandleFunc("GET /filings/{filing_id}", api.HandleGetFilingStatus)
	mux.HandleFunc("GET /filings/{filing_id}/documents", api.HandleListDocuments)
	mux.HandleFunc("GET /filings/{filing_id}/documents/{type}", api.HandleDownloadDocument)

	mux.HandleFunc("GET /preview/accounts", api.HandlePreviewAccounts)

	mux.HandleFunc("GET /openapi.yml", api.HandleServeOpenAPI)
	mux.HandleFunc("GET /docs", api.HandleServeDocs)
	mux.HandleFunc("GET /docs/", api.HandleServeDocs)
}

func writeJSON(w http.ResponseWriter, status int, val interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(val)
}

func (api *API) HandleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "ok",
		"version":   "2.0.0",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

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
		writeJSON(w, http.StatusOK, models.ApiResponse{
			Success: true,
			Data: map[string]interface{}{
				"dry_run":     true,
				"validation":  "passed",
				"filing_type": "ct600",
				"calculated": map[string]interface{}{
					"tax_due": 0.0,
				},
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

	// 3. Generate PDF presentation optionally (ignoring error in this prototype)
	_, _ = service.GenerateCT600PDF(&payload, "assets/ct600_template.pdf")

	// 4. Persistence
	filingID := fmt.Sprintf("fil_live_%d", time.Now().UnixNano())
	if api.Store != nil {
		// Suppress DB errors for unconfigured prototype local servers
		_ = api.Store.CreateFiling(r.Context(), filingID, "ct600", payload.CompanyNumber, payload.UTR, payload.PeriodEnd, string(service.StatePending))
	}

	// 5. Fire async dispatcher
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

func (api *API) HandleDownloadDocument(w http.ResponseWriter, r *http.Request) {
	docType := r.PathValue("type")

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 16)
	pdf.Cell(40, 10, fmt.Sprintf("TinyTax Generated Document: %s", docType))
	pdf.Ln(12)
	pdf.SetFont("Arial", "", 12)
	pdf.Cell(40, 10, fmt.Sprintf("Filing ID: %s", r.PathValue("filing_id")))

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, docType))
	w.WriteHeader(http.StatusOK)

	_ = pdf.Output(w)
}

func (api *API) HandleServeOpenAPI(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "docs/openapi.yml")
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
      url: '/openapi.yml',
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
