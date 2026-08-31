//go:build integration

package integration

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/service"
)

// buildQueryMessage constructs a GovTalk message to fetch either "error" or "response" details
// for a previously submitted correlation ID.
func buildQueryMessage(originalPayload []byte, correlationID, qualifier string) ([]byte, error) {
	src, err := service.ParseGovTalkMessage(originalPayload)
	if err != nil {
		return nil, fmt.Errorf("parsing original submission: %w", err)
	}

	msg := service.GovTalkMessage{
		Xmlns:           "http://www.govtalk.gov.uk/CM/envelope",
		EnvelopeVersion: "2.0",
		Header: service.GovTalkHeader{
			MessageDetails: service.MessageDetails{
				Class:          src.Header.MessageDetails.Class,
				Qualifier:      qualifier, // "error" or "response"
				Function:       "submit",
				CorrelationID:  correlationID,
				Transformation: "XML",
				GatewayTest:    src.Header.MessageDetails.GatewayTest,
			},
			// Credentials must be sent again to authorize the fetch
			SenderDetails: src.Header.SenderDetails,
		},
		GovTalkDetails: &service.GovTalkDetails{
			Keys: &service.GovTalkKeys{},
			TargetDetails: &service.TargetDetails{
				Organisation: "HMRC",
			},
			ChannelRouting: src.GovTalkDetails.ChannelRouting,
		},
	}

	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// TestSandboxSubmission builds a full CT600 submission with tax calculations,
// iXBRL accounts generation, and polls HMRC ETS until a final result is received.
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

	turnover := 150000.0
	costOfSales := 45000.0
	staffCosts := 50000.0
	dep := 5000.0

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

	periodStart := "2025-04-01"
	periodEnd := "2026-03-31"
	companyName := "Test Company Ltd"

	ct600Data := &models.CT600Data{
		CompanyInfo: &models.CompanyInfo{
			CompanyName:   &companyName,
			TypeOfCompany: ptrString("0"),
		},
		Declaration: &models.Declaration{
			Name: ptrString("Test"),
		},
		AboutThisReturn: &models.AboutThisReturn{
			AttachedAccountsAndComputationsForThisPeriod: ptrBool(true),
		},
	}

	err := service.CalculateCT600Tax(periodStart, periodEnd, 35000.0, 35000.0, ct600Data)
	if err != nil {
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
		ProductID:           productID,
		Declarant: &models.Declarant{
			Name: "Test",
		},
	}

	view, err := models.BuildAccountsView(req)
	if err != nil {
		t.Fatalf("BuildAccountsView: %v", err)
	}
	view.CT600 = ct600Data

	if view.Comp.TotalProfitsChargeable > 0 {
		err = service.CalculateCT600Tax(periodStart, periodEnd, view.Comp.ProfitsBeforeOtherDeductions, view.Comp.TotalProfitsChargeable, view.CT600)
		if err != nil {
			t.Fatalf("CalculateCT600Tax for view: %v", err)
		}
	}

	renderer := service.NewRenderer("../../templates")
	accountsHTML, err := renderer.GenerateAccountsHtml(&view)
	if err != nil {
		t.Fatalf("GenerateAllHtml: %v", err)
	}

	computationsHtml, err := renderer.GenerateComputationsHtml(&view)
	if err != nil {
		t.Fatalf("GenerateAllHtml: %v", err)
	}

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
		ProductID:       productID,
		ProductVersion:  productVersion,
	}

	xmlPayload, err := service.BuildSandboxGovTalkMessage(payload, ct600Data, computationsHtml, accountsHTML, cfg)
	if err != nil {
		t.Fatalf("BuildSandboxGovTalkMessage: %v", err)
	}

	if werr := os.WriteFile("/tmp/ct600_debug_payload.xml", xmlPayload, 0644); werr != nil {
		t.Logf("failed to write debug payload: %v", werr)
	}

	client := hmrc.NewClient(sandboxURL)

	t.Logf("\n========== INITIAL SUBMISSION REQUEST ==========\n%s\n================================================", string(xmlPayload))
	resp, err := client.Submit(xmlPayload)

	if resp != nil {
		respXML, _ := xml.MarshalIndent(resp, "", "  ")
		t.Logf("\n========== INITIAL SUBMISSION RESPONSE ==========\n%s\n=================================================", string(respXML))
	}
	if err != nil {
		t.Fatalf("Initial submission failed: %v", err)
	}

	corrID := resp.Header.MessageDetails.CorrelationID
	pollURL := resp.PollURL()
	if pollURL == "" {
		pollURL = sandboxURL
	}

	pollInterval := resp.EffectivePollInterval()

	if pollInterval > 0 {
		maxPolls := 30
		for i := 0; i < maxPolls; i++ {
			t.Logf("Waiting %ds before poll %d/%d...", pollInterval, i+1, maxPolls)
			time.Sleep(time.Duration(pollInterval) * time.Second)

			pollPayload, buildErr := service.BuildPollMessage(xmlPayload, corrID)
			if buildErr != nil {
				t.Fatalf("BuildPollMessage %d: %v", i+1, buildErr)
			}

			t.Logf("\n========== POLL %d REQUEST ==========\nEndpoint: %s\n%s\n=====================================", i+1, pollURL, string(pollPayload))

			// 1. Bypass hmrc.Client to get the RAW XML bytes directly
			httpResp, postErr := http.Post(pollURL, "text/xml", bytes.NewReader(pollPayload))
			if postErr != nil {
				t.Fatalf("HTTP POST failed on poll %d: %v", i+1, postErr)
			}

			rawRespBytes, _ := io.ReadAll(httpResp.Body)
			httpResp.Body.Close()

			t.Logf("\n========== POLL %d RAW RESPONSE ==========\n%s\n======================================", i+1, string(rawRespBytes))

			// 2. Parse using the comprehensive service struct
			fullResp, parseErr := service.ParseGovTalkMessage(rawRespBytes)
			if parseErr != nil {
				t.Fatalf("Failed to parse poll %d response: %v", i+1, parseErr)
			}

			// 3. Extract the actual Business Logic Errors directly from the Body
			if fullResp.Header.MessageDetails.Qualifier == "error" {
				t.Logf("Poll %d returned a 3001 error. Extracting business logic failures...", i+1)
				if fullResp.Body != nil && fullResp.Body.ErrorResponse != nil {
					for idx, errDetail := range fullResp.Body.ErrorResponse.Errors {
						// This will print exactly which boxes or math calculations failed HMRC's rules
						t.Logf("--> Business Error %d: [%s] %s (Location: %s)",
							idx+1, errDetail.Number, errDetail.Text, errDetail.Location)
					}
				} else {
					t.Log("Could not find <ErrorResponse> in the parsed body.")
				}
				t.Fatalf("Polling failed with business errors on attempt %d.", i+1)
			}

			// 4. Handle Gateway level fatal errors
			if fullResp.GovTalkDetails != nil && fullResp.GovTalkDetails.GovTalkErrors != nil && len(fullResp.GovTalkDetails.GovTalkErrors.Errors) > 0 {
				t.Fatalf("Gateway Error on poll %d: %+v", i+1, fullResp.GovTalkDetails.GovTalkErrors.Errors)
			}

			// Update poll URL and Interval for next loop
			if fullResp.Header.MessageDetails.ResponseEndPoint != nil && fullResp.Header.MessageDetails.ResponseEndPoint.Value != "" {
				pollURL = fullResp.Header.MessageDetails.ResponseEndPoint.Value
				pollInterval, _ = strconv.Atoi(fullResp.Header.MessageDetails.ResponseEndPoint.PollInterval)
			} else {
				pollInterval = 0
			}

			// Success check
			if pollInterval == 0 || fullResp.Header.MessageDetails.Qualifier == "response" {
				t.Logf("Final result received! Qualifier: %s", fullResp.Header.MessageDetails.Qualifier)
				break
			}
		}
	}

	t.Logf("Polling ended. Querying final response payload (Qualifier='response')...")

	// Query for the final success departmental response explicitly
	finalCheckPayload, errBuild := buildQueryMessage(xmlPayload, corrID, "response")
	if errBuild == nil {
		t.Logf("\n========== FINAL RESULT QUERY REQUEST ==========\n%s\n================================================", string(finalCheckPayload))
		finalResp, finalErr := client.SubmitTo(sandboxURL, finalCheckPayload)
		if finalResp != nil {
			finalRespXML, _ := xml.MarshalIndent(finalResp, "", "  ")
			t.Logf("\n========== FINAL RESULT QUERY RESPONSE ==========\n%s\n=================================================", string(finalRespXML))
		}
		if finalErr != nil {
			t.Logf("Final result query returned error: %v", finalErr)
		}
	}

	t.Log("HMRC sandbox submission complete.")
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
