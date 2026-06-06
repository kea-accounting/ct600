package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/service"
)

func main() {
	// Load .env file
	if f, err := os.Open(".env"); err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				os.Setenv(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
			}
		}
		if err := scanner.Err(); err != nil {
			log.Fatalf("error reading .env file: %v", err)
		}
	}

	gatewayUserID := os.Getenv("HMRC_GATEWAY_USER_ID")
	gatewayPassword := os.Getenv("HMRC_GATEWAY_PASSWORD")
	vendorID := os.Getenv("HMRC_VENDOR_ID")
	productID := os.Getenv("HMRC_PRODUCT_ID")
	utr := os.Getenv("HMRC_TEST_UTR")
	if utr == "" {
		utr = "8596148860"
	}

	if gatewayUserID == "" || gatewayPassword == "" {
		fmt.Println("ERROR: HMRC_GATEWAY_USER_ID and HMRC_GATEWAY_PASSWORD must be set in .env")
		os.Exit(1)
	}

	fmt.Println("=== HMRC Sandbox Test Submission ===")
	fmt.Printf("Gateway User ID: %s\n", gatewayUserID)
	fmt.Printf("UTR:             %s\n", utr)
	fmt.Printf("Vendor ID:       %s\n", vendorID)
	fmt.Println()

	// ── 1. Build a realistic financial scenario ──────────────────────────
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
			FixedAssets:            new(15000.0),
			CurrentAssets:          new(40000.0),
			CreditorsWithinOneYear: new(10000.0),
			ShareCapital:           new(100.0),
		},
		AverageEmployees: new(2),
	}

	// ── 2. Build CT600Data and calculate tax ─────────────────────────────
	periodStart := "2024-04-01"
	periodEnd := "2025-03-31"
	companyName := "Test Company Ltd"

	ct600Data := &models.CT600Data{
		CompanyInfo: &models.CompanyInfo{
			CompanyName:   &companyName,
			TypeOfCompany: new("6"),
		},
		Declaration: &models.Declaration{
			NominatedPersonName: new("John Smith"),
		},
		AboutThisReturn: &models.AboutThisReturn{
			AttachedAccountsAndComputationsForThisPeriod: new(true),
		},
	}

	// Calculate tax with FY apportionment
	err := service.CalculateCT600Tax(periodStart, periodEnd, 35000.0, ct600Data)
	if err != nil {
		fmt.Printf("ERROR calculating tax: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=== Tax Calculation ===")
	if ct600Data.TaxCalculation != nil {
		if ct600Data.TaxCalculation.FY1 != nil {
			fmt.Printf("FY%d: Profit=%.2f, Rate=%.0f%%, Tax=%.2f\n",
				*ct600Data.TaxCalculation.FY1,
				ptrVal(ct600Data.TaxCalculation.FY1Profit1),
				ptrVal(ct600Data.TaxCalculation.FY1RateOfTax1)*100,
				ptrVal(ct600Data.TaxCalculation.FY1Tax1))
		}
		if ct600Data.TaxCalculation.FY2 != nil {
			fmt.Printf("FY%d: Profit=%.2f, Rate=%.0f%%, Tax=%.2f\n",
				*ct600Data.TaxCalculation.FY2,
				ptrVal(ct600Data.TaxCalculation.FY2Profit1),
				ptrVal(ct600Data.TaxCalculation.FY2RateOfTax1)*100,
				ptrVal(ct600Data.TaxCalculation.FY2Tax1))
		}
	}
	if ct600Data.ExtraFields != nil {
		fmt.Printf("Corporation Tax:         %.2f\n", ptrVal(ct600Data.ExtraFields.CorporationTax))
		fmt.Printf("Tax Chargeable:          %.2f\n", ptrVal(ct600Data.ExtraFields.CorporationTaxChargeable))
		fmt.Printf("Net Tax Liability:       %.2f\n", ptrVal(ct600Data.ExtraFields.NetCorporationTaxLiability))
		fmt.Printf("Self Assessment (Box528): %.2f\n", ptrVal(ct600Data.ExtraFields.SelfAssessmentOfTaxPayable))
		fmt.Printf("Tax Outstanding (Box600): %.2f\n", ptrVal(ct600Data.ExtraFields.TaxOutstanding))
	}
	fmt.Println()

	// ── 3. Generate iXBRL accounts attachment ────────────────────────────
	req := models.AccountsRequest{
		CompanyNumber:       "12345678",
		CompanyName:         companyName,
		UTR:                 utr,
		Period:              models.Period{Start: periodStart, End: periodEnd},
		PrincipalActivities: "Software development",
		Financials:          financials,
		CT600:               ct600Data,
		IncludePL:           true,
		ProductID:           productID,
	}

	view, err := models.BuildAccountsView(req)
	if err != nil {
		fmt.Printf("ERROR building accounts view: %v\n", err)
		os.Exit(1)
	}

	// Ensure CT600 is attached to view for rendering
	view.CT600 = ct600Data

	// Calculate tax for the view's computations
	if view.Comp.TotalProfitsChargeable > 0 {
		err = service.CalculateCT600Tax(periodStart, periodEnd, view.Comp.TotalProfitsChargeable, view.CT600)
		if err != nil {
			fmt.Printf("ERROR calculating tax for view: %v\n", err)
			os.Exit(1)
		}
	}

	renderer := service.NewRenderer("templates")
	accountsHTML, err := renderer.GenerateAccountsHTML(&view)
	if err != nil {
		fmt.Printf("ERROR generating accounts HTML: %v\n", err)
		os.Exit(1)
	}

	// Base64 encode for attachment
	ixbrlBase64 := base64.StdEncoding.EncodeToString([]byte(accountsHTML))

	fmt.Printf("Generated iXBRL accounts: %d bytes (%d bytes base64)\n", len(accountsHTML), len(ixbrlBase64))
	fmt.Println()

	// ── 4. Build GovTalk message ─────────────────────────────────────────
	payload := models.CT600Request{
		CompanyNumber: "12345678",
		UTR:           utr,
		Period:        models.Period{Start: periodStart, End: periodEnd},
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
		ProductID:       "Kea API",
		ProductVersion:  "1.0.0",
	}

	xmlPayload, err := service.BuildSandboxGovTalkMessage(payload, ct600Data, ixbrlBase64, cfg)
	if err != nil {
		fmt.Printf("ERROR building GovTalk message: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=== Generated GovTalk XML ===")
	fmt.Println(string(xmlPayload))
	fmt.Println()

	// ── 5. Submit to HMRC sandbox ────────────────────────────────────────
	sandboxURL := os.Getenv("HMRC_SANDBOX_URL")
	if sandboxURL == "" {
		sandboxURL = "https://test-transaction-engine.tax.service.gov.uk/submission"
	}

	fmt.Printf("Submitting to: %s\n\n", sandboxURL)

	client := hmrc.NewClient(sandboxURL)
	resp, err := client.Submit(xmlPayload)
	if err != nil {
		fmt.Printf("ERROR: HMRC sandbox submission failed: %v\n", err)
		os.Exit(1)
	}

	corrID := resp.Header.MessageDetails.CorrelationID
	pollInterval := resp.Header.MessageDetails.PollInterval

	fmt.Println("=== Initial HMRC Response ===")
	fmt.Printf("Correlation ID: %s\n", corrID)
	fmt.Printf("Poll Interval:  %ds\n", pollInterval)

	if len(resp.GovTalkDetails.GovTalkErrors.Error) > 0 {
		fmt.Println("\nErrors:")
		for _, e := range resp.GovTalkDetails.GovTalkErrors.Error {
			fmt.Printf("  [%s] %s: %s\n", e.Type, e.Number, e.Message)
		}
		os.Exit(1)
	}

	// ── 6. Poll until accepted or rejected ───────────────────────────────
	if pollInterval > 0 {
		fmt.Println("\n=== Polling for final result ===")

		maxPolls := 30
		for i := 0; i < maxPolls; i++ {
			fmt.Printf("  Waiting %ds before poll %d/%d...\n", pollInterval, i+1, maxPolls)
			time.Sleep(time.Duration(pollInterval) * time.Second)

			fmt.Printf("  Polling (correlationID=%s)...\n", corrID)
			resp, err = client.Submit(xmlPayload)
			if err != nil {
				fmt.Printf("  ERROR on poll: %v\n", err)
				os.Exit(1)
			}

			pollInterval = resp.Header.MessageDetails.PollInterval
			fmt.Printf("  Response: pollInterval=%ds\n", pollInterval)

			if len(resp.GovTalkDetails.GovTalkErrors.Error) > 0 {
				fmt.Println("\n  HMRC Errors:")
				for _, e := range resp.GovTalkDetails.GovTalkErrors.Error {
					fmt.Printf("    [%s] %s: %s\n", e.Type, e.Number, e.Message)
				}
				os.Exit(1)
			}

			if pollInterval == 0 {
				fmt.Println("\n  Final result received!")
				break
			}
		}

		if pollInterval > 0 {
			fmt.Printf("\nWARNING: Did not receive final result after %d polls\n", maxPolls)
			os.Exit(1)
		}
	}

	fmt.Println("\n=== Final HMRC Response ===")
	fmt.Printf("Correlation ID: %s\n", resp.Header.MessageDetails.CorrelationID)
	fmt.Printf("Status:         ACCEPTED\n")
	fmt.Println("\nSubmission successful!")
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
