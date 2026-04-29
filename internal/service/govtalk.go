package service

import (
	"bytes"
	"encoding/xml"
	"kea-api/internal/crypto"
	"kea-api/internal/models"
)

// SandboxConfig holds credentials and flags required for HMRC ETS sandbox submissions.
type SandboxConfig struct {
	// GatewayUserID is the Government Gateway User ID for the test account.
	GatewayUserID string
	// GatewayPassword is the Government Gateway password for the test account.
	GatewayPassword string
}

type GovTalkMessage struct {
	XMLName         xml.Name `xml:"GovTalkMessage"`
	EnvelopeVersion string   `xml:"xmlns,attr"`

	Header struct {
		MessageDetails struct {
			Class         string `xml:"Class"`
			Qualifier     string `xml:"Qualifier"`
			Function      string `xml:"Function"`
			CorrelationID string `xml:"CorrelationID,omitempty"`
			// GatewayTest is set to 1 when targeting the HMRC External Test Service (ETS).
			GatewayTest int `xml:"GatewayTest,omitempty"`
		} `xml:"MessageDetails"`
		SenderDetails struct {
			IDAuthentication struct {
				SenderID string `xml:"SenderID"`
				Role     string `xml:"Role,omitempty"`
				// Authentication holds the Government Gateway credentials.
				Authentication *govTalkAuthentication `xml:"Authentication,omitempty"`
			} `xml:"IDAuthentication"`
		} `xml:"SenderDetails"`
	} `xml:"Header"`

	GovTalkDetails struct {
		Keys struct {
			TaxReference []struct {
				Type  string `xml:"Type,attr"`
				Value string `xml:",chardata"`
			} `xml:"Key"`
		} `xml:"Keys"`
	} `xml:"GovTalkDetails"`

	Body struct {
		IRenvelope struct {
			XMLName   xml.Name `xml:"IRenvelope"`
			Namespace string   `xml:"xmlns,attr"`
			IRheader  struct {
				IRmark struct {
					Type  string `xml:"Type,attr"`
					Value string `xml:",chardata"`
				} `xml:"IRmark"`
			} `xml:"IRheader"`
			CT600 struct {
				// Stub for actual CT600 payload
				Turnover float64 `xml:"Box145"`
			} `xml:"CT600"`
			InlineXBRLDocumentSet struct {
				EncodedInlineXBRLDocument struct {
					Content string `xml:",chardata"`
				} `xml:"EncodedInlineXBRLDocument"`
			} `xml:"InlineXBRLDocumentSet"`
		} `xml:"IRenvelope"`
	} `xml:"Body"`
}

func BuildGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, ixbrlBase64 string) ([]byte, error) {
	msg := GovTalkMessage{
		EnvelopeVersion: "http://www.govtalk.gov.uk/CM/envelope",
	}

	// Populate rigid GovTalk XML envelope
	msg.Header.MessageDetails.Class = "HMRC-CT-CT600"
	msg.Header.MessageDetails.Qualifier = "request"
	msg.Header.MessageDetails.Function = "submit"

	// Example payload mapping
	msg.Body.IRenvelope.Namespace = "http://www.govtalk.gov.uk/taxation/CT/5"
	if payload.Financials != nil && payload.Financials.ProfitAndLoss != nil && payload.Financials.ProfitAndLoss.Turnover != nil {
		msg.Body.IRenvelope.CT600.Turnover = *payload.Financials.ProfitAndLoss.Turnover
	}

	// Inject the Base64 ixbrl
	msg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content = ixbrlBase64

	return encodeWithIRmark(msg)
}

// govTalkAuthentication represents the <Authentication> element inside
// <IDAuthentication>, used for Government Gateway credential submission.
// The "clear" method transmits the password inside the XML body; the connection
// to the HMRC Transaction Engine is always made over TLS, which protects the
// credential in transit.
type govTalkAuthentication struct {
	Method string `xml:"Method"`
	Role   string `xml:"Role"`
	Value  string `xml:"Value"`
}

// BuildSandboxGovTalkMessage builds a GovTalk XML envelope for the HMRC
// External Test Service (ETS). It sets GatewayTest=1 and injects the
// Government Gateway credentials supplied in cfg.
func BuildSandboxGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, ixbrlBase64 string, cfg *SandboxConfig) ([]byte, error) {
	msg := GovTalkMessage{
		EnvelopeVersion: "http://www.govtalk.gov.uk/CM/envelope",
	}

	// Populate GovTalk XML envelope headers
	msg.Header.MessageDetails.Class = "HMRC-CT-CT600"
	msg.Header.MessageDetails.Qualifier = "request"
	msg.Header.MessageDetails.Function = "submit"
	msg.Header.MessageDetails.GatewayTest = 1

	// Inject Government Gateway credentials when provided
	if cfg != nil {
		msg.Header.SenderDetails.IDAuthentication.SenderID = cfg.GatewayUserID
		msg.Header.SenderDetails.IDAuthentication.Authentication = &govTalkAuthentication{
			Method: "clear",
			Role:   "principal",
			Value:  cfg.GatewayPassword,
		}
	}

	// Populate UTR key
	if payload.UTR != "" {
		msg.GovTalkDetails.Keys.TaxReference = append(
			msg.GovTalkDetails.Keys.TaxReference,
			struct {
				Type  string `xml:"Type,attr"`
				Value string `xml:",chardata"`
			}{Type: "UTR", Value: payload.UTR},
		)
	}

	msg.Body.IRenvelope.Namespace = "http://www.govtalk.gov.uk/taxation/CT/5"
	if payload.Financials != nil && payload.Financials.ProfitAndLoss != nil && payload.Financials.ProfitAndLoss.Turnover != nil {
		msg.Body.IRenvelope.CT600.Turnover = *payload.Financials.ProfitAndLoss.Turnover
	}
	msg.Body.IRenvelope.InlineXBRLDocumentSet.EncodedInlineXBRLDocument.Content = ixbrlBase64

	return encodeWithIRmark(msg)
}

// encodeWithIRmark serialises msg to XML, computes the IRmark over the body,
// injects it, and returns the final encoded bytes.
func encodeWithIRmark(msg GovTalkMessage) ([]byte, error) {
	// First pass: encode without IRmark to compute the hash
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}

	irMark, err := crypto.ProcessXMLForIRmark(buf.String())
	if err != nil {
		return nil, err
	}

	msg.Body.IRenvelope.IRheader.IRmark.Type = "generic"
	msg.Body.IRenvelope.IRheader.IRmark.Value = irMark

	// Second pass: encode again with IRmark
	var finalBuf bytes.Buffer
	finalBuf.WriteString(xml.Header)
	finalEnc := xml.NewEncoder(&finalBuf)
	finalEnc.Indent("", "  ")
	if err := finalEnc.Encode(msg); err != nil {
		return nil, err
	}

	return finalBuf.Bytes(), nil
}
