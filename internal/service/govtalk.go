package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"time"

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

// GovTalkMessage is the top-level GovTalk XML envelope supporting the full range
// of GovTalk requests and responses (submit/delete, request/poll/response/error/ack).
type GovTalkMessage struct {
	XMLName         xml.Name        `xml:"GovTalkMessage"`
	Xmlns           string          `xml:"xmlns,attr"`
	XmlnsXsi        string          `xml:"xmlns:xsi,attr,omitempty"`
	EnvelopeVersion string          `xml:"EnvelopeVersion"`
	Header          GovTalkHeader   `xml:"Header"`
	GovTalkDetails  *GovTalkDetails `xml:"GovTalkDetails,omitempty"`
	Body            *GovTalkBody    `xml:"Body,omitempty"`
}

type GovTalkHeader struct {
	MessageDetails MessageDetails `xml:"MessageDetails"`
	SenderDetails  *SenderDetails `xml:"SenderDetails,omitempty"`
}

type MessageDetails struct {
	Class            string            `xml:"Class"`
	Qualifier        string            `xml:"Qualifier"`
	Function         string            `xml:"Function"`
	TransactionID    string            `xml:"TransactionID,omitempty"`
	CorrelationID    string            `xml:"CorrelationID,omitempty"`
	ResponseEndPoint *ResponseEndPoint `xml:"ResponseEndPoint,omitempty"`
	Transformation   string            `xml:"Transformation,omitempty"`
	GatewayTest      int               `xml:"GatewayTest,omitempty"`
}

type ResponseEndPoint struct {
	PollInterval string `xml:"PollInterval,attr,omitempty"`
	Value        string `xml:",chardata"`
}

type SenderDetails struct {
	IDAuthentication *IDAuthentication `xml:"IDAuthentication,omitempty"`
	EmailAddress     string            `xml:"EmailAddress,omitempty"`
}

type IDAuthentication struct {
	SenderID       string                 `xml:"SenderID,omitempty"`
	Authentication *GovTalkAuthentication `xml:"Authentication,omitempty"`
}

type GovTalkAuthentication struct {
	Method string `xml:"Method"`
	Role   string `xml:"Role"`
	Value  string `xml:"Value"`
}

type GovTalkDetails struct {
	Keys           *GovTalkKeys    `xml:"Keys,omitempty"`
	TargetDetails  *TargetDetails  `xml:"TargetDetails,omitempty"`
	ChannelRouting *ChannelRouting `xml:"ChannelRouting,omitempty"`
	GovTalkErrors  *GovTalkErrors  `xml:"GovTalkErrors,omitempty"`
}

type GovTalkKeys struct {
	TaxReference []GovTalkKey `xml:"Key,omitempty"`
}

type TargetDetails struct {
	Organisation string `xml:"Organisation,omitempty"`
}

type ChannelRouting struct {
	Channel   *Channel `xml:"Channel,omitempty"`
	Timestamp string   `xml:"Timestamp,omitempty"`
}

type Channel struct {
	URI     string `xml:"URI,omitempty"`
	Product string `xml:"Product,omitempty"`
	Version string `xml:"Version,omitempty"`
}

type GovTalkKey struct {
	Type  string `xml:"Type,attr"`
	Value string `xml:",chardata"`
}

type GovTalkErrors struct {
	Errors []GovTalkError `xml:"Error"`
}

type GovTalkError struct {
	RaisedBy string `xml:"RaisedBy,omitempty"`
	Number   string `xml:"Number,omitempty"`
	Type     string `xml:"Type,omitempty"`
	Text     string `xml:"Text,omitempty"`
	Location string `xml:"Location,omitempty"`
}

type GovTalkBody struct {
	XMLName         xml.Name         `xml:"Body"`
	IRenvelope      *IREnvelope      `xml:"IRenvelope,omitempty"`
	SuccessResponse *SuccessResponse `xml:"SuccessResponse,omitempty"`
	ErrorResponse   *ErrorResponse   `xml:"ErrorResponse,omitempty"`
}

type SuccessResponse struct {
	XMLName xml.Name `xml:"http://www.inlandrevenue.gov.uk/SuccessResponse SuccessResponse"`
	Message string   `xml:"Message,omitempty"`
}

type ErrorResponse struct {
	XMLName xml.Name       `xml:"http://www.govtalk.gov.uk/CM/errorresponse ErrorResponse"`
	Errors  []GovTalkError `xml:"Error"`
}

type IREnvelope struct {
	XMLName   xml.Name  `xml:"IRenvelope"`
	Xmlns     string    `xml:"xmlns,attr"`
	IRheader  IRheader  `xml:"IRheader"`
	TaxReturn TaxReturn `xml:"CompanyTaxReturn"`
}

type IRMark struct {
	Type  string `xml:"Type,attr"`
	Value string `xml:",chardata"`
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
	IRmark *IRMark `xml:"IRmark,omitempty"`
	Sender string  `xml:"Sender"`
}

type FinancialYear struct {
	Year    string               `xml:"Year"`
	Details FinancialYearDetails `xml:"Details"`
}

type FinancialYearDetails struct {
	Profit  HMRCDecimal `xml:"Profit"`
	TaxRate HMRCDecimal `xml:"TaxRate"`
	Tax     HMRCDecimal `xml:"Tax"`
}

type AssociatedCompanies struct {
	ThisPeriod                        *int                               `xml:"ThisPeriod,omitempty"`
	AssociatedCompaniesFinancialYears *AssociatedCompaniesFinancialYears `xml:"AssociatedCompaniesFinancialYears,omitempty"`
	StartingOrSmallCompaniesRate      string                             `xml:"StartingOrSmallCompaniesRate,omitempty"`
}

type AssociatedCompaniesFinancialYears struct {
	FirstYear  int `xml:"FirstYear"`
	SecondYear int `xml:"SecondYear"`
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
		Total HMRCDecimal `xml:"Total"`
	} `xml:"Turnover"`

	CompanyTaxCalculation struct {
		Income struct {
			Trading struct {
				Profits              HMRCDecimal `xml:"Profits"`
				LossesBroughtForward HMRCDecimal `xml:"LossesBroughtForward"`
				NetProfits           HMRCDecimal `xml:"NetProfits"`
			} `xml:"Trading"`
		} `xml:"Income"`
		ProfitsBeforeOtherDeductions HMRCDecimal `xml:"ProfitsBeforeOtherDeductions"`
		ChargesAndReliefs            struct {
			ProfitsBeforeDonationsAndGroupRelief HMRCDecimal `xml:"ProfitsBeforeDonationsAndGroupRelief"`
		} `xml:"ChargesAndReliefs"`
		ChargeableProfits        HMRCDecimal `xml:"ChargeableProfits"`
		CorporationTaxChargeable struct {
			AssociatedCompanies *AssociatedCompanies `xml:"AssociatedCompanies,omitempty"`
			FinancialYearOne    FinancialYear        `xml:"FinancialYearOne"`
			FinancialYearTwo    *FinancialYear       `xml:"FinancialYearTwo,omitempty"`
		} `xml:"CorporationTaxChargeable"`
		CorporationTax                   HMRCDecimal `xml:"CorporationTax"`
		MarginalReliefForRingFenceTrades HMRCDecimal `xml:"MarginalReliefForRingFenceTrades"`
		NetCorporationTaxChargeable      HMRCDecimal `xml:"NetCorporationTaxChargeable"`
		TaxReliefsAndDeductions          struct {
			TotalReliefsAndDeductions HMRCDecimal `xml:"TotalReliefsAndDeductions"`
		} `xml:"TaxReliefsAndDeductions"`
	} `xml:"CompanyTaxCalculation"`

	CalculationOfTaxOutstandingOrOverpaid struct {
		NetCorporationTaxLiability HMRCDecimal `xml:"NetCorporationTaxLiability"`
		TaxChargeable              HMRCDecimal `xml:"TaxChargeable"`
		TaxPayable                 HMRCDecimal `xml:"TaxPayable"`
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
		Computation *XBRLInstance `xml:"Computation,omitempty"`
		Accounts    *XBRLInstance `xml:"Accounts,omitempty"`
	} `xml:"XBRLsubmission"`
}

type XBRLInstance struct {
	Instance struct {
		InlineXBRLDocument struct {
			Content string `xml:",innerxml"`
		} `xml:"InlineXBRLDocument"`
	} `xml:"Instance"`
}

// HMRCDecimal wraps float64 to ensure XML marshaling always outputs
// two decimal places (e.g., 10825.00) required by HMRC's CT600 schema.
type HMRCDecimal float64

func (d HMRCDecimal) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	val := fmt.Sprintf("%.2f", float64(d))
	return e.EncodeElement(val, start)
}

// ParseGovTalkMessage unmarshals any incoming GovTalk envelope (request, response, error, ack)
// into a unified Go structure for easy inspection of HMRC Gateway or Departmental responses.
func ParseGovTalkMessage(data []byte) (*GovTalkMessage, error) {
	var msg GovTalkMessage
	if err := xml.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// BuildGovTalkMessage builds a GovTalk XML envelope for live HMRC submissions.
func BuildGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, computation string, accounts string) ([]byte, error) {
	msg := buildBaseGovTalkMessage(payload, ctData, computation, accounts)
	return encodeWithIRmark(msg)
}

// BuildSandboxGovTalkMessage builds a GovTalk XML envelope for the HMRC External Test Service (ETS).
func BuildSandboxGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, computation string, accounts string, cfg *SandboxConfig) ([]byte, error) {
	msg := buildBaseGovTalkMessage(payload, ctData, computation, accounts)

	msg.Header.MessageDetails.GatewayTest = 1
	if cfg != nil {
		if msg.Header.SenderDetails.IDAuthentication == nil {
			msg.Header.SenderDetails.IDAuthentication = &IDAuthentication{}
		}
		msg.Header.SenderDetails.IDAuthentication.SenderID = cfg.GatewayUserID
		msg.Header.SenderDetails.IDAuthentication.Authentication = &GovTalkAuthentication{
			Method: "clear",
			Role:   "Principal",
			Value:  cfg.GatewayPassword,
		}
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

// BuildRoutedGovTalkMessage builds a CT600 GovTalk envelope routed by the per-filing environment.
func BuildRoutedGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, computation string, accounts string, environment string) ([]byte, error) {
	msg := buildBaseGovTalkMessage(payload, ctData, computation, accounts)

	if environment == models.EnvSandbox {
		msg.Header.MessageDetails.GatewayTest = 1
	}

	if payload.Credentials.GovernmentGatewayID != "" {
		if msg.Header.SenderDetails.IDAuthentication == nil {
			msg.Header.SenderDetails.IDAuthentication = &IDAuthentication{}
		}
		msg.Header.SenderDetails.IDAuthentication.SenderID = payload.Credentials.GovernmentGatewayID
		if payload.Credentials.GovernmentGatewayPassword != "" {
			msg.Header.SenderDetails.IDAuthentication.Authentication = &GovTalkAuthentication{
				Method: "clear",
				Role:   "Principal",
				Value:  payload.Credentials.GovernmentGatewayPassword,
			}
		}
	}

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

func buildBaseGovTalkMessage(payload models.CT600Request, ctData *models.CT600Data, computation string, accounts string) GovTalkMessage {
	msg := GovTalkMessage{
		Xmlns:           "http://www.govtalk.gov.uk/CM/envelope",
		XmlnsXsi:        "http://www.w3.org/2001/XMLSchema-instance",
		EnvelopeVersion: "2.0",
		Header: GovTalkHeader{
			MessageDetails: MessageDetails{
				Class:          "HMRC-CT-CT600-TIL",
				Qualifier:      "request",
				Function:       "submit",
				Transformation: "XML",
			},
			SenderDetails: &SenderDetails{},
		},
		GovTalkDetails: &GovTalkDetails{
			Keys: &GovTalkKeys{},
			TargetDetails: &TargetDetails{
				Organisation: "HMRC",
			},
			ChannelRouting: &ChannelRouting{
				Channel:   &Channel{},
				Timestamp: time.Now().Format(time.RFC3339),
			},
		},
		Body: &GovTalkBody{
			IRenvelope: &IREnvelope{
				Xmlns: "http://www.govtalk.gov.uk/taxation/CT/5",
			},
		},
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

	// ReturnInfoSummary
	if computation != "" {
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Computations.ThisPeriodComputations = "yes"
	} else {
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Computations.NoComputationsReason = "Not within charge to CT"
	}

	if accounts != "" {
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Accounts.ThisPeriodAccounts = "yes"
	} else {
		msg.Body.IRenvelope.TaxReturn.ReturnInfoSummary.Accounts.NoAccountsReason = "Not within charge to CT"
	}

	// Financials & Calculations
	turnover := extractTurnover(payload)
	msg.Body.IRenvelope.TaxReturn.Turnover.Total = HMRCDecimal(turnover)

	profits := models.TotalProfitsChargeable(payload.Financials, ctData)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.Income.Trading.Profits = HMRCDecimal(profits)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.Income.Trading.LossesBroughtForward = 0
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.Income.Trading.NetProfits = HMRCDecimal(profits)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.ProfitsBeforeOtherDeductions = HMRCDecimal(profits)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.ChargesAndReliefs.ProfitsBeforeDonationsAndGroupRelief = HMRCDecimal(profits)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.ChargeableProfits = HMRCDecimal(profits)

	figures := resolveTaxFigures(payload, ctData, profits)

	if figures.fy1Year != "" {
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.FinancialYearOne = FinancialYear{
			Year: figures.fy1Year,
			Details: FinancialYearDetails{
				Profit:  HMRCDecimal(figures.fy1Profit),
				TaxRate: HMRCDecimal(figures.fy1Rate * 100),
				Tax:     HMRCDecimal(figures.fy1Tax),
			},
		}
	}
	if figures.fy2Year != "" {
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.FinancialYearTwo = &FinancialYear{
			Year: figures.fy2Year,
			Details: FinancialYearDetails{
				Profit:  HMRCDecimal(figures.fy2Profit),
				TaxRate: HMRCDecimal(figures.fy2Rate * 100),
				Tax:     HMRCDecimal(figures.fy2Tax),
			},
		}
	}

	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTax = HMRCDecimal(figures.corporationTax)
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.NetCorporationTaxChargeable = HMRCDecimal(figures.taxChargeable)
	if figures.marginalRateRelief > 0 && payload.CT600 != nil && payload.CT600.ExtraFields != nil {
		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.CorporationTaxChargeable.AssociatedCompanies = &AssociatedCompanies{
			StartingOrSmallCompaniesRate: "yes",
			ThisPeriod:                   payload.CT600.ExtraFields.NumberOfAssociatedCompaniesInThisPeriod,
			AssociatedCompaniesFinancialYears: &AssociatedCompaniesFinancialYears{
				FirstYear:  payload.CT600.ExtraFields.NumberOfAssociatedCompaniesInTheFirstFinancialYear,
				SecondYear: payload.CT600.ExtraFields.NumberOfAssociatedCompaniesInTheSecondFinancialYear,
			},
		}

		msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.MarginalReliefForRingFenceTrades = HMRCDecimal(figures.marginalRateRelief)
	}
	msg.Body.IRenvelope.TaxReturn.CompanyTaxCalculation.TaxReliefsAndDeductions.TotalReliefsAndDeductions = HMRCDecimal(figures.totalReliefsAndDeductions)

	msg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.NetCorporationTaxLiability = HMRCDecimal(figures.netLiability)
	msg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.TaxChargeable = HMRCDecimal(figures.taxChargeable)
	msg.Body.IRenvelope.TaxReturn.CalculationOfTaxOutstandingOrOverpaid.TaxPayable = HMRCDecimal(figures.selfAssessment)

	// Declaration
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
	if computation != "" || accounts != "" {
		msg.Body.IRenvelope.TaxReturn.AttachedFiles = &AttachedFiles{}

		if accounts != "" {
			msg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Accounts = &XBRLInstance{}
			msg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Accounts.Instance.InlineXBRLDocument.Content = accounts
		}

		if computation != "" {
			msg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Computation = &XBRLInstance{}
			msg.Body.IRenvelope.TaxReturn.AttachedFiles.XBRLSubmission.Computation.Instance.InlineXBRLDocument.Content = computation
		}
	}

	return msg
}

// BuildPollMessage builds a GovTalk submit/poll message to check the status of a submission.
func BuildPollMessage(originalPayload []byte, correlationID string) ([]byte, error) {
	src, err := ParseGovTalkMessage(originalPayload)
	if err != nil {
		return nil, fmt.Errorf("parsing original submission: %w", err)
	}

	msg := GovTalkMessage{
		Xmlns:           "http://www.govtalk.gov.uk/CM/envelope",
		EnvelopeVersion: "2.0",
		Header: GovTalkHeader{
			MessageDetails: MessageDetails{
				Class:          src.Header.MessageDetails.Class,
				Qualifier:      "poll",
				Function:       "submit",
				CorrelationID:  correlationID,
				Transformation: "XML",
				GatewayTest:    src.Header.MessageDetails.GatewayTest,
			},
		},
		GovTalkDetails: &GovTalkDetails{
			Keys: &GovTalkKeys{},
		},
	}
	return marshalXML(msg)
}

// BuildDeleteRequest builds a delete/request GovTalk message.
func BuildDeleteRequest(class, correlationID, transactionID string, gatewayTest int) ([]byte, error) {
	msg := GovTalkMessage{
		Xmlns:           "http://www.govtalk.gov.uk/CM/envelope",
		EnvelopeVersion: "2.0",
		Header: GovTalkHeader{
			MessageDetails: MessageDetails{
				Class:          class,
				Qualifier:      "request",
				Function:       "delete",
				TransactionID:  transactionID,
				CorrelationID:  correlationID,
				Transformation: "XML",
				GatewayTest:    gatewayTest,
			},
		},
		GovTalkDetails: &GovTalkDetails{
			Keys: &GovTalkKeys{},
		},
	}
	return marshalXML(msg)
}

// taxFigures are the CompanyTaxCalculation values embedded in the GovTalk XML.
type taxFigures struct {
	fy1Year                   string
	fy1Profit                 float64
	fy1Rate                   float64
	fy1Tax                    float64
	fy2Year                   string
	fy2Profit                 float64
	fy2Rate                   float64
	fy2Tax                    float64
	corporationTax            float64
	taxChargeable             float64
	netLiability              float64
	selfAssessment            float64
	totalReliefsAndDeductions float64
	marginalRateRelief        float64
}

// resolveTaxFigures returns the apportioned tax figures for a return.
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

		if y := ctData.TaxCalculation.FY2; y != nil {
			f.fy2Year = strconv.Itoa(*y)
		}
		f.fy2Profit = ptrVal(ctData.TaxCalculation.FY2Profit1)
		f.fy2Rate = ptrVal(ctData.TaxCalculation.FY2RateOfTax1)
		f.fy2Tax = ptrVal(ctData.TaxCalculation.FY2Tax1)
		f.marginalRateRelief = ptrVal(ctData.TaxCalculation.MarginalReliefForRingFenceTrades)
	}
	if ctData.ExtraFields != nil {
		f.corporationTax = ptrVal(ctData.ExtraFields.CorporationTax)
		f.taxChargeable = ptrVal(ctData.ExtraFields.CorporationTaxChargeable)
		f.netLiability = ptrVal(ctData.ExtraFields.NetCorporationTaxLiability)
		f.selfAssessment = ptrVal(ctData.ExtraFields.SelfAssessmentOfTaxPayable)
		f.totalReliefsAndDeductions = ptrVal(ctData.ExtraFields.TotalReliefsAndDeductionInTermsOfTax)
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

func marshalXML(msg GovTalkMessage) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func marshalBodyXML(msg *GovTalkBody) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeWithIRmark(msg GovTalkMessage) ([]byte, error) {
	// 1. Wrap the Body to temporarily inject ALL root namespaces.
	// This perfectly mimics W3C C14N inheritance for the standalone hash.
	hashPayload := struct {
		XMLName  xml.Name `xml:"Body"`
		Xmlns    string   `xml:"xmlns,attr"`
		XmlnsXsi string   `xml:"xmlns:xsi,attr"` // Added xsi namespace
		GovTalkBody
	}{
		Xmlns:       "http://www.govtalk.gov.uk/CM/envelope",
		XmlnsXsi:    "http://www.w3.org/2001/XMLSchema-instance", // Added xsi URI
		GovTalkBody: *msg.Body,
	}

	var rawBuf bytes.Buffer
	// No xml.Header needed here; C14N strips it out anyway.
	if err := xml.NewEncoder(&rawBuf).Encode(hashPayload); err != nil {
		return nil, fmt.Errorf("failed to marshal initial XML: %w", err)
	}

	// 2. Generate the IRmark over the standalone <Body>
	irMark, err := crypto.ProcessXMLForIRmark(rawBuf.Bytes())
	if err != nil {
		return nil, err
	}

	// 3. Inject the calculated hash back into the main struct
	msg.Body.IRenvelope.IRheader.IRmark = &IRMark{
		Type:  "generic",
		Value: irMark,
	}

	// 4. Marshal the final full XML for HMRC submission
	var finalBuf bytes.Buffer
	finalBuf.WriteString(xml.Header) // Required for the final HMRC transmission
	if err := xml.NewEncoder(&finalBuf).Encode(msg); err != nil {
		return nil, err
	}

	return finalBuf.Bytes(), nil
}
