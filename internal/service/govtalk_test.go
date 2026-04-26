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
		ixbrlBase64 := "dGVzdF9peGJybF9jb250ZW50" // "test_ixbrl_content" in base64

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		// Unmarshal back to verify structure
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
				ProfitAndLoss: &models.ProfitAndLoss{
					// Turnover is nil
				},
			},
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		// Defaults to 0 when nil
		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
		assert.Equal(t, "", parsedMsg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content)
		assert.NotEmpty(t, parsedMsg.Body.IRenvelope.IRheader.IRmark.Value)
	})

	t.Run("successfully builds message with completely nil financials", func(t *testing.T) {
		payload := models.CT600Request{
			// Financials is nil
		}

		ctData := &models.CT600Data{}
		ixbrlBase64 := ""

		result, err := BuildGovTalkMessage(payload, ctData, ixbrlBase64)
		require.NoError(t, err)

		var parsedMsg GovTalkMessage
		err = xml.Unmarshal(result, &parsedMsg)
		require.NoError(t, err)

		// Defaults to 0 when nil
		assert.Equal(t, 0.0, parsedMsg.Body.IRenvelope.CT600.Turnover)
	})
}
