package service

import (
	"encoding/xml"
	"kea-api/internal/models"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ptrFloat64(f float64) *float64 {
	return &f
}

func TestBuildGovTalkMessage(t *testing.T) {
	t.Run("successfully builds message with valid payload", func(t *testing.T) {
		payload := models.CT600Request{
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: ptrFloat64(50000.0),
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

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", parsedMsg.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", parsedMsg.Header.MessageDetails.Class)
		assert.Equal(t, "request", parsedMsg.Header.MessageDetails.Qualifier)
		assert.Equal(t, "submit", parsedMsg.Header.MessageDetails.Function)

		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.Namespace)
		assert.Equal(t, 50000.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
		assert.Equal(t, "dGVzdF9peGJybF9jb250ZW50", parsedMsg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content)

		assert.Equal(t, "generic", parsedMsg.Body.IRenvelope.IRheader.IRmark.Type)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)
	})

	t.Run("successfully builds message with empty turnover", func(t *testing.T) {
		payload := models.CT600Request{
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

		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
		assert.Equal(t, "", parsedMsg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)
	})

	t.Run("successfully builds message with completely nil financials", func(t *testing.T) {
		payload := models.CT600Request{}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
	})
}

func TestBuildSandboxGovTalkMessage(t *testing.T) {
	t.Run("builds sandbox message with GatewayTest flag", func(t *testing.T) {
		payload := models.CT600Request{
			UTR: "1234567890",
			Financials: &models.Financials{
				ProfitAndLoss: &models.ProfitAndLoss{
					Turnover: ptrFloat64(75000.0),
				},
			},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := "c2FuZGJveF9peGJybA=="
		cfg := &SandboxConfig{
			GatewayUserID:   "test_user_id",
			GatewayPassword: "test_password",
		}

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, cfg)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 1, parsedMsg.Header.MessageDetails.GatewayTest)
		assert.Equal(t, "test_user_id", parsedMsg.Header.SenderDetails.IDAuthentication.SenderID)
		assert.NotNil(t, parsedMsg.Header.SenderDetails.IDAuthentication.Authentication)
		assert.Equal(t, "clear", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Method)
		assert.Equal(t, "principal", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Role)
		assert.Equal(t, "test_password", parsedMsg.Header.SenderDetails.IDAuthentication.Authentication.Value)
		assert.Equal(t, 75000.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
		assert.Equal(t, "c2FuZGJveF9peGJybA==", parsedMsg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)
	})

	t.Run("builds sandbox message with nil config", func(t *testing.T) {
		payload := models.CT600Request{
			UTR: "1234567890",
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
		payload := models.CT600Request{}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Empty(t, parsedMsg.GovTalkDetails.Keys.TaxReference)
	})

	t.Run("builds sandbox message with nil financials", func(t *testing.T) {
		payload := models.CT600Request{
			UTR: "1234567890",
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := "dGVzdA=="

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, &SandboxConfig{
			GatewayUserID:   "user",
			GatewayPassword: "pass",
		})
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
		assert.Equal(t, "dGVzdA==", parsedMsg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content)
	})

	t.Run("sets correct GovTalk envelope headers", func(t *testing.T) {
		payload := models.CT600Request{UTR: "1234567890"}
		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildSandboxGovTalkMessage(payload, ctData, ixbrlBase64, nil)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		assert.Equal(t, "http://www.govtalk.gov.uk/CM/envelope", parsedMsg.EnvelopeVersion)
		assert.Equal(t, "HMRC-CT-CT600", parsedMsg.Header.MessageDetails.Class)
		assert.Equal(t, "request", parsedMsg.Header.MessageDetails.Qualifier)
		assert.Equal(t, "submit", parsedMsg.Header.MessageDetails.Function)
		assert.Equal(t, "http://www.govtalk.gov.uk/taxation/CT/5", parsedMsg.Body.IRenvelope.Namespace)
	})

	t.Run("includes UTR in TaxReference key", func(t *testing.T) {
		payload := models.CT600Request{UTR: "1234567890"}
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
}
