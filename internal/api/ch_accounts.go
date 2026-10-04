package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"kea-api/internal/ch/filing"
	"kea-api/internal/models"
	"kea-api/internal/repository"
	"kea-api/internal/service"
)

// chAccountsBodyLimit bounds the request body. It is larger than the CT600
// handler's because this request carries a base64-encoded iXBRL document;
// Companies House caps a filing message at 25MB, but statutory accounts are
// orders of magnitude smaller than that, so 8MB is generous while still
// bounding what one request can allocate.
const chAccountsBodyLimit = 8 << 20

// chDefaultCompanyType is the Companies House company type code assumed when
// the caller does not supply one.
const chDefaultCompanyType = "EW"

// chDefaultFilename is the name an accounts document is stored under when the
// caller does not choose one.
const chDefaultFilename = "accounts.html"

// chFilingType is the FilingRecord type for a Companies House accounts filing.
const chFilingType = "ch_accounts"

// chPresenterConfig reads the operator-wide Software Filing settings. These are
// Kea's, not a customer's: Companies House issues one presenter account to the
// operator, and every filing Kea submits is addressed by it.
//
// The presenter's credentials are configuration, never per-filing input. The
// company authentication code is the opposite — it belongs to the company being
// filed for and arrives with the request, and is never stored.
type chPresenterConfig struct {
	PresenterID         string
	AuthenticationValue string
	Email               string
	PackageReference    string
	GatewayURL          string
	// testFlag maps to the envelope's GatewayTest flag.
	testFlag string
}

func chPresenterFromEnv() chPresenterConfig {
	return chPresenterConfig{
		PresenterID:         os.Getenv("CH_PRESENTER_ID"),
		AuthenticationValue: os.Getenv("CH_AUTHENTICATION_VALUE"),
		Email:               os.Getenv("CH_PRESENTER_EMAIL"),
		PackageReference:    os.Getenv("CH_PACKAGE_REFERENCE"),
		GatewayURL:          os.Getenv("CH_GATEWAY_URL"),
		testFlag:            os.Getenv("CH_GATEWAY_TEST_FLAG"),
	}
}

// configured reports whether the operator credentials are present, so the
// endpoint can fail closed with a clear message instead of building a client
// that cannot authenticate. The values are never logged.
func (p chPresenterConfig) configured() bool {
	return p.PresenterID != "" && p.AuthenticationValue != ""
}

// chCounter adapts the repository's presenter-scoped Software Filing counters to
// the filing.Counter interface. Companies House requires the identifiers to be
// unique across the presenter, so this deliberately does not take an
// organization.
type chCounter struct {
	store       repository.CHCounterRepository
	presenterID string
}

func (c chCounter) NextTransactionID(ctx context.Context) (string, error) {
	n, err := c.store.NextCHTransactionID(ctx, c.presenterID)
	if err != nil {
		return "", fmt.Errorf("companies house transaction id: %w", err)
	}
	return strconv.FormatInt(n, 10), nil
}

func (c chCounter) NextSubmissionNumber(ctx context.Context) (string, error) {
	n, err := c.store.NextCHSubmissionID(ctx, c.presenterID)
	if err != nil {
		return "", fmt.Errorf("companies house submission number: %w", err)
	}
	return filing.FormatSubmissionNumber(n), nil
}

// HandleCreateCHAccounts godoc
// @Summary Submit Statutory Accounts to Companies House
// @Description Submits an iXBRL statutory accounts document to Companies House over the Software Filing API.
// @Description
// @Description The accounts document is supplied by the caller as base64 and must conform to a taxonomy Companies House accepts (UK-IFRS, FRS 102, FRS 105). Kea's renderer targets the HMRC CT600 computational taxonomy, so its output is not a Companies House document and must not be posted here.
// @Description
// @Description company_authentication_code authorises the filing for the company. It is collected per filing and never stored. Presenter credentials are operator configuration (CH_PRESENTER_ID, CH_AUTHENTICATION_VALUE) and are not accepted from the request.
// @Description
// @Description Companies House has no sandbox for accounts filing, so a real submission always requires confirmation="FILE_LIVE". Use dry_run to preflight without spending a submission number.
// @Description
// @Description On success the response carries the submission_id (S00001 form) that Companies House knows the filing by. It is allocated before the request is sent, so it is returned even when the outcome is unknown — resolve an ambiguous failure with GET /filings/{filing_id} rather than resubmitting.
// @Tags Filings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param request body models.CHAccountsRequest true "Companies House Accounts Filing Request"
// @Success 200 {object} models.ApiSuccessResponse{data=models.CHAccountsCreatedResponse} "Dry run (dry_run: true)"
// @Success 202 {object} models.ApiSuccessResponse{data=models.CHAccountsCreatedResponse} "Submitted (dry_run: false)"
// @Failure 400 {object} models.ApiResponse
// @Failure 422 {object} models.ApiResponse "Companies House rejected the request"
// @Failure 502 {object} models.ApiResponse "Companies House gateway unavailable"
// @Router /filings/ch-accounts [post]
func (api *API) HandleCreateCHAccounts(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, chAccountsBodyLimit))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	var req models.CHAccountsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: err.Error()},
		})
		return
	}

	// Validate before anything is allocated. A rejected request must not burn a
	// submission number.
	validation := models.ValidateCHAccounts(req, !req.DryRun)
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

	// A dry run is purely local: it validates the request and the document and
	// contacts nothing. It therefore runs before the configuration, rollout and
	// confirmation gates, so a client can integration-test against a server
	// that has no presenter credentials and no flag.
	if req.DryRun {
		writeJSON(w, http.StatusOK, models.ApiResponse{
			Success: true,
			Data: models.CHAccountsCreatedResponse{
				CompanyNumber: req.CompanyNumber,
				Status:        "dry_run",
				DryRun:        true,
				Validation:    "passed",
				Warnings:      validation.Warnings,
			},
		})
		return
	}

	presenter := chPresenterFromEnv()
	if !presenter.configured() {
		writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
			Success: false,
			Error: &models.ApiError{
				Code:    "ch_filing_unavailable",
				Message: "Companies House filing is not configured on this server",
			},
		})
		return
	}

	orgID := ""
	if id := identityFromContext(r); id != nil {
		orgID = id.OrgID
	}

	companyName := strings.TrimSpace(req.CompanyName)
	companyID := req.CompanyID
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
		if company.CompanyNumber != req.CompanyNumber {
			writeJSON(w, http.StatusBadRequest, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "invalid_request", Message: "company_number does not match the saved company"},
			})
			return
		}
		if companyName == "" {
			companyName = company.CompanyName
		}
	}

	// Companies House filing is rolled out behind a feature flag: it spends
	// real presenter credentials and files a legally effective document. A
	// disabled account is told the route is off rather than being quietly
	// routed anywhere else. Dry runs above stay available so a client can be
	// integration-tested before the flag is turned on.
	if id := identityFromContext(r); id != nil && id.Kind == "session" && !id.HasFeatureFlag(FeatureFlagCHFiling) {
		writeJSON(w, http.StatusForbidden, models.ApiResponse{
			Success: false,
			Error: &models.ApiError{
				Code:    "ch_filing_not_enabled",
				Message: "Companies House filing is not enabled for this account",
			},
		})
		return
	}

	// Companies House has no sandbox for accounts filing, so a real filing is
	// legally effective the moment it is accepted. It therefore always needs
	// the explicit typed confirmation.
	if req.Confirmation != models.LiveConfirmation {
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error: &models.ApiError{
				Code:    "live_confirmation_required",
				Message: `Companies House filings require confirmation="FILE_LIVE"`,
			},
		})
		return
	}

	// The counters must be durable: Companies House rejects a reused
	// transaction ID or submission number, so a counter that resets on restart
	// would have the gateway reject the first filing after every deployment.
	counters := api.CHCounters
	if counters == nil || !counters.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "db_unavailable", Message: "Companies House counters are not configured"},
		})
		return
	}
	counter := chCounter{store: counters, presenterID: presenter.PresenterID}

	cfg := filing.Config{
		PresenterID:               presenter.PresenterID,
		AuthenticationValue:       presenter.AuthenticationValue,
		CompanyNumber:             req.CompanyNumber,
		CompanyAuthenticationCode: req.CompanyAuthenticationCode,
		CompanyType:               req.CompanyType,
		Email:                     presenter.Email,
		ContactName:               req.ContactName,
		ContactNumber:             req.ContactNumber,
		PackageReference:          presenter.PackageReference,
		GatewayURL:                presenter.GatewayURL,
		TestFlag:                  presenter.testFlag,
	}
	if cfg.CompanyType == "" {
		cfg.CompanyType = chDefaultCompanyType
	}

	filename := req.Filename
	if filename == "" {
		filename = chDefaultFilename
	}
	documentDate := req.DocumentDate
	if documentDate == "" {
		documentDate = req.MadeUpDate
	}

	document, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.AccountsIXBRL))
	if err != nil {
		// ValidateCHAccounts already rejects this, so reaching here means the
		// two disagreed; fail rather than send something malformed.
		writeJSON(w, http.StatusBadRequest, models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "invalid_request", Message: "accounts_ixbrl is not valid base64"},
		})
		return
	}

	// A Companies House filing has no sandbox, so it is always live.
	const environment = models.EnvLive
	filingID := newFilingID(environment)

	// Record the filing before submitting. If persistence fails here nothing
	// has been sent; the reverse order would leave a submission at Companies
	// House that this platform has no record of.
	if api.Store != nil && api.Store.Ready() {
		snapshot := redactCHCredentials(body)
		if err := api.Store.CreateFiling(r.Context(), filingID, chFilingType, orgID, companyID,
			req.CompanyNumber, companyName, "", req.MadeUpDate, environment,
			string(service.StatePending), snapshot); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "db_unavailable", Message: "Failed to record filing"},
			})
			return
		}
	}

	// Under MOCK_MODE nothing leaves the process, but the submission number is
	// still drawn from the counter. Hardcoding one would let a local run pass
	// while teaching the caller that submission numbers repeat — and the
	// counter is the thing most likely to be wrong on a first real filing.
	if api.Mock {
		submissionID, err := counter.NextSubmissionNumber(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "db_unavailable", Message: "Could not allocate a submission number"},
			})
			return
		}
		_ = api.Store.UpdateCHState(r.Context(), filingID, string(service.StateAccepted), chStatusAcceptedMock, submissionID)
		writeJSON(w, http.StatusAccepted, models.ApiResponse{
			Success: true,
			Data: models.CHAccountsCreatedResponse{
				FilingID:      filingID,
				SubmissionID:  submissionID,
				CompanyNumber: req.CompanyNumber,
				Status:        string(service.StateAccepted),
			},
		})
		return
	}

	// The registered company name must match Companies House's record or the
	// submission is rejected, so resolve it from the gateway when the caller
	// has not supplied it.
	if companyName == "" {
		lookupClient, err := filing.NewClient(cfg, counter)
		if err != nil {
			api.failCHFiling(w, r, filingID, err)
			return
		}
		data, err := lookupClient.GetCompanyData(r.Context(), req.MadeUpDate)
		if err != nil {
			api.failCHFiling(w, r, filingID, fmt.Errorf("resolve company name: %w", err))
			return
		}
		companyName = data.CompanyName
	}

	client, err := filing.NewClient(cfg, counter)
	if err != nil {
		api.failCHFiling(w, r, filingID, err)
		return
	}

	submissionID, submitErr := client.SubmitAccounts(r.Context(), filing.AccountsRequest{
		CompanyName:  companyName,
		Accounts:     document,
		Filename:     filename,
		DateSigned:   req.DateSigned,
		DocumentDate: documentDate,
	})

	if submitErr != nil {
		api.failCHFiling(w, r, filingID, submitErr)
		// Surface the submission number when one was allocated: a transport
		// failure leaves the submission's fate unknown, and this is the only
		// way the caller can resolve it. Resubmitting instead would spend a
		// second submission number and could file the accounts twice.
		if submissionID != "" {
			resp, status := chErrorResponse(submissionID, submitErr)
			writeJSON(w, status, resp)
			return
		}
		resp, status := chErrorResponse("", submitErr)
		writeJSON(w, status, resp)
		return
	}

	if err := api.Store.UpdateCHState(r.Context(), filingID, string(service.StatePolling), chStatusSubmitted, submissionID); err != nil {
		log.Printf("ch: filing %s: could not record submission %s: %v", filingID, submissionID, err)
	}

	// Resolve the submission's fate in the background; the caller polls the
	// filing endpoint in the meantime.
	go service.RunCHStatusPolling(context.Background(), filingID, submissionID, client, api.Store)

	writeJSON(w, http.StatusAccepted, models.ApiResponse{
		Success: true,
		Data: models.CHAccountsCreatedResponse{
			FilingID:      filingID,
			SubmissionID:  submissionID,
			CompanyNumber: req.CompanyNumber,
			Status:        string(service.StatePolling),
		},
	})
}

// Status values recorded against a Companies House filing before Companies
// House has reported one of its own.
const (
	chStatusSubmitted    = "submitted"
	chStatusAcceptedMock = "accepted"
)

// failCHFiling marks a Companies House filing rejected. It is best-effort: the
// caller is about to receive the underlying error either way, and failing to
// record the state must not mask it.
func (api *API) failCHFiling(w http.ResponseWriter, r *http.Request, filingID string, cause error) {
	if api.Store == nil || filingID == "" {
		return
	}
	if err := api.Store.UpdateCHState(r.Context(), filingID, string(service.StateRejected), "rejected", ""); err != nil {
		log.Printf("ch: filing %s: could not record rejection: %v", filingID, err)
	}
}

// chErrorResponse maps a filing error onto an API response.
//
// An error the gateway reported is the caller's problem — a wrong company
// authentication code or a document Companies House will not accept — so it is
// a 422. A failure to complete the round trip is ours, so it is a 502.
func chErrorResponse(submissionID string, err error) (models.ApiResponse, int) {
	var apiErr *filing.APIError
	if errors.As(err, &apiErr) {
		code, status := "ch_gateway_error", http.StatusBadGateway
		switch apiErr.Kind {
		case filing.KindAuthentication:
			code, status = "ch_authentication_failed", http.StatusUnprocessableEntity
		case filing.KindValidation:
			code, status = "ch_validation_failed", http.StatusUnprocessableEntity
		case filing.KindAccountsCorruption:
			code, status = "ch_accounts_invalid", http.StatusUnprocessableEntity
		}
		message := apiErr.Error()
		return models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: code, Message: message},
		}, status
	}

	var trErr *filing.TransportError
	if errors.As(err, &trErr) {
		message := trErr.Error()
		if submissionID != "" {
			message += fmt.Sprintf("; the submission was numbered %s and may have been received — check its status before resubmitting", submissionID)
		}
		return models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "ch_gateway_unavailable", Message: message},
		}, http.StatusBadGateway
	}

	if errors.Is(err, filing.ErrNotConfigured) {
		return models.ApiResponse{
			Success: false,
			Error:   &models.ApiError{Code: "ch_filing_unavailable", Message: err.Error()},
		}, http.StatusServiceUnavailable
	}

	return models.ApiResponse{
		Success: false,
		Error:   &models.ApiError{Code: "ch_filing_failed", Message: err.Error()},
	}, http.StatusBadGateway
}

// redactCHCredentials strips the company authentication code from a raw request
// body before it is persisted. The code authorises a legal filing, so it is
// treated exactly like a Government Gateway password: collected at filing time
// and never written to the database.
func redactCHCredentials(body []byte) []byte {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(body, &stored); err != nil {
		return body
	}
	if _, ok := stored["company_authentication_code"]; ok {
		stored["company_authentication_code"] = json.RawMessage(`null`)
		if redacted, err := json.Marshal(stored); err == nil {
			return redacted
		}
	}
	return body
}
