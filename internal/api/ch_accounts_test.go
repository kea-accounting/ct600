package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kea-api/internal/ch/filing"
	"kea-api/internal/models"
	"kea-api/internal/repository"
)

// chTestAccounts is a minimal inline-XBRL document. Validation only checks that
// the inline XBRL namespace is present, so this is enough to get past it.
var chTestAccounts = []byte(`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:ix="http://www.xbrl.org/2013/inlineXBRL"><body>Accounts</body></html>`)

func chTestRequest(t *testing.T) models.CHAccountsRequest {
	t.Helper()
	return models.CHAccountsRequest{
		CompanyNumber:             "01234567",
		CompanyAuthenticationCode: "ABCD1234",
		CompanyName:               "TEST COMPANY LIMITED",
		MadeUpDate:                "2025-03-31",
		DateSigned:                "2026-01-15",
		AccountsIXBRL:             base64.StdEncoding.EncodeToString(chTestAccounts),
		Confirmation:              models.LiveConfirmation,
	}
}

// newCHTestAPI builds an API in MOCK_MODE with in-memory stores, which is how
// the endpoint is exercised without Companies House credentials or a network.
func newCHTestAPI(t *testing.T) *API {
	t.Helper()
	store := repository.NewMemoryFilingStore()
	return &API{
		Store:      store,
		CHCounters: store,
		Mock:       true,
	}
}

func postCH(t *testing.T, api *API, req models.CHAccountsRequest) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", strings.NewReader(string(body)))
	w := httptest.NewRecorder()
	api.HandleCreateCHAccounts(w, r)
	return w
}

// TestRedactCHCredentials is the security-critical case: the company
// authentication code authorises a legal filing and must never reach the
// database, while everything else is kept so the submission can be
// reconstructed.
func TestRedactCHCredentials(t *testing.T) {
	original := `{"company_number":"01234567","company_authentication_code":"SECRET1234","company_name":"Acme Ltd","made_up_date":"2025-03-31"}`

	got := redactCHCredentials([]byte(original))
	if strings.Contains(string(got), "SECRET1234") {
		t.Fatalf("company authentication code survived redaction: %s", got)
	}

	var stored map[string]any
	if err := json.Unmarshal(got, &stored); err != nil {
		t.Fatalf("redacted body is not valid JSON: %v", err)
	}
	if stored["company_number"] != "01234567" {
		t.Errorf("company_number was altered: %v", stored["company_number"])
	}
	if stored["company_name"] != "Acme Ltd" {
		t.Errorf("company_name was altered: %v", stored["company_name"])
	}
	if stored["made_up_date"] != "2025-03-31" {
		t.Errorf("made_up_date was altered: %v", stored["made_up_date"])
	}
	if stored["company_authentication_code"] != nil {
		t.Errorf("company_authentication_code = %v, want null", stored["company_authentication_code"])
	}
}

func TestRedactCHCredentialsLeavesUnrelatedBodiesAlone(t *testing.T) {
	in := `{"company_number":"01234567"}`
	if got := string(redactCHCredentials([]byte(in))); got != in {
		t.Errorf("body without a credential was altered: %s", got)
	}
	// A body that is not JSON at all is returned unchanged rather than
	// mangled, matching redactCredentials.
	if got := string(redactCHCredentials([]byte("not json"))); got != "not json" {
		t.Errorf("non-JSON body was altered: %s", got)
	}
}

// TestSubmissionSnapshotHasNoAuthenticationCode proves the stored filing record
// does not carry the secret, not merely that the helper does.
func TestSubmissionSnapshotHasNoAuthenticationCode(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")
	rec := postCH(t, api, chTestRequest(t))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rec.Code, rec.Body)
	}

	var resp struct {
		Data models.CHAccountsCreatedResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	filingID := resp.Data.FilingID
	if filingID == "" {
		t.Fatalf("no filing_id in response: %s", rec.Body)
	}

	stored, err := api.Store.GetFiling(context.Background(), filingID)
	if err != nil {
		t.Fatalf("GetFiling: %v", err)
	}
	if strings.Contains(string(stored.Payload), "ABCD1234") {
		t.Fatalf("stored payload contains the company authentication code: %s", stored.Payload)
	}
	if stored.CHSubmissionID == "" {
		t.Error("expected the submission number to be recorded on the filing")
	}
}

func TestCHAccountsRequiresLiveConfirmation(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	req := chTestRequest(t)
	req.Confirmation = ""

	rec := postCH(t, api, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := apiErrorCode(t, rec.Body.Bytes()); code != "live_confirmation_required" {
		t.Errorf("code = %q, want live_confirmation_required", code)
	}
}

func TestCHAccountsFailsClosedWhenUnconfigured(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "")
	t.Setenv("CH_AUTHENTICATION_VALUE", "")

	rec := postCH(t, api, chTestRequest(t))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 when presenter credentials are absent", rec.Code)
	}
	if code := apiErrorCode(t, rec.Body.Bytes()); code != "ch_filing_unavailable" {
		t.Errorf("code = %q, want ch_filing_unavailable", code)
	}
}

func TestCHAccountsValidationErrors(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	req := chTestRequest(t)
	req.CompanyNumber = ""
	req.MadeUpDate = "31/03/2025"
	req.AccountsIXBRL = "not base64!!"

	rec := postCH(t, api, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := apiErrorCode(t, rec.Body.Bytes()); code != "validation_error" {
		t.Errorf("code = %q, want validation_error", code)
	}
}

// TestCHAccountsDryRunSucceedsWithoutConfirmation checks the preflight path: no
// submission number may be spent, so nothing is recorded and no confirmation is
// demanded.
func TestCHAccountsDryRunSucceedsWithoutConfirmation(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	req := chTestRequest(t)
	req.DryRun = true
	req.Confirmation = ""

	rec := postCH(t, api, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
	}

	var resp struct {
		Data models.CHAccountsCreatedResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !resp.Data.DryRun {
		t.Error("expected dry_run to be reported")
	}
	if resp.Data.SubmissionID != "" {
		t.Errorf("dry run allocated submission number %q; it must not", resp.Data.SubmissionID)
	}
}

func TestCHAccountsMockSubmitsAndRecords(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	rec := postCH(t, api, chTestRequest(t))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}

	var resp struct {
		Data models.CHAccountsCreatedResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.SubmissionID != "S00001" {
		t.Errorf("submission_id = %q, want S00001", resp.Data.SubmissionID)
	}
	if resp.Data.Status != "ACCEPTED" {
		t.Errorf("status = %q, want ACCEPTED in mock mode", resp.Data.Status)
	}
}

// TestCHAccountsCountersAreSharedAcrossOrgs is the property that makes the
// counter presenter-scoped: Companies House requires submission numbers to be
// unique across the presenter, so two organizations filing through the same
// presenter must not collide.
func TestCHAccountsCountersAreSharedAcrossOrgs(t *testing.T) {
	store := repository.NewMemoryFilingStore()

	first, err := store.NextCHSubmissionID(context.Background(), "PRESENTER")
	if err != nil {
		t.Fatalf("NextCHSubmissionID: %v", err)
	}
	second, err := store.NextCHSubmissionID(context.Background(), "PRESENTER")
	if err != nil {
		t.Fatalf("NextCHSubmissionID: %v", err)
	}
	if first != 1 || second != 2 {
		t.Errorf("submission IDs = %d, %d; want 1, 2", first, second)
	}

	// A different presenter has its own sequence.
	other, err := store.NextCHSubmissionID(context.Background(), "OTHER_PRESENTER")
	if err != nil {
		t.Fatalf("NextCHSubmissionID: %v", err)
	}
	if other != 1 {
		t.Errorf("a second presenter should start its own sequence, got %d", other)
	}

	if got := filing.FormatSubmissionNumber(second); got != "S00002" {
		t.Errorf("FormatSubmissionNumber(2) = %q, want S00002", got)
	}
}

func TestCHCounterAdapter(t *testing.T) {
	store := repository.NewMemoryFilingStore()
	c := chCounter{store: store, presenterID: "PRESENTER"}
	ctx := context.Background()

	tx, err := c.NextTransactionID(ctx)
	if err != nil {
		t.Fatalf("NextTransactionID: %v", err)
	}
	if tx != "1" {
		t.Errorf("transaction ID = %q, want 1", tx)
	}
	sub, err := c.NextSubmissionNumber(ctx)
	if err != nil {
		t.Fatalf("NextSubmissionNumber: %v", err)
	}
	if sub != "S00001" {
		t.Errorf("submission number = %q, want S00001", sub)
	}
}

func TestCHErrorResponseMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "authentication",
			err:        &filing.APIError{Kind: filing.KindAuthentication, Number: "502", Text: "bad code"},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "ch_authentication_failed",
		},
		{
			name:       "validation",
			err:        &filing.APIError{Kind: filing.KindValidation, Number: "100", Text: "bad document"},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "ch_validation_failed",
		},
		{
			name:       "accounts corruption",
			err:        &filing.APIError{Kind: filing.KindAccountsCorruption, Number: "9999"},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "ch_accounts_invalid",
		},
		{
			name:       "other gateway error",
			err:        &filing.APIError{Kind: filing.KindGateway, Number: "1234"},
			wantStatus: http.StatusBadGateway,
			wantCode:   "ch_gateway_error",
		},
		{
			name:       "transport",
			err:        &filing.TransportError{Kind: filing.TransportNetwork, Op: "SubmitAccounts"},
			wantStatus: http.StatusBadGateway,
			wantCode:   "ch_gateway_unavailable",
		},
		{
			name:       "not configured",
			err:        filing.ErrNotConfigured,
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "ch_filing_unavailable",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, status := chErrorResponse("", tc.err)
			if status != tc.wantStatus {
				t.Errorf("status = %d, want %d", status, tc.wantStatus)
			}
			if resp.Error == nil || resp.Error.Code != tc.wantCode {
				t.Errorf("code = %v, want %q", resp.Error, tc.wantCode)
			}
		})
	}
}

// TestCHErrorResponseCarriesSubmissionNumber covers the ambiguous case: a
// transport failure may still have reached Companies House, so the response
// must tell the caller which submission to look up rather than inviting a retry.
func TestCHErrorResponseCarriesSubmissionNumber(t *testing.T) {
	resp, status := chErrorResponse("S00042", &filing.TransportError{Kind: filing.TransportNetwork, Op: "SubmitAccounts"})
	if status != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", status)
	}
	if !strings.Contains(resp.Error.Message, "S00042") {
		t.Errorf("message = %q, want it to name submission S00042", resp.Error.Message)
	}
	if !strings.Contains(resp.Error.Message, "before resubmitting") {
		t.Errorf("message = %q, want it to warn against resubmitting", resp.Error.Message)
	}
}

func apiErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var resp struct {
		Error *models.ApiError `json:"error"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("decode: %v (body=%s)", err, body)
	}
	if resp.Error == nil {
		t.Fatalf("no error in response: %s", body)
	}
	return resp.Error.Code
}

// postCHAsSession posts the request as a web-session caller carrying the given
// feature flags, which is how the WorkOS rollout gate is exercised.
func postCHAsSession(t *testing.T, api *API, req models.CHAccountsRequest, flags []string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/filings/ch-accounts", strings.NewReader(string(body)))
	r = setSessionIdentity(r, flags)
	w := httptest.NewRecorder()
	api.HandleCreateCHAccounts(w, r)
	return w
}

// TestCHAccountsGatedBehindFeatureFlag checks the rollout gate: a web-session
// caller without the flag is refused, and nothing is submitted.
func TestCHAccountsGatedBehindFeatureFlag(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	rec := postCHAsSession(t, api, chTestRequest(t), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 without the feature flag", rec.Code)
	}
	if code := apiErrorCode(t, rec.Body.Bytes()); code != "ch_filing_not_enabled" {
		t.Errorf("code = %q, want ch_filing_not_enabled", code)
	}

	// No submission number may have been consumed by a refused request.
	next, err := api.CHCounters.NextCHSubmissionID(context.Background(), "PRESENTER")
	if err != nil {
		t.Fatalf("NextCHSubmissionID: %v", err)
	}
	if next != 1 {
		t.Errorf("next submission ID = %d, want 1: a refused request must not consume one", next)
	}
}

func TestCHAccountsAllowedWithFeatureFlag(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	rec := postCHAsSession(t, api, chTestRequest(t), []string{FeatureFlagCHFiling})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 with the feature flag enabled; body=%s", rec.Code, rec.Body)
	}
}

// TestCHAccountsDryRunAvailableWithoutFeatureFlag lets a client integration-test
// against the endpoint before the rollout flag is turned on. A dry run spends
// no submission number and contacts nothing.
func TestCHAccountsDryRunAvailableWithoutFeatureFlag(t *testing.T) {
	api := newCHTestAPI(t)
	t.Setenv("CH_PRESENTER_ID", "PRESENTER")
	t.Setenv("CH_AUTHENTICATION_VALUE", "AUTHENT")

	req := chTestRequest(t)
	req.DryRun = true
	req.Confirmation = ""

	rec := postCHAsSession(t, api, req, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a dry run without the flag; body=%s", rec.Code, rec.Body)
	}
}
