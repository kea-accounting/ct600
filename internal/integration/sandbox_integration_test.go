//go:build integration

package integration

import (
	"encoding/base64"
	"os"
	"testing"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/service"
)

// TestSandboxSubmission builds a full CT600 submission with tax calculations,
// iXBRL accounts generation, and polls HMRC ETS until a final result is
// received (accepted or rejected).
//
// Required environment variables:
//
//	HMRC_GATEWAY_USER_ID     – Government Gateway test user ID (e.g. CTUser100)
//	HMRC_GATEWAY_PASSWORD    – Government Gateway password
//
// Optional environment variables:
//
//	HMRC_SANDBOX_URL         – Override sandbox endpoint (defaults to HMRC ETS)
//	HMRC_TEST_UTR            – Override test UTR (defaults to 8596148860)
//	HMRC_VENDOR_ID           – 4-digit vendor ID for ChannelRouting
//	HMRC_PRODUCT_ID          – Product name for ChannelRouting
//	HMRC_PRODUCT_VERSION     – Product version for ChannelRouting
func TestSandboxSubmission(t *testing.T) {
	gatewayUserID := os.Getenv("HMRC_GATEWAY_USER_ID")
	gatewayPassword := os.Getenv("HMRC_GATEWAY_PASSWORD")
	if gatewayUserID == "" || gatewayPassword == "" {
		t.Skip("HMRC_GATEWAY_USER_ID and HMRC_GATEWAY_PASSWORD not set; skipping sandbox test")
	}

	sandboxURL := os.Getenv("HMRC_SANDBOX_URL")
	if sandboxURL == "" {
		sandboxURL = "https://test-transaction-engine.tax.service.gov.uk/submission"
	}

	utr := os.Getenv("HMRC_TEST_UTR")
	if utr == "" {
		utr = "8596148860"
	}

	vendorID := os.Getenv("HMRC_VENDOR_ID")
	productID := os.Getenv("HMRC_PRODUCT_ID")
	productVersion := os.Getenv("HMRC_PRODUCT_VERSION")

	// ── 1. Build realistic financials ────────────────────────────────────
	turnover := 150000.0
	costOfSales := 45000.0
	staffCosts := 50000.0
	otherExpenses := 20000.0
	dep := 5000.0

	financials := &models.Financials{
		ProfitAndLoss: &models.ProfitAndLoss{
			Turnover:               &turnover,
			CostOfSales:            &costOfSales,
			StaffCosts:             &staffCosts,
			OtherOperatingExpenses: &otherExpenses,
			Depreciation:           &dep,
		},
		BalanceSheet: &models.BalanceSheet{
			FixedAssets:            ptrFloat(15000.0),
			CurrentAssets:          ptrFloat(40000.0),
			CreditorsWithinOneYear: ptrFloat(10000.0),
			ShareCapital:           ptrFloat(100.0),
		},
		AverageEmployees: ptrInt(2),
	}

	// ── 2. Build CT600Data and calculate tax ─────────────────────────────
	periodStart := "2024-04-01"
	periodEnd := "2025-03-31"
	companyName := "Test Company Ltd"

	ct600Data := &models.CT600Data{
		CompanyInfo: &models.CompanyInfo{
			CompanyName:   &companyName,
			TypeOfCompany: ptrString("6"),
		},
		Declaration: &models.Declaration{
			NominatedPersonName: ptrString("John Smith"),
		},
		AboutThisReturn: &models.AboutThisReturn{
			AttachedAccountsAndComputationsForThisPeriod: ptrBool(true),
		},
	}

	err := service.CalculateCT600Tax(periodStart, periodEnd, 35000.0, ct600Data)
	if err != nil {
		t.Fatalf("CalculateCT600Tax: %v", err)
	}

	t.Logf("Tax calculated:")
	if ct600Data.TaxCalculation != nil {
		if ct600Data.TaxCalculation.FY1 != nil {
			t.Logf("  FY%d: Profit=%.2f, Rate=%.0f%%, Tax=%.2f",
				*ct600Data.TaxCalculation.FY1,
				ptrVal(ct600Data.TaxCalculation.FY1Profit1),
				ptrVal(ct600Data.TaxCalculation.FY1RateOfTax1)*100,
				ptrVal(ct600Data.TaxCalculation.FY1Tax1))
		}
		if ct600Data.TaxCalculation.FY2 != nil {
			t.Logf("  FY%d: Profit=%.2f, Rate=%.0f%%, Tax=%.2f",
				*ct600Data.TaxCalculation.FY2,
				ptrVal(ct600Data.TaxCalculation.FY2Profit1),
				ptrVal(ct600Data.TaxCalculation.FY2RateOfTax1)*100,
				ptrVal(ct600Data.TaxCalculation.FY2Tax1))
		}
	}
	if ct600Data.ExtraFields != nil {
		t.Logf("  Corporation Tax: %.2f", ptrVal(ct600Data.ExtraFields.CorporationTax))
		t.Logf("  Tax Chargeable:  %.2f", ptrVal(ct600Data.ExtraFields.CorporationTaxChargeable))
	}

	// ── 3. Generate iXBRL accounts attachment ────────────────────────────
	req := models.AccountsRequest{
		CompanyNumber:       "12345678",
		CompanyName:         companyName,
		UTR:                 utr,
		PeriodEnd:           periodEnd,
		Period:              &models.Period{Start: periodStart},
		PrincipalActivities: "Software development",
		Financials:          financials,
		CT600:               ct600Data,
		IncludePL:           true,
		ProductID:           productID,
	}

	view, err := models.BuildAccountsView(req)
	if err != nil {
		t.Fatalf("BuildAccountsView: %v", err)
	}
	view.CT600 = ct600Data

	if view.Comp.TotalProfitsChargeable > 0 {
		err = service.CalculateCT600Tax(periodStart, periodEnd, view.Comp.TotalProfitsChargeable, view.CT600)
		if err != nil {
			t.Fatalf("CalculateCT600Tax for view: %v", err)
		}
	}

	renderer := service.NewRenderer("../../templates")
	accountsHTML, err := renderer.GenerateAccountsHTML(&view)
	if err != nil {
		t.Fatalf("GenerateAccountsHTML: %v", err)
	}

	ixbrlBase64 := base64.StdEncoding.EncodeToString([]byte(accountsHTML))
	t.Logf("Generated iXBRL accounts: %d bytes (%d bytes base64)", len(accountsHTML), len(ixbrlBase64))

	// ── 4. Build GovTalk message ─────────────────────────────────────────
	payload := models.CT600Request{
		CompanyNumber: "12345678",
		UTR:           utr,
		PeriodEnd:     periodEnd,
		Period:        &models.Period{Start: periodStart},
		Credentials: models.Credentials{
			GovernmentGatewayID:       gatewayUserID,
			GovernmentGatewayPassword: gatewayPassword,
		},
		Financials: financials,
		CT600:      ct600Data,
	}

	cfg := &service.SandboxConfig{
		GatewayUserID:   gatewayUserID,
		GatewayPassword: gatewayPassword,
		VendorID:        vendorID,
		ProductID:       productID,
		ProductVersion:  productVersion,
	}

	xmlPayload, err := service.BuildSandboxGovTalkMessage(payload, ct600Data, ixbrlBase64, cfg)
	if err != nil {
		t.Fatalf("BuildSandboxGovTalkMessage: %v", err)
	}

	// t.Logf("Generated GovTalk XML:\n%s", string(xmlPayload))

	// ── 5. Submit to HMRC sandbox ────────────────────────────────────────
	client := hmrc.NewClient(sandboxURL)
	resp, err := client.Submit(xmlPayload)
	if err != nil {
		t.Fatalf("Initial submission failed: %v", err)
	}

	corrID := resp.Header.MessageDetails.CorrelationID
	pollInterval := resp.Header.MessageDetails.PollInterval

	t.Logf("Initial response: correlationID=%s, pollInterval=%ds", corrID, pollInterval)

	if len(resp.GovTalkDetails.GovTalkErrors.Error) > 0 {
		for _, e := range resp.GovTalkDetails.GovTalkErrors.Error {
			t.Errorf("HMRC Error [%s] %s: %s", e.Type, e.Number, e.Message)
		}
		t.FailNow()
	}

	// ── 6. Poll until accepted or rejected ───────────────────────────────
	if pollInterval > 0 {
		t.Logf("Polling for final result (max 30 polls)...")

		maxPolls := 30
		for i := 0; i < maxPolls; i++ {
			t.Logf("  Waiting %ds before poll %d/%d...", pollInterval, i+1, maxPolls)
			time.Sleep(time.Duration(pollInterval) * time.Second)

			t.Logf("  Polling (correlationID=%s)...", corrID)
			resp, err = client.Submit(xmlPayload)
			if err != nil {
				t.Fatalf("Poll %d failed: %v", i+1, err)
			}

			pollInterval = resp.Header.MessageDetails.PollInterval
			t.Logf("  Response: pollInterval=%ds", pollInterval)

			if len(resp.GovTalkDetails.GovTalkErrors.Error) > 0 {
				for _, e := range resp.GovTalkDetails.GovTalkErrors.Error {
					t.Errorf("HMRC Error [%s] %s: %s", e.Type, e.Number, e.Message)
				}
				t.FailNow()
			}

			if pollInterval == 0 {
				t.Log("  Final result received!")
				break
			}
		}

		if pollInterval > 0 {
			t.Fatalf("Did not receive final result after %d polls", maxPolls)
		}
	}

	// ── 7. Verify final result ───────────────────────────────────────────
	t.Logf("Final response: correlationID=%s", resp.Header.MessageDetails.CorrelationID)
	t.Log("HMRC sandbox submission ACCEPTED")
}

func ptrFloat(f float64) *float64 { return &f }
func ptrInt(i int) *int           { return &i }
func ptrString(s string) *string  { return &s }
func ptrBool(b bool) *bool        { return &b }
func ptrVal(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}
