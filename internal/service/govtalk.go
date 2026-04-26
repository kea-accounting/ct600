package service

import (
	"bytes"
	"encoding/xml"
	"kea-api/internal/crypto"
	"kea-api/internal/models"
)

type GovTalkMessage struct {
	XMLName         xml.Name `xml:"GovTalkMessage"`
	EnvelopeVersion string   `xml:"xmlns,attr"`

	Header struct {
		MessageDetails struct {
			Class         string `xml:"Class"`
			Qualifier     string `xml:"Qualifier"`
			Function      string `xml:"Function"`
			CorrelationID string `xml:"CorrelationID,omitempty"`
		} `xml:"MessageDetails"`
		SenderDetails struct {
			IDAuthentication struct {
				SenderID string `xml:"SenderID"`
				Role     string `xml:"Role"`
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

	// First encode without IRmark to compute the hash
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}

	rawXML := buf.String()
	irMark, err := crypto.ProcessXMLForIRmark(rawXML)
	if err != nil {
		return nil, err
	}

	msg.Body.IRenvelope.IRheader.IRmark.Type = "generic"
	msg.Body.IRenvelope.IRheader.IRmark.Value = irMark

	// Encode again with IRmark
	var finalBuf bytes.Buffer
	finalBuf.WriteString(xml.Header)
	finalEnc := xml.NewEncoder(&finalBuf)
	finalEnc.Indent("", "  ")
	if err := finalEnc.Encode(msg); err != nil {
		return nil, err
	}

	return finalBuf.Bytes(), nil
}
