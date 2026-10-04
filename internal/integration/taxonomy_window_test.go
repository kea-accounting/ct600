//go:build integration

package integration

import (
	"os"
	"testing"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/service"
)

// HMRC rejects a return with error 3320 when the accounting period falls
// outside the window of the computation taxonomy the return references:
//
//	The period to which this Return's Computation applies does not coincide
//	with the effective from/to dates of the referenced Computation Taxonomy.
//
// Two explanations are worth separating for a filing whose accounting period
// is both unusually long (a change of accounting date) and recent:
//
//	A. the period is too long, or spans two financial years;
//	B. the period ends after the referenced taxonomy's last accepted
//	   accounting period end — 31 March 2026 for "Corporation Tax
//	   computational 2024" (HMRC, Taxonomies accepted by HMRC, s.1.1).
//
// Now that the computation taxonomy is selected from the accounting period
// end date, every one of these should be accepted: the two that previously
// failed with 3320 now reference the 2025 taxonomy, which HMRC's validator
// accepts.
//
// Runs against HMRC's External Test Service, needs HMRC_GATEWAY_USER_ID and
// HMRC_GATEWAY_PASSWORD, and costs one test submission per case.
func TestSandboxTaxonomyWindow(t *testing.T) {
	cases := []struct {
		name       string
		start, end string
		wantReject bool
		why        string
	}{
		{
			name:  "long period ending inside the 2024 window",
			start: "2025-04-01", end: "2026-03-31",
			wantReject: false,
			why:        "365 days — longer than the filed 306-day period — ending on the last day of the 2024 window",
		},
		{
			name:  "period starting outside the window but ending inside it",
			start: "2025-12-01", end: "2026-03-31",
			wantReject: false,
			why:        "same start as the filed period, end pulled back inside the 2024 window",
		},
		{
			name:  "short period ending past the 2024 window",
			start: "2026-03-01", end: "2026-04-30",
			wantReject: false,
			why:        "61 days, past the 2024 window, so filed under the 2025 taxonomy",
		},
		{
			name:  "the filed period",
			start: "2025-12-01", end: "2026-10-02",
			wantReject: false,
			why:        "the real filing: 306 days after a change of accounting date, filed under the 2025 taxonomy",
		},
	}

	if os.Getenv("HMRC_GATEWAY_USER_ID") == "" || os.Getenv("HMRC_GATEWAY_PASSWORD") == "" {
		t.Skip("HMRC_GATEWAY_USER_ID and HMRC_GATEWAY_PASSWORD not set; skipping sandbox test")
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := submitPeriodToSandbox(t, tc.start, tc.end)
			t.Logf("period %s..%s (%s): qualifier=%q errors=%v", tc.start, tc.end, tc.why, result.qualifier, result.errors)
			if result.inconclusive {
				t.Skipf("HMRC's test service did not resolve %s..%s within the poll budget; re-run to get a verdict", tc.start, tc.end)
			}

			got3320 := false
			for _, e := range result.errors {
				if containsNumber(e, "3320") {
					got3320 = true
				}
			}

			switch {
			case tc.wantReject && !got3320:
				t.Errorf("expected HMRC to reject %s..%s with 3320, got qualifier %q errors %v", tc.start, tc.end, result.qualifier, result.errors)
			case !tc.wantReject && got3320:
				// Either HMRC tightened the window, or our period handling
				// regressed. Both need looking at.
				t.Errorf("HMRC rejected %s..%s with 3320; this period is inside the published window", tc.start, tc.end)
			case !tc.wantReject && !result.accepted:
				t.Errorf("period %s..%s is inside the taxonomy window but was not accepted: qualifier %q errors %v",
					tc.start, tc.end, result.qualifier, result.errors)
			}
		})
	}
}

type sandboxResult struct {
	qualifier    string
	errors       []string
	accepted     bool
	inconclusive bool
}

// submitPeriodToSandbox files a full CT600 return for the period with HMRC's
// External Test Service and returns the verdict. It mirrors the production
// submission path: build the view, compute the tax, render the combined
// document, build the GovTalk envelope, then poll to a terminal response.
func submitPeriodToSandbox(t *testing.T, periodStart, periodEnd string) sandboxResult {
	t.Helper()

	sandboxURL := os.Getenv("HMRC_SANDBOX_URL")
	if sandboxURL == "" {
		sandboxURL = "https://test-transaction-engine.tax.service.gov.uk/submission"
	}
	utr := os.Getenv("HMRC_TEST_UTR")
	if utr == "" {
		utr = "8596148860"
	}

	gatewayUserID := os.Getenv("HMRC_GATEWAY_USER_ID")
	gatewayPassword := os.Getenv("HMRC_GATEWAY_PASSWORD")

	turnover, costOfSales, staffCosts, dep := 150000.0, 45000.0, 50000.0, 5000.0
	financials := &models.Financials{
		ProfitAndLoss: &models.ProfitAndLoss{
			Turnover:     &turnover,
			CostOfSales:  &costOfSales,
			StaffCosts:   &staffCosts,
			Depreciation: &dep,
		},
		BalanceSheet: &models.BalanceSheet{
			FixedAssets:            ptrFloat(15000.0),
			CurrentAssets:          ptrFloat(40000.0),
			CreditorsWithinOneYear: ptrFloat(10000.0),
			ShareCapital:           ptrFloat(100.0),
		},
		AverageEmployees: ptrInt(2),
	}

	companyName := "Test Company Ltd"
	ct600Data := &models.CT600Data{
		CompanyInfo: &models.CompanyInfo{
			CompanyName:   &companyName,
			TypeOfCompany: ptrString("0"),
		},
		AboutThisReturn: &models.AboutThisReturn{
			AttachedAccountsAndComputationsForThisPeriod: ptrBool(true),
		},
	}
	if err := service.CalculateCT600Tax(periodStart, periodEnd, 35000.0, 35000.0, ct600Data); err != nil {
		t.Fatalf("CalculateCT600Tax: %v", err)
	}

	req := models.AccountsRequest{
		CompanyNumber:       "12345678",
		CompanyName:         companyName,
		UTR:                 utr,
		Period:              models.Period{Start: periodStart, End: periodEnd},
		PrincipalActivities: "Software development",
		Financials:          financials,
		CT600:               ct600Data,
		IncludePL:           true,
		ProductID:           os.Getenv("HMRC_PRODUCT_ID"),
		Declarant: &models.Declarant{
			Name:   "Test",
			Status: "Director",
			Date:   periodEnd,
		},
	}

	view, err := models.BuildAccountsView(req)
	if err != nil {
		t.Fatalf("BuildAccountsView: %v", err)
	}
	view.CT600 = ct600Data
	if view.Comp.TotalProfitsChargeable > 0 {
		if err := service.CalculateCT600Tax(periodStart, periodEnd, view.Comp.ProfitsBeforeOtherDeductions, view.Comp.TotalProfitsChargeable, view.CT600); err != nil {
			t.Fatalf("CalculateCT600Tax for view: %v", err)
		}
	}

	renderer := service.NewRenderer("../../templates")
	view.IncludeComputationMeasurements = true
	accountsHTML, err := renderer.GenerateAccountsHtml(&view)
	if err != nil {
		t.Fatalf("GenerateAccountsHtml: %v", err)
	}
	computationsHTML, err := renderer.GenerateComputationsHtml(&view)
	if err != nil {
		t.Fatalf("GenerateComputationsHtml: %v", err)
	}

	payload := models.CT600Request{
		CompanyNumber: "12345678",
		UTR:           utr,
		Period:        models.Period{Start: periodStart, End: periodEnd},
		Credentials: models.Credentials{
			GovernmentGatewayID:       gatewayUserID,
			GovernmentGatewayPassword: gatewayPassword,
		},
		Declarant: &models.Declarant{
			Name:   "Test",
			Status: "Director",
			Date:   periodEnd,
		},
		Financials: financials,
		CT600:      ct600Data,
	}

	cfg := &service.SandboxConfig{
		GatewayUserID:   gatewayUserID,
		GatewayPassword: gatewayPassword,
		VendorID:        os.Getenv("HMRC_VENDOR_ID"),
		ProductID:       os.Getenv("HMRC_PRODUCT_ID"),
		ProductVersion:  os.Getenv("HMRC_PRODUCT_VERSION"),
	}

	xmlPayload, err := service.BuildSandboxGovTalkMessage(payload, ct600Data, computationsHTML, accountsHTML, cfg)
	if err != nil {
		t.Fatalf("BuildSandboxGovTalkMessage: %v", err)
	}

	client := hmrc.NewClient(sandboxURL)
	resp, err := client.Submit(xmlPayload)
	if resp != nil {
		defer func() { _ = resp }()
	}
	if err != nil {
		t.Fatalf("initial submission failed: %v", err)
	}

	corrID := resp.Header.MessageDetails.CorrelationID
	pollURL := resp.PollURL()
	if pollURL == "" {
		pollURL = sandboxURL
	}
	pollInterval := time.Duration(resp.EffectivePollInterval()) * time.Second
	if pollInterval <= 0 {
		pollInterval = 10 * time.Second
	}

	const maxPolls = 30
	lastQualifier := ""
	for attempt := 1; attempt <= maxPolls; attempt++ {
		time.Sleep(pollInterval)

		pollPayload, buildErr := service.BuildPollMessage(xmlPayload, corrID)
		if buildErr != nil {
			t.Fatalf("BuildPollMessage: %v", buildErr)
		}
		pollResp, _ := client.SubmitToWithHeaders(pollURL, pollPayload, nil)
		if pollResp == nil {
			t.Fatalf("poll %d returned nothing", attempt)
		}
		if next := pollResp.PollURL(); next != "" {
			pollURL = next
		}

		var errs []string
		for _, e := range pollResp.Errors() {
			errs = append(errs, e.Number+" "+e.Message)
		}

		qualifier := pollResp.Header.MessageDetails.Qualifier
		lastQualifier = qualifier
		if len(errs) > 0 || qualifier == hmrc.QualifierError {
			return sandboxResult{qualifier: qualifier, errors: errs}
		}
		if qualifier == hmrc.QualifierResponse {
			return sandboxResult{qualifier: qualifier, accepted: true}
		}

		pollInterval = time.Duration(pollResp.EffectivePollInterval()) * time.Second
		if pollInterval <= 0 {
			pollInterval = 10 * time.Second
		}
	}

	// Inconclusive rather than a verdict: HMRC's test service is sometimes slow
	// to resolve, and a queued submission must not be read as an outcome.
	t.Logf("no verdict after %d polls for %s..%s (last qualifier %q)", maxPolls, periodStart, periodEnd, lastQualifier)
	return sandboxResult{qualifier: lastQualifier, inconclusive: true}
}

func containsNumber(haystack, number string) bool {
	for i := 0; i+len(number) <= len(haystack); i++ {
		if haystack[i:i+len(number)] == number {
			return true
		}
	}
	return false
}
