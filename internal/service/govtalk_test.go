package service

import (
	"encoding/xml"
	"kea-api/internal/models"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildGovTalkMessage(t *testing.T) {
	t.Run("successfully builds message with valid payload", func(t *testing.T) {
		turnover := 50000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := "dGVzdF9peGJybF9jb250ZW50"

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", parsedMsg.Xmlns)
		assert.Equal(t, "2.0", parsedMsg.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", parsedMsg.Header.MessageDetails.Class)
		assert.Equal(t, "request", parsedMsg.Header.MessageDetails.Qualifier)
		assert.Equal(t, "submit", parsedMsg.Header.MessageDetails.Function)
		assert.Equal(t, "XML", parsedMsg.Header.MessageDetails.Transformation)
		assert.Equal(t, 0, parsedMsg.Header.MessageDetails.GatewayTest)

		assert.Equal(t, "HMRC", parsedMsg.GovTalkDetails.TargetDetails.Organisation)

		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.Xmlns)
		assert.Equal(t, 50000.0, parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
		assert.Equal(t, "2025-03-31", parsedMsg.Body.IRenvelope.IRheader.PeriodEnd)
		assert.Equal(t, "GBP", parsedMsg.Body.IRenvelope.IRheader.DefaultCurrency)
		assert.Equal(t, "Company", parsedMsg.Body.IRenvelope.IRheader.Sender)

		assert.Equal(t, "generic", parsedMsg.Body.IRenvelope.IRheader.IRmark.Type)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)

		assert.Equal(t, "new", parsedMsg.Body.IRenvelope.TaxReturn.ReturnType)
		assert.Equal(t, "12345678", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.RegistrationNumber)
		assert.Equal(t, "1234567890", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.Reference)

		assert.Equal(t, "yes", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Accounts.ThisPeriodAccounts)
		assert.Equal(t, "yes", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Computations.ThisPeriodComputations)

		assert.NotNil(t, parsedMsg.Body.IRenvelope.TaxReturn.AttachedFiles)
	})

	t.Run("successfully builds message with empty turnover", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{},
			},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)

		assert.Equal(t, "Not within charge to CT", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Accounts.NoAccountsReason)
		assert.Equal(t, "Not within charge to CT", parsedMsg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Computations.NoComputationsReason)
		assert.Nil(t, parsedMsg.Body.IRenvelope.TaxReturn.AttachedFiles)
	})

	t.Run("successfully builds message with completely nil financials", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
	})

	t.Run("sets UTR in both GovTalkDetails and IRheader Keys", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildGovTalkMessage(payload, nil, "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		require.Len(t, parsedMsg.GovTalkDetails.Keys.TaxReference, 1)
		assert.Equal(t, "UTR", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Type)
		assert.Equal(t, "1234567890", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Value)

		require.Len(t, parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference, 1)
		assert.Equal(t, "UTR", parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference[0].Type)
		assert.Equal(t, "1234567890", parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference[0].Value)
	})

	t.Run("sets declaration defaults", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildGovTalkMessage(payload, nil, "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "yes", parsedMsg.Body.IRenvelope.TaxReturn.Declaration.AcceptDeclaration)
		assert.Equal(t, "Company Director", parsedMsg.Body.IRenvelope.TaxReturn.Declaration.Name)
		assert.Equal(t, "Director", parsedMsg.Body.IRenvelope.TaxReturn.Declaration.Status)
	})

	t.Run("sets period covered from payload", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{Start: "2024-04-01", End: "2025-03-31"},
		}

		result, err := BuildGovTalkMessage(payload, nil, "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "2024-04-01", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.PeriodCovered.From)
		assert.Equal(t, "2025-03-31", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.PeriodCovered.To)
	})

	t.Run("apportions tax using financial-year rates", func(t *testing.T) {
		turnover := 100000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{Start: "2024-04-01", End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		result, err := BuildGovTalkMessage(payload, nil, "")
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		// FY2025: £100k sits between the apportioned small-profits (£50k)
		// and upper (£250k) limits, so marginal relief applies:
		// 100000*25% − (250000−100000)*3/200 = 22750.
		assert.Equal(t, 25000.0, parsedMsg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTax) // box 430
		assert.Equal(t, 22750.0, parsedMsg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.NetCorporationTaxChargeable)
		assert.Equal(t, 22750.0, parsedMsg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.TaxPayable)
	})
}

func TestBuildSandboxGovTalkMessage(t *testing.T) {
	t.Run("builds sandbox message with GatewayTest flag", func(t *testing.T) {
		turnover := 75000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: &turnover,
				},
			},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := "c2FuZGJveF9peGJybA=="
		cfg := &SandboxConfig{
			GatewayUserID:   "CTUser100",
			GatewayPassword: "test_password",
			VendorID:        "1234",
			ProductID:       "Kea API",
			ProductVersion:  "1.0.0",
		}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, cfg)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 1, parsedMsg.Header.MessageDetails.GatewayTest)
		assert.Equal(t, "CTUser100", parsedMsg.Header.SenderDetails.IDAuthentication.SenderID)
		assert.NotNil(t, parsedMsg.Header.SenderDetails.IDAuthentication.Authentication)
		assert.Equal(t, "clear", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Method)
		assert.Equal(t, "Principal", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Role)
		assert.Equal(t, "test_password", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Value)
		assert.Equal(t, 75000.0, parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
		assert.Equal(t, "c2FuZGJveF9peGJybA==", parsedMsg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Accounts.Instance.InlineXBRLDocument.Content)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)

		assert.Equal(t, "1234", parsedMsg.GovTalkDetails.ChannelRouting.Channel.URI)
		assert.Equal(t, "Kea API", parsedMsg.GovTalkDetails.ChannelRouting.Channel.Product)
		assert.Equal(t, "1.0.0", parsedMsg.GovTalkDetails.ChannelRouting.Channel.Version)
	})

	t.Run("builds sandbox message with nil config", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 1, parsedMsg.Header.MessageDetails.GatewayTest)
		assert.Empty(t, parsedMsg.Header.SenderDetails.IDAuthentication.SenderID)
		assert.Nil(t, parsedMsg.Header.SenderDetails.IDAuthentication.Authentication)
	})

	t.Run("builds sandbox message without UTR", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Empty(t, parsedMsg.GovTalkDetails.Keys.TaxReference)
		assert.Empty(t, parsedMsg.Body.IRenvelope.IRheader.Keys.TaxReference)
	})

	t.Run("builds sandbox message with nil financials", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := "dGVzdA=="

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, &SandboxConfig{
			GatewayUserID:   "CTUser100",
			GatewayPassword: "pass",
		})
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.TaxReturn.Turnover.Total)
	})

	t.Run("sets correct GovTalk envelope headers", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", parsedMsg.Xmlns)
		assert.Equal(t, "2.0", parsedMsg.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", parsedMsg.Header.MessageDetails.Class)
		assert.Equal(t, "request", parsedMsg.Header.MessageDetails.Qualifier)
		assert.Equal(t, "submit", parsedMsg.Header.MessageDetails.Function)
		assert.Equal(t, "XML", parsedMsg.Header.MessageDetails.Transformation)
		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.Xmlns)
	})

	t.Run("includes UTR in TaxReference key", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		require.Len(t, parsedMsg.GovTalkDetails.Keys.TaxReference, 1)
		assert.Equal(t, "UTR", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Type)
		assert.Equal(t, "1234567890", parsedMsg.GovTalkDetails.Keys.TaxReference[0].Value)
	})

	t.Run("sets manifest with correct schema", func(t *testing.T) {
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildSandboxGovTalkMessage(payload, nil, "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.Namespace)
		assert.Equal(t, "2022-v1.99", parsedMsg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.SchemaVersion)
		assert.Equal(t, "CompanyTaxReturn", parsedMsg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.TopElementName)
	})

	t.Run("sets company info from CT600Data", func(t *testing.T) {
		companyName := "Test Company Ltd"
		companyType := "6"
		ctData := &models.CT600Data{
			CompanyInfo: &models.CompanyInfo{
				CompanyName:   &companyName,
				TypeOfCompany: &companyType,
			},
		}

		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
		}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, "", nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "Test Company Ltd", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.CompanyName)
		assert.Equal(t, "12345678", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.RegistrationNumber)
		assert.Equal(t, "6", parsedMsg.Body.IRenvelope.TaxReturn.CompanyInformation.CompanyType)
	})
}

func TestBuildPollMessage(t *testing.T) {
	t.Run("mirrors class, GatewayTest and credentials from the original submission", func(t *testing.T) {
		turnover := 50000.0
		payload := models.CT600Request{
			CompanyNumber: "12345678",
			UTR:           "1234567890",
			Period:        models.Period{End: "2025-03-31"},
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{Turnover: &turnover},
			},
		}
		cfg := &SandboxConfig{
			GatewayUserID:   "CTUser100",
			GatewayPassword: "testpass",
		}

		original, err := BuildSandboxGovTalkMessage(payload, &models.CT600Data{}, "", cfg)
		require.NoError(t, err)

		pollBytes, err := BuildPollMessage(original, "corr_abc123")
		require.NoError(t, err)

		var poll govTalkPollMessage
		require.NoError(t, xml.Unmarshal(pollBytes, &poll))

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", poll.Xmlns)
		assert.Equal(t, "2.0", poll.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", poll.Header.MessageDetails.Class)
		assert.Equal(t, "poll", poll.Header.MessageDetails.Qualifier)
		assert.Equal(t, "corr_abc123", poll.Header.MessageDetails.CorrelationID)
		assert.Equal(t, 1, poll.Header.MessageDetails.GatewayTest)
		assert.Equal(t, "CTUser100", poll.Header.SenderDetails.IDAuthentication.SenderID)
		require.NotNil(t, poll.Header.SenderDetails.IDAuthentication.Authentication)
		assert.Equal(t, "testpass", poll.Header.SenderDetails.IDAuthentication.Authentication.Value)

		// The poll body must be empty -- no IRenvelope/tax return payload.
		assert.NotContains(t, string(pollBytes), "IRenvelope")
	})

	t.Run("errors on unparseable original payload", func(t *testing.T) {
		_, err := BuildPollMessage([]byte("not xml"), "corr_1")
		assert.Error(t, err)
	})
}

func TestExtractTurnover(t *testing.T) {
	t.Run("returns turnover when present", func(t *testing.T) {
		val := 50000.0
		payload := models.CT600Request{
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{Turnover: &val},
			},
		}
		assert.Equal(t, 50000.0, extractTurnover(payload))
	})

	t.Run("returns 0 when financials is nil", func(t *testing.T) {
		payload := models.CT600Request{}
		assert.Equal(t, 0.0, extractTurnover(payload))
	})

	t.Run("returns 0 when turnover is nil", func(t *testing.T) {
		payload := models.CT600Request{
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{},
			},
		}
		assert.Equal(t, 0.0, extractTurnover(payload))
	})
}
