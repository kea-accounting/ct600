//go:build integration

package integration

import (
	"os"
	"testing"

	"kea-api/internal/hmrc"
	"kea-api/internal/models"
	"kea-api/internal/service"
)

// TestSandboxSubmission submits a minimal CT600 GovTalk message to the HMRC
// External Test Service (ETS) and verifies that a valid acknowledgement is
// returned.
//
// Required environment variables:
//
//	HMRC_GATEWAY_USER_ID     – Government Gateway test user ID
//	HMRC_GATEWAY_PASSWORD    – Government Gateway test password
//
// Optional environment variables:
//
//	HMRC_SANDBOX_URL         – Override sandbox endpoint (defaults to HMRC ETS)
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

	// Build a minimal CT600 request using HMRC's standard test UTR so that the
	// sandbox returns a deterministic acknowledgement rather than a data error.
	turnover := 50000.0
	payload := models.CT600Request{
		CompanyNumber: "12345678",
		UTR:           "1234567890",
		PeriodEnd:     "2025-03-31",
		Credentials: models.Credentials{
			GovernmentGatewayID:       gatewayUserID,
			GovernmentGatewayPassword: gatewayPassword,
		},
		Financials: &models.Financials{
			ProfitAndLoss: &models.ProfitAndLoss{
				Turnover: &turnover,
			},
		},
	}

	cfg := &service.SandboxConfig{
		GatewayUserID:   gatewayUserID,
		GatewayPassword: gatewayPassword,
	}

	xmlPayload, err := service.BuildSandboxGovTalkMessage(
		payload,
		&models.CT600Data{}, // minimal stub – no supplementary pages required for this smoke test
		"",                  // no iXBRL attachment for the minimal sandbox check
		cfg,
	)
	if err != nil {
		t.Fatalf("BuildSandboxGovTalkMessage: %v", err)
	}

	client := hmrc.NewClient(sandboxURL)
	resp, err := client.Submit(xmlPayload)
	if err != nil {
		t.Fatalf("HMRC sandbox submission failed: %v", err)
	}

	t.Logf("Sandbox submission accepted; correlationID=%s pollInterval=%ds",
		resp.Header.MessageDetails.CorrelationID,
		resp.Header.MessageDetails.PollInterval,
	)
}
