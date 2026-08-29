package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"

	"kea-api/internal/crypto"
	"kea-api/internal/models"
)

// SandboxConfig holds credentials and flags required for HMRC ETS sandbox submissions.
type SandboxConfig struct {
	GatewayUserID   string
	GatewayPassword string
	VendorID        string
	ProductID       string
	ProductVersion  string
}

// GovTalkMessage is the top-level GovTalk XML envelope for CT600 submissions.
// Structure follows HMRC's official sample XML:
// https://assets.publishing.service.gov.uk/media/63d0ff2e8fa8f53fddf28ffc/CT600-Sample-No-attachments.xml
type GovTalkMessage struct {
	XMLName         xml.Name `xml:"GovTalkMessage"`
	Xmlns           string   `xml:"xmlns,attr"`
	XmlnsXsi        string   `xml:"xmlns:xsi,attr,omitempty"`
	EnvelopeVersion string   `xml:"EnvelopeVersion"`

	Header GovTalkHeader `xml:"Header"`

	GovTalkDetails GovTalkDetails `xml:"GovTalkDetails"`

	Body GovTalkBody `xml:"Body"`
}

type GovTalkHeader struct {
	MessageDetails struct {
		Class          string `xml:"Class"`
		Qualifier      string `xml:"Qualifier"`
		Function       string `xml:"Function"`
		CorrelationID  string `xml:"CorrelationID"`
		Transformation string `xml:"Transformation"`
		GatewayTest    int    `xml:"GatewayTest,omitempty"`
	} `xml:"MessageDetails"`
	SenderDetails struct {
		IDAuthentication struct {
			SenderID       string                 `xml:"SenderID"`
			Authentication *GovTalkAuthentication `xml:"Authentication,omitempty"`
		} `xml:"IDAuthentication"`
	} `xml:"SenderDetails"`
}

type GovTalkAuthentication struct {
	Method string `xml:"Method"`
	Role   string `xml:"Role"`
	Value  string `xml:"Value"`
}

type GovTalkDetails struct {
	Keys struct {
		TaxReference []GovTalkKey `xml:"Key"`
	} `xml:"Keys"`
	TargetDetails struct {
		Organisation string `xml:"Organisation"`
	} `xml:"TargetDetails"`
	ChannelRouting struct {
		Channel struct {
			URI     string `xml:"URI"`
			Product string `xml:"Product"`
			Version string `xml:"Version"`
		} `xml:"Channel"`
	} `xml:"ChannelRouting"`
}

type GovTalkKey struct {
	Type  string `xml:"Type,attr"`
	Value string `xml:",chardata"`
}

type GovTalkBody struct {
	IRenvelope IREnvelope `xml:"IRenvelope"`
}

type IREnvelope struct {
	XMLName   xml.Name  `xml:"IRenvelope"`
	Xmlns     string    `xml:"xmlns,attr"`
	IRheader  IRheader  `xml:"IRheader"`
	TaxReturn TaxReturn `xml:"CompanyTaxReturn"`
}

type IRheader struct {
	Keys struct {
		TaxReference []GovTalkKey `xml:"Key"`
	} `xml:"Keys"`
	PeriodEnd       string `xml:"PeriodEnd"`
	DefaultCurrency string `xml:"DefaultCurrency"`
	Manifest        struct {
		Contains struct {
			Reference struct {
				Namespace      string `xml:"Namespace"`
				SchemaVersion  string `xml:"SchemaVersion"`
				TopElementName string `xml:"TopElementName"`
			} `xml:"Reference"`
		} `xml:"Contains"`
	} `xml:"Manifest"`
	IRmark struct {
		Type  string `xml:"Type,attr"`
		Value string `xml:",chardata"`
	} `xml:"IRmark"`
	Sender string `xml:"Sender"`
}

type TaxReturn struct {
	ReturnType string `xml:"ReturnType,attr"`

	CompanyInformation struct {
		CompanyName        string `xml:"CompanyName"`
		RegistrationNumber string `xml:"RegistrationNumber"`
		Reference          string `xml:"Reference"`
		CompanyType        string `xml:"CompanyType"`
		PeriodCovered      struct {
			From string `xml:"From"`
			To   string `xml:"To"`
		} `xml:"PeriodCovered"`
	} `xml:"CompanyInformation"`

	ReturnInfoSummary struct {
		Accounts struct {
			ThisPeriodAccounts string `xml:"ThisPeriodAccounts,omitempty"`
			NoAccountsReason   string `xml:"NoAccountsReason,omitempty"`
		} `xml:"Accounts"`
		Computations struct {
			ThisPeriodComputations string `xml:"ThisPeriodComputations,omitempty"`
			NoComputationsReason   string `xml:"NoComputationsReason,omitempty"`
		} `xml:"Computations"`
	} `xml:"ReturnInfoSummary"`

	Turnover struct {
		Total float64 `xml:"Total"`
	} `xml:"Turnover"`

	CompanyTaxCalculation struct {
		Income struct {
			Trading struct {
				Profits              float64 `xml:"Profits"`
				LossesBroughtForward float64 `xml:"LossesBroughtForward"`
				NetProfits           float64 `xml:"NetProfits"`
			} `xml:"Trading"`
		} `xml:"Income"`
		ProfitsBeforeOtherDeductions float64 `xml:"ProfitsBeforeOtherDeductions"`
		ChargesAndReliefs            struct {
			ProfitsBeforeDonationsAndGroupRelief float64 `xml:"ProfitsBeforeDonationsAndGroupRelief"`
		} `xml:"ChargesAndReliefs"`
		ChargeableProfits        float64 `xml:"ChargeableProfits"`
		CorporationTaxChargeable struct {
			FinancialYearOne struct {
				Year    string `xml:"Year"`
				Details struct {
					Profit  float64 `xml:"Profit"`
					TaxRate float64 `xml:"TaxRate"`
					Tax     float64 `xml:"Tax"`
				} `xml:"Details"`
			} `xml:"FinancialYearOne"`
		} `xml:"CorporationTaxChargeable"`
		CorporationTax              float64 `xml:"CorporationTax"`
		NetCorporationTaxChargeable float64 `xml:"NetCorporationTaxChargeable"`
		TaxReliefsAndDeductions     struct {
			TotalReliefsAndDeductions float64 `xml:"TotalReliefsAndDeductions"`
		} `xml:"TaxReliefsAndDeductions"`
	} `xml:"CompanyTaxCalculation"`

	CalculationOfTaxOutstandingOrOverpaid struct {
		NetCorporationTaxLiability float64 `xml:"NetCorporationTaxLiability"`
		TaxChargeable              float64 `xml:"TaxChargeable"`
		TaxPayable                 float64 `xml:"TaxPayable"`
	} `xml:"CalculationOfTaxOutstandingOrOverpaid"`

	Declaration struct {
		AcceptDeclaration string `xml:"AcceptDeclaration"`
		Name              string `xml:"Name"`
		Status            string `xml:"Status"`
	} `xml:"Declaration"`

	AttachedFiles *AttachedFiles `xml:"AttachedFiles,omitempty"`
}

type AttachedFiles struct {
	XMLName        xml.Name `xml:"AttachedFiles"`
	XBRLSubmission struct {
		XMLName     xml.Name      `xml:"XBRLsubmission"`
		Accounts    *XBRLInstance `xml:"Accounts,omitempty"`
		Computation *XBRLInstance `xml:"Computation,omitempty"`
	} `xml:"XBRLsubmission"`
}

type XBRLInstance struct {
	Instance struct {
		InlineXBRLDocument struct {
			Content string `xml:",innerxml"`
		} `xml:"InlineXBRLDocument"`
	} `xml:"Instance"`
}

// BuildGovTalkMessage builds a GovTalk XML envelope for live HMRC submissions.
func BuildGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, ixbrlBase64 string) ([]byte, error) {
	msg := buildBaseGovTalkMessage(payload, ctData, ixbrlBase64)
	return encodeWithIRmark(msg)
}

// BuildSandboxGovTalkMessage builds a GovTalk XML envelope for the HMRC
// External Test Service (ETS). It sets GatewayTest=1 and injects the
// Government Gateway credentials supplied in cfg.
func BuildSandboxGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, ixbrlBase64 string, cfg *SandboxConfig) ([]byte, error) {
	msg := buildBaseGovTalkMessage(payload, ctData, ixbrlBase64)

	// Set sandbox flag
	msg.Header.MessageDetails.GatewayTest = 1

	// Inject Government Gateway credentials
	if cfg != nil {
		msg.Header.SenderDetails.IDAuthentication.SenderID = cfg.GatewayUserID
		msg.Header.SenderDetails.IDAuthentication.Authentication = &GovTalkAuthentication{
			Method: "clear",
			Role:   "Principal",
			Value:  cfg.GatewayPassword,
		}

		// Vendor ID routing
		if cfg.VendorID != "" {
			msg.GovTalkDetails.ChannelRouting.Channel.URI = cfg.VendorID
		}
		if cfg.ProductID != "" {
			msg.GovTalkDetails.ChannelRouting.Channel.Product = cfg.ProductID
		}
		if cfg.ProductVersion != "" {
			msg.GovTalkDetails.ChannelRouting.Channel.Version = cfg.ProductVersion
		}
	}

	return encodeWithIRmark(msg)
}

// BuildRoutedGovTalkMessage builds a CT600 GovTalk envelope routed by the
// per-filing environment: sandbox sets GatewayTest=1, live leaves it unset.
// Government Gateway credentials and vendor routing are always injected from
// the request itself.
func BuildRoutedGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, ixbrlBase64 string, environment string) ([]byte, error) {
	msg := buildBaseGovTalkMessage(payload, ctData, ixbrlBase64)

	if environment == models.EnvSandbox {
		msg.Header.MessageDetails.GatewayTest = 1
	}

	// Government Gateway credentials authorize the filing.
	if payload.Credentials.GovernmentGatewayID != "" {
		msg.Header.SenderDetails.IDAuthentication.SenderID = payload.Credentials.GovernmentGatewayID
		if payload.Credentials.GovernmentGatewayPassword != "" {
			msg.Header.SenderDetails.IDAuthentication.Authentication = &GovTalkAuthentication{
				Method: "clear",
				Role:   "Principal",
				Value:  payload.Credentials.GovernmentGatewayPassword,
			}
		}
	}

	// Vendor / product routing.
	if payload.VendorID != "" {
		msg.GovTalkDetails.ChannelRouting.Channel.URI = payload.VendorID
	}
	if payload.ProductID != "" {
		msg.GovTalkDetails.ChannelRouting.Channel.Product = payload.ProductID
	}
	if payload.ProductVersion != "" {
		msg.GovTalkDetails.ChannelRouting.Channel.Version = payload.ProductVersion
	}

	return encodeWithIRmark(msg)
}

func buildBaseGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, ixbrlBase64 string) GovTalkMessage {
	msg := GovTalkMessage{
		Xmlns:           "http://www.govtalk.gov.uk/CM/envelope",
		XmlnsXsi:        "http://www.w3.org/2001/XMLSchema-instance",
		EnvelopeVersion: "2.0",
	}

	// Header
	msg.Header.MessageDetails.Class = "HMRC-CT-CT600"
	msg.Header.MessageDetails.Qualifier = "request"
	msg.Header.MessageDetails.Function = "submit"
	msg.Header.MessageDetails.CorrelationID = ""
	msg.Header.MessageDetails.Transformation = "XML"

	// GovTalkDetails
	if payload.UTR != "" {
		msg.GovTalkDetails.Keys.TaxReference = append(
			msg.GovTalkDetails.Keys.TaxReference,
			GovTalkKey{Type: "UTR", Value: payload.UTR},
		)
	}
	msg.GovTalkDetails.TargetDetails.Organisation = "HMRC"
	msg.GovTalkDetails.ChannelRouting.Channel.URI = ""
	msg.GovTalkDetails.ChannelRouting.Channel.Product = ""
	msg.GovTalkDetails.ChannelRouting.Channel.Version = ""

	// IRenvelope
	msg.Body.IRenvelope.Xmlns = "http://www.govtalk.gov.uk/taxation/CT/5"

	// IRheader
	if payload.UTR != "" {
		msg.Body.IRenvelope.IRheader.Keys.TaxReference = append(
			msg.Body.IRenvelope.IRheader.Keys.TaxReference,
			GovTalkKey{Type: "UTR", Value: payload.UTR},
		)
	}
	msg.Body.IRenvelope.IRheader.PeriodEnd = payload.Period.End
	msg.Body.IRenvelope.IRheader.DefaultCurrency = "GBP"
	msg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.Namespace = "http://www.govtalk.gov.uk/taxation/CT/5"
	msg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.SchemaVersion = "2022-v1.99"
	msg.Body.IRenvelope.IRheader.Manifest.Contains.Reference.TopElementName = "CompanyTaxReturn"
	msg.Body.IRenvelope.IRheader.Sender = "Company"

	// CompanyTaxReturn
	msg.Body.IRenvelope.TaxReturn.ReturnType = "new"

	// CompanyInformation
	if ctData != nil && ctData.CompanyInfo != nil {
		if ctData.CompanyInfo.CompanyName != nil {
			msg.Body.IRenvelope.TaxReturn.CompanyInformation.CompanyName = *ctData.CompanyInfo.CompanyName
		}
		if ctData.CompanyInfo.TypeOfCompany != nil {
			msg.Body.IRenvelope.TaxReturn.CompanyInformation.CompanyType = *ctData.CompanyInfo.TypeOfCompany
		}
	}
	msg.Body.IRenvelope.TaxReturn.CompanyInformation.RegistrationNumber = payload.CompanyNumber
	msg.Body.IRenvelope.TaxReturn.CompanyInformation.Reference = payload.UTR

	// PeriodCovered
	if payload.Period.Start != "" {
		msg.Body.IRenvelope.TaxReturn.CompanyInformation.PeriodCovered.From = payload.Period.Start
	}
	if payload.Period.End != "" {
		msg.Body.IRenvelope.TaxReturn.CompanyInformation.PeriodCovered.To = payload.Period.End
	}

	// ReturnInfoSummary – default to no accounts/computations unless iXBRL provided
	if ixbrlBase64 != "" {
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Accounts.ThisPeriodAccounts = "yes"
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Computations.ThisPeriodComputations = "yes"
	} else {
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Accounts.NoAccountsReason = "Not within charge to CT"
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Computations.NoComputationsReason = "Not within charge to CT"
	}

	// Financials → Turnover, CompanyTaxCalculation.
	//
	// Profits are derived exactly as in the rendered iXBRL computations
	// (models.TotalProfitsChargeable), and the tax figures come from
	// CalculateCT600Tax's financial-year apportionment — never a flat rate —
	// so the structured XML always agrees with the attached document.
	turnover := extractTurnover(payload)
	msg.Body.IRenvelope.TaxReturn.Turnover.Total = turnover

	profits := models.TotalProfitsChargeable(payload.Financials, ctData)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.Income.Trading.Profits = profits
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.Income.Trading.LossesBroughtForward = 0
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.Income.Trading.NetProfits = profits
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.ProfitsBeforeOtherDeductions = profits
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.ChargesAndReliefs.ProfitsBeforeDonationsAndGroupRelief = profits
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.ChargeableProfits = profits

	figures := resolveTaxFigures(payload, ctData, profits)

	if figures.fy1Year != "" {
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.FinancialYearOne.Year = figures.fy1Year
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.FinancialYearOne.Details.Profit = figures.fy1Profit
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.FinancialYearOne.Details.TaxRate = figures.fy1Rate
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.FinancialYearOne.Details.Tax = figures.fy1Tax
	}
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTax = figures.corporationTax
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.NetCorporationTaxChargeable = figures.netLiability

	// TotalReliefsAndDeductions must reconcile CorporationTax (box 430) down to
	// NetCorporationTaxChargeable: it has to carry the full gross-to-net drop
	// (marginal relief plus any other reliefs already folded into netLiability
	// by CalculateCT600Tax), not just the additional-reliefs boxes. Reporting
	// it as a flat 0 while the two totals differ fails HMRC's business-logic
	// validation (error 3001) because the figures don't add up.
	totalRelief := figures.corporationTax - figures.netLiability
	if totalRelief < 0 {
		totalRelief = 0
	}
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.TaxReliefsAndDeductions.TotalReliefsAndDeductions = totalRelief

	msg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.NetCorporationTaxLiability = figures.netLiability
	msg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.TaxChargeable = figures.taxChargeable
	msg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.TaxPayable = figures.selfAssessment

	// Declaration: signed by the declarant, not the repayment nominee.
	msg.Body.IRenvelope.TaxReturn.Declaration.AcceptDeclaration = "yes"
	if payload.Declarant != nil && payload.Declarant.Name != "" {
		msg.Body.IRenvelope.TaxReturn.Declaration.Name = payload.Declarant.Name
	}
	if msg.Body.IRenvelope.TaxReturn.Declaration.Name == "" {
		msg.Body.IRenvelope.TaxReturn.Declaration.Name = "Company Director"
	}
	if msg.Body.IRenvelope.TaxReturn.Declaration.Status == "" {
		msg.Body.IRenvelope.TaxReturn.Declaration.Status = "Director"
	}

	// Attached files (iXBRL)
	if ixbrlBase64 != "" {
		msg.Body.IRenvelope.TaxReturn.AttachedFiles = &AttachedFiles{}
		msg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Accounts = &XBRLInstance{}
		msg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Accounts.Instance.InlineXBRLDocument.Content = ixbrlBase64
	}

	return msg
}

// taxFigures are the CompanyTaxCalculation values embedded in the GovTalk
// XML. They mirror the CT600 boxes the renderer prints (430/440/470/475/528).
type taxFigures struct {
	fy1Year        string
	fy1Profit      float64
	fy1Rate        float64
	fy1Tax         float64
	corporationTax float64 // box 430
	taxChargeable  float64 // box 440
	netLiability   float64 // box 475
	selfAssessment float64 // box 528
}

// resolveTaxFigures returns the apportioned tax figures for a return. When
// the caller (the HTTP handler) has already run CalculateCT600Tax on ctData
// the computed boxes are reused; otherwise they are computed here so every
// submission carries figures consistent with the attached iXBRL.
func resolveTaxFigures(payload models.CT600Request, ctData *models.CT600Data, profits float64) taxFigures {
	if profits > 0 {
		data := ctData
		if data == nil {
			data = &models.CT600Data{}
		}
		data.Normalize()
		if data.ExtraFields == nil || data.ExtraFields.CorporationTax == nil {
			if err := CalculateCT600Tax(payload.Period.Start, payload.Period.End, profits, profits, data); err == nil {
				ctData = data
			}
		}
	}

	f := taxFigures{}
	if ctData == nil {
		return f
	}
	if ctData.TaxCalculation != nil {
		if y := ctData.TaxCalculation.FY1; y != nil {
			f.fy1Year = strconv.Itoa(*y)
		}
		f.fy1Profit = ptrVal(ctData.TaxCalculation.FY1Profit1)
		f.fy1Rate = ptrVal(ctData.TaxCalculation.FY1RateOfTax1)
		f.fy1Tax = ptrVal(ctData.TaxCalculation.FY1Tax1)
	}
	if ctData.ExtraFields != nil {
		f.corporationTax = ptrVal(ctData.ExtraFields.CorporationTax)
		f.taxChargeable = ptrVal(ctData.ExtraFields.CorporationTaxChargeable)
		f.netLiability = ptrVal(ctData.ExtraFields.NetCorporationTaxLiability)
		f.selfAssessment = ptrVal(ctData.ExtraFields.SelfAssessmentOfTaxPayable)
	}
	return f
}

func extractTurnover(payload models.CT600Request) float64 {
	if payload.Financials != nil && payload.Financials.ProfitAndLoss != nil && payload.Financials.ProfitAndLoss.Turnover != nil {
		return *payload.Financials.ProfitAndLoss.Turnover
	}
	return 0
}

func ptrVal(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

// govTalkPollMessage is the GovTalk envelope shape for a "poll" request.
// Per the GovTalk 2.0 transport spec, a poll reuses the Header/GovTalkDetails
// routing of the original submission but carries an empty Body — no
// IRenvelope payload — and Qualifier is "poll" rather than "request".
type govTalkPollMessage struct {
	XMLName         xml.Name       `xml:"GovTalkMessage"`
	Xmlns           string         `xml:"xmlns,attr"`
	EnvelopeVersion string         `xml:"EnvelopeVersion"`
	Header          GovTalkHeader  `xml:"Header"`
	GovTalkDetails  GovTalkDetails `xml:"GovTalkDetails"`
	Body            struct{}       `xml:"Body"`
}

// pollSourceMessage extracts just the fields of a previously-built GovTalk
// submission that a poll request must mirror exactly: HMRC rejects a poll
// whose Class, GatewayTest flag, or sender credentials don't match the
// original submission it's checking on.
type pollSourceMessage struct {
	Header struct {
		MessageDetails struct {
			Class       string `xml:"Class"`
			GatewayTest int    `xml:"GatewayTest"`
		} `xml:"MessageDetails"`
		SenderDetails struct {
			IDAuthentication struct {
				SenderID       string                 `xml:"SenderID"`
				Authentication *GovTalkAuthentication `xml:"Authentication"`
			} `xml:"IDAuthentication"`
		} `xml:"SenderDetails"`
	} `xml:"Header"`
}

// BuildPollMessage builds a GovTalk "poll" envelope used to check the status
// of a message identified by correlationID, previously submitted as
// originalPayload. HMRC's Document Submission Protocol requires the poll to
// carry the same Class, GatewayTest flag, and sender authentication as the
// original submission — deriving them from originalPayload keeps the poll in
// lockstep with whatever was actually sent, rather than risking drift from a
// separately-threaded copy of the credentials.
func BuildPollMessage(originalPayload []byte, correlationID string) ([]byte, error) {
	var src pollSourceMessage
	if err := xml.Unmarshal(originalPayload, &src); err != nil {
		return nil, fmt.Errorf("parsing original submission to build poll request: %w", err)
	}

	msg := govTalkPollMessage{
		Xmlns:           "http://www.govtalk.gov.uk/CM/envelope",
		EnvelopeVersion: "2.0",
	}
	msg.Header.MessageDetails.Class = src.Header.MessageDetails.Class
	msg.Header.MessageDetails.Qualifier = "poll"
	msg.Header.MessageDetails.Function = "submit"
	msg.Header.MessageDetails.CorrelationID = correlationID
	msg.Header.MessageDetails.Transformation = "XML"
	msg.Header.MessageDetails.GatewayTest = src.Header.MessageDetails.GatewayTest
	msg.Header.SenderDetails.IDAuthentication.SenderID = src.Header.SenderDetails.IDAuthentication.SenderID
	msg.Header.SenderDetails.IDAuthentication.Authentication = src.Header.SenderDetails.IDAuthentication.Authentication
	msg.GovTalkDetails.TargetDetails.Organisation = "HMRC"

	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// encodeWithIRmark serialises msg to XML, computes the IRmark over the body,
// injects it, and returns the final encoded bytes.
func encodeWithIRmark(msg GovTalkMessage) ([]byte, error) {
	// First pass: encode without IRmark to compute the hash
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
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
	finalEnc.Indent("", "\t")
	if err := finalEnc.Encode(msg); err != nil {
		return nil, err
	}

	return finalBuf.Bytes(), nil
}
