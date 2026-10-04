package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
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
	XMLName   xml.Name            `xml:"IRenvelope"`
	Xmlns     string              `xml:"xmlns,attr"`
	IRheader  IRheader            `xml:"IRheader"`
	TaxReturn CompanyTaxReturnXML `xml:"CompanyTaxReturn"`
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

// Custom XML formatting types
type HMRCDecimal float64

func (d HMRCDecimal) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	val := fmt.Sprintf("%.2f", float64(d))
	return e.EncodeElement(val, start)
}

// HMRCWholePound renders a CT600 whole-pound box.
//
// The schema types these boxes as CTwholePoundStructure, which restricts
// CT_IRnonNegativeWholeUnitsMonetaryType. That type adds the pattern `.*\.00`
// on top of a decimal pattern of `-?(([1-9][0-9]*)|0)\.[0-9]{2}`, so pence are
// rejected outright and thousands separators (commas) never match. The only
// accepted form is a whole number of pounds with ".00" appended.
//
// Pence are truncated rather than rounded so this serialisation agrees with
// the printed CT600 form, which renders whole-pound boxes through
// renderCurrencyBoxes → splitNumericParts and drops the pence outright. A
// value of 15158.59 must appear as 15158.00 both in the document the
// declarant signs and in the XML submitted alongside it.
type HMRCWholePound float64

func (w HMRCWholePound) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	val := fmt.Sprintf("%.2f", math.Trunc(float64(w)))
	return e.EncodeElement(val, start)
}

func yesOrNil(b *bool) *string {
	if b != nil && *b {
		s := "yes"
		return &s
	}
	return nil
}

func numOrNil(f *float64) *HMRCDecimal {
	if f != nil && *f != 0 {
		d := HMRCDecimal(*f)
		return &d
	}
	return nil
}

func wholeOrNil(f *float64) *HMRCWholePound {
	if f != nil && *f != 0 {
		w := HMRCWholePound(*f)
		return &w
	}
	return nil
}

// XSD Schema structures matching CT-2014-v1-994.xsd sequence inside <CompanyTaxReturn>

type CompanyTaxReturnXML struct {
	XMLName            xml.Name                     `xml:"CompanyTaxReturn"`
	ReturnType         string                       `xml:"ReturnType,attr"`
	CompanyInfo        *CompanyInformationXML       `xml:"CompanyInformation"`
	ReturnInfo         *ReturnInfoSummaryXML        `xml:"ReturnInfoSummary"`
	Turnover           *TurnoverXML                 `xml:"Turnover,omitempty"`
	TaxCalc            *CompanyTaxCalculationXML    `xml:"CompanyTaxCalculation"`
	EnergyLevy         *EnergyProfitsLevyXML        `xml:"EnergyProfitsLevy,omitempty"`
	TaxOutstanding     *TaxOutstandingOrOverpaidXML `xml:"CalculationOfTaxOutstandingOrOverpaid"`
	TaxRecon           *TaxReconciliationXML        `xml:"TaxReconciliation,omitempty"`
	Indicators         *IndicatorsAndInfoXML        `xml:"IndicatorsAndInformation,omitempty"`
	EnhancedExp        *EnhancedExpenditureXML      `xml:"EnhancedExpenditure,omitempty"`
	LandRemediationExp *HMRCWholePound              `xml:"LandRemediationEnhancedExpenditure,omitempty"`
	Allowances         *AllowancesAndChargesXML     `xml:"AllowancesAndCharges,omitempty"`
	NotIncluded        *NotIncludedXML              `xml:"NotIncluded,omitempty"`
	QualifyingExp      *QualifyingExpenditureXML    `xml:"QualifyingExpenditure,omitempty"`
	Losses             *LossesDeficitsXML           `xml:"LossesDeficitsAndExcess,omitempty"`
	NIInfo             *NorthernIrelandInfoXML      `xml:"NorthernIrelandInformation,omitempty"`
	Overpayments       *OverpaymentsRepaymentsXML   `xml:"OverpaymentsAndRepayments,omitempty"`
	Declaration        DeclarationXML               `xml:"Declaration"`
	AttachedFiles      *AttachedFiles               `xml:"AttachedFiles,omitempty"`
}

type PeriodCoveredXML struct {
	From string `xml:"From,omitempty"`
	To   string `xml:"To,omitempty"`
}

type NorthernIrelandInfoXML struct {
	NItradingActivity    *string         `xml:"NItradingActivity,omitempty"`
	SME                  *string         `xml:"SME,omitempty"`
	NIemployer           *string         `xml:"NIemployer,omitempty"`
	SpecialCircumstances *string         `xml:"SpecialCircumstances,omitempty"`
	NIagainstUK          *HMRCWholePound `xml:"NIagainstUK,omitempty"`
	NIagainstNI          *HMRCWholePound `xml:"NIagainstNI,omitempty"`
	UKagainstNI          *HMRCWholePound `xml:"UKagainstNI,omitempty"`
}

type CompanyInformationXML struct {
	CompanyName        string                  `xml:"CompanyName"`
	RegistrationNumber string                  `xml:"RegistrationNumber"`
	Reference          string                  `xml:"Reference"`
	CompanyType        int                     `xml:"CompanyType"`
	NorthernIreland    *NorthernIrelandInfoXML `xml:"NorthernIreland,omitempty"`
	PeriodCovered      PeriodCoveredXML        `xml:"PeriodCovered"`
}

type TransferPricingXML struct {
	Adjustment *string `xml:"Adjustment,omitempty"`
	SME        *string `xml:"SME,omitempty"`
}

type SupplementaryPagesXML struct {
	CT600A *string `xml:"CT600A,omitempty"`
	CT600B *string `xml:"CT600B,omitempty"`
	CT600C *string `xml:"CT600C,omitempty"`
	CT600D *string `xml:"CT600D,omitempty"`
	CT600E *string `xml:"CT600E,omitempty"`
	CT600F *string `xml:"CT600F,omitempty"`
	CT600G *string `xml:"CT600G,omitempty"`
	CT600H *string `xml:"CT600H,omitempty"`
	CT600I *string `xml:"CT600I,omitempty"`
	CT600J *string `xml:"CT600J,omitempty"`
	CT600K *string `xml:"CT600K,omitempty"`
	CT600L *string `xml:"CT600L,omitempty"`
	CT600M *string `xml:"CT600M,omitempty"`
	CT600N *string `xml:"CT600N,omitempty"`
	CT600P *string `xml:"CT600P,omitempty"`
}

type AccountsInfoXML struct {
	ThisPeriodAccounts string  `xml:"ThisPeriodAccounts,omitempty"`
	DifferentPeriod    *string `xml:"DifferentPeriod,omitempty"`
	NoAccountsReason   string  `xml:"NoAccountsReason,omitempty"`
}

type ComputationsInfoXML struct {
	ThisPeriodComputations string  `xml:"ThisPeriodComputations,omitempty"`
	DifferentPeriod        *string `xml:"DifferentPeriod,omitempty"`
	NoComputationsReason   string  `xml:"NoComputationsReason,omitempty"`
}

type ReturnInfoSummaryXML struct {
	ThisPeriod                *string                `xml:"ThisPeriod,omitempty"`
	EarlierPeriod             *string                `xml:"EarlierPeriod,omitempty"`
	MultipleReturns           *string                `xml:"MultipleReturns,omitempty"`
	ProvisionalFigures        *string                `xml:"ProvisionalFigures,omitempty"`
	PartOfNonSmallGroup       *string                `xml:"PartOfNonSmallGroup,omitempty"`
	RegisteredAvoidanceScheme *string                `xml:"RegisteredAvoidanceScheme,omitempty"`
	TransferPricing           *TransferPricingXML    `xml:"TransferPricing,omitempty"`
	Accounts                  AccountsInfoXML        `xml:"Accounts"`
	Computations              ComputationsInfoXML    `xml:"Computations"`
	SupplementaryPages        *SupplementaryPagesXML `xml:"SupplementaryPages,omitempty"`
}

type TurnoverXML struct {
	Total                  HMRCWholePound `xml:"Total"`
	OtherFinancialConcerns *string        `xml:"OtherFinancialConcerns,omitempty"`
}

type TradingIncomeXML struct {
	Profits              HMRCWholePound  `xml:"Profits"`
	LossesBroughtForward *HMRCWholePound `xml:"LossesBroughtForward,omitempty"`
	NetProfits           HMRCWholePound  `xml:"NetProfits"`
}

type IncomeXML struct {
	Trading                                 TradingIncomeXML `xml:"Trading"`
	NonTradingLoanProfitsAndGains           *HMRCWholePound  `xml:"NonTradingLoanProfitsAndGains,omitempty"`
	IncomeStatedNet                         *string          `xml:"IncomeStatedNet,omitempty"`
	NonLoanAnnuitiesAnnualPaymentsDiscounts *HMRCWholePound  `xml:"NonLoanAnnuitiesAnnualPaymentsDiscounts,omitempty"`
	NonUKdividends                          *HMRCWholePound  `xml:"NonUKdividends,omitempty"`
	DeductedIncome                          *HMRCWholePound  `xml:"DeductedIncome,omitempty"`
	PropertyBusinessIncome                  *HMRCWholePound  `xml:"PropertyBusinessIncome,omitempty"`
	NonTradingGainsIntangibles              *HMRCWholePound  `xml:"NonTradingGainsIntangibles,omitempty"`
	TonnageTaxProfits                       *HMRCWholePound  `xml:"TonnageTaxProfits,omitempty"`
	OtherIncome                             *HMRCWholePound  `xml:"OtherIncome,omitempty"`
}

type ChargeableGainsXML struct {
	GrossGains         *HMRCWholePound `xml:"GrossGains,omitempty"`
	AllowableLosses    *HMRCWholePound `xml:"AllowableLosses,omitempty"`
	NetChargeableGains *HMRCWholePound `xml:"NetChargeableGains,omitempty"`
}

type DeductionsAndReliefsXML struct {
	UnquotedShares                 *HMRCWholePound `xml:"UnquotedShares,omitempty"`
	ManagementExpenses             *HMRCWholePound `xml:"ManagementExpenses,omitempty"`
	UKpropertyBusinessLosses       *HMRCWholePound `xml:"UKpropertyBusinessLosses,omitempty"`
	CapitalAllowances              *HMRCWholePound `xml:"CapitalAllowances,omitempty"`
	NonTradeDeficits               *HMRCWholePound `xml:"NonTradeDeficits,omitempty"`
	CarriedForwardNonTradeDeficits *HMRCWholePound `xml:"CarriedForwardNonTradeDeficits,omitempty"`
	NonTradingLossIntangibles      *HMRCWholePound `xml:"NonTradingLossIntangibles,omitempty"`
	TradingLosses                  *HMRCWholePound `xml:"TradingLosses,omitempty"`
	TradingLossesCarriedBack       *string         `xml:"TradingLossesCarriedBack,omitempty"`
	TradingLossesCarriedForward    *HMRCWholePound `xml:"TradingLossesCarriedForward,omitempty"`
	NonTradeCapitalAllowances      *HMRCWholePound `xml:"NonTradeCapitalAllowances,omitempty"`
	Total                          *HMRCWholePound `xml:"Total,omitempty"`
}

type ChargesAndReliefsXML struct {
	ProfitsBeforeDonationsAndGroupRelief HMRCWholePound  `xml:"ProfitsBeforeDonationsAndGroupRelief"`
	QualifyingDonations                  *HMRCWholePound `xml:"QualifyingDonations,omitempty"`
	GroupRelief                          *HMRCWholePound `xml:"GroupRelief,omitempty"`
	GroupReliefForCarriedForwardLosses   *HMRCWholePound `xml:"GroupReliefForCarriedForwardLosses,omitempty"`
}

type FinancialYearDetailsXML struct {
	Profit  HMRCWholePound `xml:"Profit"`
	TaxRate HMRCDecimal    `xml:"TaxRate"`
	Tax     HMRCDecimal    `xml:"Tax"`
}

type FinancialYearXML struct {
	Year    string                  `xml:"Year"`
	Details FinancialYearDetailsXML `xml:"Details"`
}

type AssociatedCompaniesXML struct {
	ThisPeriod                        *int                               `xml:"ThisPeriod,omitempty"`
	AssociatedCompaniesFinancialYears *AssociatedCompaniesFinancialYears `xml:"AssociatedCompaniesFinancialYears,omitempty"`
	StartingOrSmallCompaniesRate      *string                            `xml:"StartingOrSmallCompaniesRate,omitempty"`
}

type AssociatedCompaniesFinancialYears struct {
	FirstYear  int `xml:"FirstYear"`
	SecondYear int `xml:"SecondYear"`
}

type CorporationTaxChargeableXML struct {
	AssociatedCompanies *AssociatedCompaniesXML `xml:"AssociatedCompanies,omitempty"`
	FinancialYearOne    FinancialYearXML        `xml:"FinancialYearOne"`
	FinancialYearTwo    *FinancialYearXML       `xml:"FinancialYearTwo,omitempty"`
}

type DoubleTaxationXML struct {
	DoubleTaxationRelief *HMRCDecimal `xml:"DoubleTaxationRelief,omitempty"`
	UnderlyingRate       *string      `xml:"UnderlyingRate,omitempty"`
	AmountCarriedBack    *string      `xml:"AmountCarriedBack,omitempty"`
}

type TaxReliefsAndDeductionsXML struct {
	CommunityInvestmentRelief *HMRCDecimal       `xml:"CommunityInvestmentRelief,omitempty"`
	DoubleTaxation            *DoubleTaxationXML `xml:"DoubleTaxation,omitempty"`
	AdvancedCorporationTax    *HMRCDecimal       `xml:"AdvancedCorporationTax,omitempty"`
	TotalReliefsAndDeductions *HMRCDecimal       `xml:"TotalReliefsAndDeductions,omitempty"`
}

type CJRSXML struct {
	CJRSreceived                   *HMRCDecimal `xml:"CJRSreceived,omitempty"`
	CJRSdue                        *HMRCDecimal `xml:"CJRSdue,omitempty"`
	CJRSoverpaymentAlreadyAssessed *HMRCDecimal `xml:"CJRSoverpaymentAlreadyAssessed,omitempty"`
	JobRetentionBonusOverpayment   *HMRCDecimal `xml:"JobRetentionBonusOverpayment,omitempty"`
}

type CompanyTaxCalculationXML struct {
	Income                           IncomeXML                   `xml:"Income"`
	ChargeableGains                  *ChargeableGainsXML         `xml:"ChargeableGains,omitempty"`
	LossesBroughtForward             *HMRCWholePound             `xml:"LossesBroughtForward,omitempty"`
	NonTradeDeficitsOnLoans          *HMRCWholePound             `xml:"NonTradeDeficitsOnLoans,omitempty"`
	ProfitsBeforeOtherDeductions     HMRCWholePound              `xml:"ProfitsBeforeOtherDeductions"`
	DeductionsAndReliefs             *DeductionsAndReliefsXML    `xml:"DeductionsAndReliefs,omitempty"`
	ChargesAndReliefs                ChargesAndReliefsXML        `xml:"ChargesAndReliefs"`
	ChargeableProfits                HMRCWholePound              `xml:"ChargeableProfits"`
	RingFenceProfitsIncluded         *HMRCWholePound             `xml:"RingFenceProfitsIncluded,omitempty"`
	NorthernIrelandProfitsIncluded   *HMRCWholePound             `xml:"NorthernIrelandProfitsIncluded,omitempty"`
	CorporationTaxChargeable         CorporationTaxChargeableXML `xml:"CorporationTaxChargeable"`
	CorporationTax                   *HMRCDecimal                `xml:"CorporationTax,omitempty"`
	MarginalReliefForRingFenceTrades *HMRCDecimal                `xml:"MarginalReliefForRingFenceTrades,omitempty"`
	NetCorporationTaxChargeable      HMRCDecimal                 `xml:"NetCorporationTaxChargeable"`
	TaxReliefsAndDeductions          *TaxReliefsAndDeductionsXML `xml:"TaxReliefsAndDeductions,omitempty"`
	CJRS                             *CJRSXML                    `xml:"CJRS,omitempty"`
}

type EnergyProfitsLevyXML struct {
	EOGPLamounts *HMRCWholePound `xml:"EOGPLamounts,omitempty"`
	EGLamounts   *HMRCWholePound `xml:"EGLamounts,omitempty"`
}

type IncomeTaxXML struct {
	DeductedIncomeTax *HMRCDecimal `xml:"DeductedIncomeTax,omitempty"`
	TaxRepayable      *HMRCDecimal `xml:"TaxRepayable,omitempty"`
}

type TaxOutstandingOrOverpaidXML struct {
	NetCorporationTaxLiability        HMRCDecimal   `xml:"NetCorporationTaxLiability"`
	LoansToParticipators              *HMRCDecimal  `xml:"LoansToParticipators,omitempty"`
	CT600AreliefDue                   *string       `xml:"CT600AreliefDue,omitempty"`
	CFCtaxPayable                     *HMRCDecimal  `xml:"CFCtaxPayable,omitempty"`
	BankLevyPayable                   *HMRCDecimal  `xml:"BankLevyPayable,omitempty"`
	BankSurchargePayable              *HMRCDecimal  `xml:"BankSurchargePayable,omitempty"`
	RPDTpayable                       *HMRCDecimal  `xml:"RPDTpayable,omitempty"`
	CFCandBankLevyTotal               *HMRCDecimal  `xml:"CFCandBankLevyTotal,omitempty"`
	EOGPLpayable                      *HMRCDecimal  `xml:"EOGPLpayable,omitempty"`
	EGLpayable                        *HMRCDecimal  `xml:"EGLpayable,omitempty"`
	SupplementaryCharge               *HMRCDecimal  `xml:"SupplementaryCharge,omitempty"`
	TaxChargeable                     HMRCDecimal   `xml:"TaxChargeable"`
	IncomeTax                         *IncomeTaxXML `xml:"IncomeTax,omitempty"`
	TaxPayable                        HMRCDecimal   `xml:"TaxPayable"`
	CJRSoverpaymentsNowDue            *HMRCDecimal  `xml:"CJRSoverpaymentsNowDue,omitempty"`
	RestitutionTax                    *HMRCDecimal  `xml:"RestitutionTax,omitempty"`
	TaxPayableIncludingRestitutionTax *HMRCDecimal  `xml:"TaxPayableIncludingRestitutionTax,omitempty"`
}

type TaxOutstandingOrOverpaidSubXML struct {
	TaxOutstanding *HMRCDecimal `xml:"TaxOutstanding,omitempty"`
	TaxOverpaid    *HMRCDecimal `xml:"TaxOverpaid,omitempty"`
}

type TaxReconciliationXML struct {
	ResearchAndDevelopmentCredit                                *HMRCDecimal                    `xml:"ResearchAndDevelopmentCredit,omitempty"`
	CreativeCredit                                              *HMRCDecimal                    `xml:"CreativeCredit,omitempty"`
	AVECandVGEC                                                 *HMRCDecimal                    `xml:"AVECandVGEC,omitempty"`
	ResearchAndDevelopmentVaccineOrCreativeTaxCredit            *HMRCDecimal                    `xml:"ResearchAndDevelopmentVaccineOrCreativeTaxCredit,omitempty"`
	LandRemediationCredit                                       *HMRCDecimal                    `xml:"LandRemediationCredit,omitempty"`
	LifeAssuranceCompanyCredit                                  *HMRCDecimal                    `xml:"LifeAssuranceCompanyCredit,omitempty"`
	LandOrLifeCredit                                            *HMRCDecimal                    `xml:"LandOrLifeCredit,omitempty"`
	CapitalAllowancesFirstYearCredit                            *HMRCDecimal                    `xml:"CapitalAllowancesFirstYearCredit,omitempty"`
	SurplusResearchAndDevelopmentCreditsOrCreativeCreditPayable *HMRCDecimal                    `xml:"SurplusResearchAndDevelopmentCreditsOrCreativeCreditPayable,omitempty"`
	LandOrLifeCreditPayable                                     *HMRCDecimal                    `xml:"LandOrLifeCreditPayable,omitempty"`
	CapitalAllowancesFirstYearCreditPayable                     *HMRCDecimal                    `xml:"CapitalAllowancesFirstYearCreditPayable,omitempty"`
	ExporterInformation                                         *ExporterInformationXML         `xml:"ExporterInformation,omitempty"`
	RingFenceCorpTaxIncluded                                    *HMRCDecimal                    `xml:"RingFenceCorpTaxIncluded,omitempty"`
	NIcorporationTaxIncluded                                    *HMRCDecimal                    `xml:"NIcorporationTaxIncluded,omitempty"`
	RingFenceSupplementaryChargeIncluded                        *HMRCDecimal                    `xml:"RingFenceSupplementaryChargeIncluded,omitempty"`
	TaxAlreadyPaid                                              *HMRCDecimal                    `xml:"TaxAlreadyPaid,omitempty"`
	TaxOutstandingOrOverpaid                                    *TaxOutstandingOrOverpaidSubXML `xml:"TaxOutstandingOrOverpaid,omitempty"`
	RefundsSurrendered                                          *HMRCDecimal                    `xml:"RefundsSurrendered,omitempty"`
	AVECVGECsurrenderedToThisCompany                            *HMRCDecimal                    `xml:"AVECVGECsurrenderedToThisCompany,omitempty"`
	RandDExpenditureCreditsSurrendered                          *HMRCDecimal                    `xml:"RandDExpenditureCreditsSurrendered,omitempty"`
}

type ExporterInformationXML struct {
	GoodsExported                   *string `xml:"GoodsExported,omitempty"`
	ServicesExported                *string `xml:"ServicesExported,omitempty"`
	NeitherGoodsNorServicesExported *string `xml:"NeitherGoodsNorServicesExported,omitempty"`
}

type IndicatorsAndInfoXML struct {
	FrankedInvestmentIncome  *HMRCWholePound `xml:"FrankedInvestmentIncome,omitempty"`
	NumberOf51groupCompanies *int            `xml:"NumberOf51groupCompanies,omitempty"`
	InstalmentPayments       *string         `xml:"InstalmentPayments,omitempty"`
	VeryLargeQIPs            *string         `xml:"VeryLargeQIPs,omitempty"`
	GroupPayment             *string         `xml:"GroupPayment,omitempty"`
	IntangibleAssets         *string         `xml:"IntangibleAssets,omitempty"`
	CrossBorderRoyalty       *string         `xml:"CrossBorderRoyalty,omitempty"`
	EatOutToHelpOutScheme    *HMRCWholePound `xml:"EatOutToHelpOutScheme,omitempty"`
}

type EnhancedExpenditureXML struct {
	SMEclaim                            *string         `xml:"SMEclaim,omitempty"`
	RAndDIntensiveSMEclaim              *string         `xml:"RAndDIntensiveSMEclaim,omitempty"`
	LargeCompanyClaim                   *string         `xml:"LargeCompanyClaim,omitempty"`
	RAndDClaimNotificationForm          *string         `xml:"RAndDClaimNotificationForm,omitempty"`
	AdditionalRAndDForm                 *string         `xml:"AdditionalRAndDForm,omitempty"`
	AdditionalCreativesForm             *string         `xml:"AdditionalCreativesForm,omitempty"`
	RAndDExpenditureSME                 *HMRCWholePound `xml:"RAndDExpenditureSME,omitempty"`
	RandDEnhancedExpenditure            *HMRCWholePound `xml:"RandDEnhancedExpenditure,omitempty"`
	CreativesCoreExpenditure            *HMRCWholePound `xml:"CreativesCoreExpenditure,omitempty"`
	CreativeEnhancedExpenditure         *HMRCWholePound `xml:"CreativeEnhancedExpenditure,omitempty"`
	RandDAndCreativeEnhancedExpenditure *HMRCWholePound `xml:"RandDAndCreativeEnhancedExpenditure,omitempty"`
	SMEclaimAsLargeCompany              *HMRCWholePound `xml:"SMEclaimAsLargeCompany,omitempty"`
	VaccineResearch                     *HMRCWholePound `xml:"VaccineResearch,omitempty"`
}

type ChargeAndAllowanceXML struct {
	BalancingCharges  *HMRCWholePound `xml:"BalancingCharges,omitempty"`
	CapitalAllowances *HMRCWholePound `xml:"CapitalAllowances,omitempty"`
}

type AllowancesAndChargesXML struct {
	FullExpensing                           *ChargeAndAllowanceXML `xml:"FullExpensing,omitempty"`
	AIACapitalAllowancesInc                 *HMRCWholePound        `xml:"AIACapitalAllowancesInc,omitempty"`
	MachineryAndPlantSuperDeduction         *ChargeAndAllowanceXML `xml:"MachineryAndPlantSuperDeduction,omitempty"`
	MachineryAndPlantSpecialRateAllowance   *ChargeAndAllowanceXML `xml:"MachineryAndPlantSpecialRateAllowance,omitempty"`
	MachineryAndPlantSpecialRatePool        *ChargeAndAllowanceXML `xml:"MachineryAndPlantSpecialRatePool,omitempty"`
	MachineryAndPlantMainPool               *ChargeAndAllowanceXML `xml:"MachineryAndPlantMainPool,omitempty"`
	StructuresAndBuildingsCapitalAllowances *HMRCWholePound        `xml:"StructuresAndBuildingsCapitalAllowances,omitempty"`
	ElectricChargePoints                    *ChargeAndAllowanceXML `xml:"ElectricChargePoints,omitempty"`
	BusinessPremisesRenovationIncluded      *ChargeAndAllowanceXML `xml:"BusinessPremisesRenovationIncluded,omitempty"`
	EnterpriseZones                         *ChargeAndAllowanceXML `xml:"EnterpriseZones,omitempty"`
	ZeroEmissionsGoodsVehicles              *ChargeAndAllowanceXML `xml:"ZeroEmissionsGoodsVehicles,omitempty"`
	ZeroEmissionsCars                       *ChargeAndAllowanceXML `xml:"ZeroEmissionsCars,omitempty"`
	Others                                  *ChargeAndAllowanceXML `xml:"Others,omitempty"`
}

type NotIncludedXML struct {
	FullExpensing                           *ChargeAndAllowanceXML `xml:"FullExpensing,omitempty"`
	AIACapitalAllowancesNotInc              *HMRCWholePound        `xml:"AIACapitalAllowancesNotInc,omitempty"`
	StructuresAndBuildingsCapitalAllowances *HMRCWholePound        `xml:"StructuresAndBuildingsCapitalAllowances,omitempty"`
	ElectricChargePoints                    *ChargeAndAllowanceXML `xml:"ElectricChargePoints,omitempty"`
	BusinessPremisesRenovationNotIncluded   *ChargeAndAllowanceXML `xml:"BusinessPremisesRenovationNotIncluded,omitempty"`
	MachineryAndPlantSuperDeduction         *ChargeAndAllowanceXML `xml:"MachineryAndPlantSuperDeduction,omitempty"`
	MachineryAndPlantSpecialRateAllowance   *ChargeAndAllowanceXML `xml:"MachineryAndPlantSpecialRateAllowance,omitempty"`
	EnterpriseZones                         *ChargeAndAllowanceXML `xml:"EnterpriseZones,omitempty"`
	ZeroEmissionsGoodsVehicles              *ChargeAndAllowanceXML `xml:"ZeroEmissionsGoodsVehicles,omitempty"`
	ZeroEmissionsCars                       *ChargeAndAllowanceXML `xml:"ZeroEmissionsCars,omitempty"`
	OtherAllowancesAndCharges               *ChargeAndAllowanceXML `xml:"OtherAllowancesAndCharges,omitempty"`
}

type QualifyingExpenditureXML struct {
	MachineryAndPlantExpenditure                       *HMRCWholePound `xml:"MachineryAndPlantExpenditure,omitempty"`
	DesignatedEnvironmentallyFriendlyMachineryAndPlant *HMRCWholePound `xml:"DesignatedEnvironmentallyFriendlyMachineryAndPlant,omitempty"`
	MachineryAndPlantLongLife                          *HMRCWholePound `xml:"MachineryAndPlantLongLife,omitempty"`
	StructuresAndBuildings                             *HMRCWholePound `xml:"StructuresAndBuildings,omitempty"`
	MachineryAndPlantSuperDeduction                    *HMRCWholePound `xml:"MachineryAndPlantSuperDeduction,omitempty"`
	MachineryAndPlantSpecialRateAllowance              *HMRCWholePound `xml:"MachineryAndPlantSpecialRateAllowance,omitempty"`
	OtherMachineryAndPlant                             *HMRCWholePound `xml:"OtherMachineryAndPlant,omitempty"`
}

type ArisingAndMaximumXML struct {
	Arising          *HMRCWholePound `xml:"Arising,omitempty"`
	SurrenderMaximum *HMRCWholePound `xml:"SurrenderMaximum,omitempty"`
}

type LossesDeficitsXML struct {
	AmountArising struct {
		LossesOfTradesUK               *ArisingAndMaximumXML `xml:"LossesOfTradesUK,omitempty"`
		LossesOfTradesOutsideUK        *HMRCWholePound       `xml:"LossesOfTradesOutsideUK,omitempty"`
		Loans                          *ArisingAndMaximumXML `xml:"Loans,omitempty"`
		UKpropertyBusinessLosses       *ArisingAndMaximumXML `xml:"UKpropertyBusinessLosses,omitempty"`
		OverseasPropertyBusinessLosses *HMRCWholePound       `xml:"OverseasPropertyBusinessLosses,omitempty"`
		MiscLosses                     *HMRCWholePound       `xml:"MiscLosses,omitempty"`
		CapitalLosses                  *HMRCWholePound       `xml:"CapitalLosses,omitempty"`
		NonTradingLossesIntangibles    *ArisingAndMaximumXML `xml:"NonTradingLossesIntangibles,omitempty"`
	} `xml:"AmountArising"`
	ExcessAmounts struct {
		NonTradeCapital     *HMRCWholePound       `xml:"NonTradeCapital,omitempty"`
		QualifyingDonations *HMRCWholePound       `xml:"QualifyingDonations,omitempty"`
		ManagementExpenses  *ArisingAndMaximumXML `xml:"ManagementExpenses,omitempty"`
	} `xml:"ExcessAmounts"`
}

type RepaymentsPeriodXML struct {
	CorporationTax                          *HMRCDecimal `xml:"CorporationTax,omitempty"`
	IncomeTax                               *HMRCDecimal `xml:"IncomeTax,omitempty"`
	RandDTaxCredit                          *HMRCDecimal `xml:"RandDTaxCredit,omitempty"`
	RandDExpenditureCredit                  *HMRCDecimal `xml:"RandDExpenditureCredit,omitempty"`
	CreativeCredit                          *HMRCDecimal `xml:"CreativeCredit,omitempty"`
	PayableAVECandVGEC                      *HMRCDecimal `xml:"PayableAVECandVGEC,omitempty"`
	LandRemediationCredit                   *HMRCDecimal `xml:"LandRemediationCredit,omitempty"`
	PayableCapitalAllowancesFirstYearCredit *HMRCDecimal `xml:"PayableCapitalAllowancesFirstYearCredit,omitempty"`
}

type JointNoticeXML struct {
	Attached   *string `xml:"Attached,omitempty"`
	WillFollow *string `xml:"WillFollow,omitempty"`
}

type SurrenderXML struct {
	Amount          *HMRCDecimal    `xml:"Amount,omitempty"`
	JointNotice     *JointNoticeXML `xml:"JointNotice,omitempty"`
	StopUntilNotice *HMRCDecimal    `xml:"StopUntilNotice,omitempty"`
}

// BankAccountDetailsXML is the repayment account (boxes 920 to 940). The
// schema's sequence makes BankName, SortCode, AccountNumber and AccountName
// mandatory; only BuildingSocReference is optional. SortCode and AccountNumber
// are fixed-width digit strings with no separators permitted.
type BankAccountDetailsXML struct {
	BankName             string `xml:"BankName"`
	SortCode             string `xml:"SortCode"`
	AccountNumber        string `xml:"AccountNumber"`
	AccountName          string `xml:"AccountName"`
	BuildingSocReference string `xml:"BuildingSocReference,omitempty"`
}

type AddressXML struct {
	Line     []string `xml:"Line"`
	PostCode string   `xml:"PostCode,omitempty"`
}

// PaymentToPersonXML is the repayment-to-a-nominated-person block (boxes 945
// to 965). The schema's sequence is exactly Recipient, Address and
// NomineeReference, all mandatory, and it declares no attributes — so there is
// nowhere for the box 945 authority status to go, and a partial block is
// invalid.
type PaymentToPersonXML struct {
	Recipient        string     `xml:"Recipient"`
	Address          AddressXML `xml:"Address"`
	NomineeReference string     `xml:"NomineeReference"`
}

type OverpaymentsRepaymentsXML struct {
	OwnRepaymentsLowerLimit                   *HMRCWholePound        `xml:"OwnRepaymentsLowerLimit,omitempty"`
	RepaymentsForThePeriodCoveredByThisReturn *RepaymentsPeriodXML   `xml:"RepaymentsForThePeriodCoveredByThisReturn,omitempty"`
	Surrender                                 *SurrenderXML          `xml:"Surrender,omitempty"`
	BankAccountDetails                        *BankAccountDetailsXML `xml:"BankAccountDetails,omitempty"`
	RAndDCreditWithCondition                  *string                `xml:"RAndDCreditWithCondition,omitempty"`
	PaymentToPerson                           *PaymentToPersonXML    `xml:"PaymentToPerson,omitempty"`
}

type DeclarationXML struct {
	AcceptDeclaration string `xml:"AcceptDeclaration"`
	Name              string `xml:"Name"`
	Status            string `xml:"Status"`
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

// BuildCompanyTaxReturnXML constructs the complete XML structure for CompanyTaxReturn matching HMRC schema.
func BuildCompanyTaxReturnXML(payload models.CT600Request, data *models.CT600Data) (*CompanyTaxReturnXML, error) {
	if data == nil {
		data = &models.CT600Data{}
	}
	data.Normalize()

	ret := &CompanyTaxReturnXML{
		ReturnType: "new",
		Declaration: DeclarationXML{
			AcceptDeclaration: "yes",
			Name:              "Company Director",
			Status:            "Director",
		},
	}

	if payload.Declarant != nil && payload.Declarant.Name != "" {
		ret.Declaration.Name = payload.Declarant.Name
	}
	if payload.Declarant != nil && payload.Declarant.Status != "" {
		ret.Declaration.Status = payload.Declarant.Status
	}

	// 1. CompanyInformation
	compType := 0
	if data.CompanyInfo != nil && data.CompanyInfo.TypeOfCompany != nil {
		if t, err := strconv.Atoi(*data.CompanyInfo.TypeOfCompany); err == nil {
			compType = t
		}
	}

	ciName := payload.CompanyNumber
	if data.CompanyInfo != nil && data.CompanyInfo.CompanyName != nil && *data.CompanyInfo.CompanyName != "" {
		ciName = *data.CompanyInfo.CompanyName
	}

	ci := &CompanyInformationXML{
		CompanyName:        ciName,
		RegistrationNumber: payload.CompanyNumber,
		Reference:          payload.UTR,
		CompanyType:        compType,
		PeriodCovered: PeriodCoveredXML{
			From: payload.Period.Start,
			To:   payload.Period.End,
		},
	}

	if data.ExtraFields != nil && (data.ExtraFields.NiTradingActivity != nil || data.ExtraFields.Sme != nil || data.ExtraFields.NiEmployer != nil || data.ExtraFields.SpecialCircumstances != nil) {
		ci.NorthernIreland = &NorthernIrelandInfoXML{
			NItradingActivity:    yesOrNil(data.ExtraFields.NiTradingActivity),
			SME:                  yesOrNil(data.ExtraFields.Sme),
			NIemployer:           yesOrNil(data.ExtraFields.NiEmployer),
			SpecialCircumstances: yesOrNil(data.ExtraFields.SpecialCircumstances),
		}
	}
	ret.CompanyInfo = ci

	// 2. ReturnInfoSummary
	ris := &ReturnInfoSummaryXML{
		ThisPeriod:                yesOrNil(data.AboutThisReturn.RepaymentsThisPeriod),
		MultipleReturns:           yesOrNil(data.AboutThisReturn.MakingMoreThanOneReturnNow),
		ProvisionalFigures:        yesOrNil(data.AboutThisReturn.EstimatedFigures),
		PartOfNonSmallGroup:       yesOrNil(data.AboutThisReturn.CompanyPartOfGroupNotSmall),
		RegisteredAvoidanceScheme: yesOrNil(data.AboutThisReturn.NoticeOfDisclosableAvoidanceSchemes),
	}

	if data.ExtraFields != nil {
		ris.EarlierPeriod = yesOrNil(data.ExtraFields.ClaimOrReliefAffectingAnEarlierPeriod)
	}

	if data.AboutThisReturn.CompensatingAdjustmentClaimed != nil || data.AboutThisReturn.CompanyQualifiesForSMEExemption != nil {
		ris.TransferPricing = &TransferPricingXML{
			Adjustment: yesOrNil(data.AboutThisReturn.CompensatingAdjustmentClaimed),
			SME:        yesOrNil(data.AboutThisReturn.CompanyQualifiesForSMEExemption),
		}
	}

	if data.AboutThisReturn.SupplementaryPages != nil {
		sp := data.AboutThisReturn.SupplementaryPages
		ris.SupplementaryPages = &SupplementaryPagesXML{
			CT600A: yesOrNil(sp.CT600A),
			CT600B: yesOrNil(sp.CT600B),
			CT600C: yesOrNil(sp.CT600C),
			CT600D: yesOrNil(sp.CT600D),
			CT600E: yesOrNil(sp.CT600E),
			CT600F: yesOrNil(sp.CT600F),
			CT600G: yesOrNil(sp.CT600G),
			CT600H: yesOrNil(sp.CT600H),
			CT600I: yesOrNil(sp.CT600I),
			CT600J: yesOrNil(sp.CT600J),
			CT600K: yesOrNil(sp.CT600K),
			CT600L: yesOrNil(sp.CT600L),
			CT600M: yesOrNil(sp.CT600M),
			CT600N: yesOrNil(sp.CT600N),
			CT600P: yesOrNil(sp.CT600P),
		}
	}

	ret.ReturnInfo = ris

	// 3. Turnover
	turnoverVal := extractTurnover(payload)
	if turnoverVal == 0 && data.ExtraFields != nil && data.ExtraFields.TotalTurnoverFromTrade != nil {
		turnoverVal = *data.ExtraFields.TotalTurnoverFromTrade
	}
	ret.Turnover = &TurnoverXML{
		Total: HMRCWholePound(turnoverVal),
	}
	if data.Income != nil && data.Income.BanksAndOtherFinancialConcerns != nil {
		ret.Turnover.OtherFinancialConcerns = yesOrNil(data.Income.BanksAndOtherFinancialConcerns)
	}

	// 4. Calculations. Every box is read from the single computed chain so the
	// printed form and this XML cannot disagree, and so HMRC's arithmetic
	// rules hold: [165] = [155] - [160], [300] = [235] - [295],
	// [315] = [300] - ([305] + [310] + [312]), [315] = sum([335], [385]).
	comp := models.ComputationsViewFor(payload.Financials, data)
	profits := comp.TotalProfitsChargeable // box 315, the tax base
	taxFigs := resolveTaxFigures(payload, data, profits)

	calc := &CompanyTaxCalculationXML{
		Income: IncomeXML{
			Trading: TradingIncomeXML{
				Profits:              HMRCWholePound(comp.NetTradingProfits),            // 155
				LossesBroughtForward: wholeOrNil(&comp.TradingLossesBroughtForward),     // 160
				NetProfits:           HMRCWholePound(comp.NetTradingProfitsAfterLosses), // 165
			},
			NonTradingLoanProfitsAndGains:           wholeOrNil(&comp.ProfitsFromNonTradingLoan), // 170
			IncomeStatedNet:                         yesOrNil(data.Income.NetOfCarryingBackDeficit),
			NonLoanAnnuitiesAnnualPaymentsDiscounts: wholeOrNil(data.Income.AnnualPaymentsNotOtherwiseCharged),
			NonUKdividends:                          wholeOrNil(data.Income.NonExemptDividendsFromNonUKResident),
			DeductedIncome:                          wholeOrNil(data.Income.IncomeTaxDeducted),
			PropertyBusinessIncome:                  wholeOrNil(data.ExtraFields.IncomeFromAPropertyBusiness),
			NonTradingGainsIntangibles:              wholeOrNil(data.Income.NonTradingGainsOnIntangibleFixedAssets),
			TonnageTaxProfits:                       wholeOrNil(data.Income.TonnageTaxProfits),
			OtherIncome:                             wholeOrNil(data.Income.IncomeNotUnderAnyOtherHeading),
		},
		ProfitsBeforeOtherDeductions: HMRCWholePound(comp.ProfitsBeforeOtherDeductions), // 235
		ChargesAndReliefs: ChargesAndReliefsXML{
			ProfitsBeforeDonationsAndGroupRelief: HMRCWholePound(comp.ProfitsBeforeQualifyingDonationsAndGroupRelief), // 300
			QualifyingDonations:                  wholeOrNil(data.DeductionsAndReliefs.QualifyingDonations),
			GroupRelief:                          wholeOrNil(data.DeductionsAndReliefs.GroupRelief),
			GroupReliefForCarriedForwardLosses:   wholeOrNil(data.DeductionsAndReliefs.GroupReliefForCarriedForwardLosses),
		},
		ChargeableProfits:           HMRCWholePound(profits),
		CorporationTax:              numOrNil(&taxFigs.corporationTax),
		NetCorporationTaxChargeable: HMRCDecimal(taxFigs.taxChargeable),
	}

	if data.ChargeableGains != nil && (data.ChargeableGains.GrossChargeableGains != nil || data.ChargeableGains.AllowableLossesIncludingBroughtForward != nil) {
		calc.ChargeableGains = &ChargeableGainsXML{
			GrossGains:         wholeOrNil(data.ChargeableGains.GrossChargeableGains),
			AllowableLosses:    wholeOrNil(data.ChargeableGains.AllowableLossesIncludingBroughtForward),
			NetChargeableGains: wholeOrNil(&comp.NetChargeableGains), // 220 = 210 - 215
		}
	}

	if data.DeductionsAndReliefs != nil {
		calc.LossesBroughtForward = wholeOrNil(data.DeductionsAndReliefs.LossesBroughtForwardAgainstInvestmentIncome)
		calc.NonTradeDeficitsOnLoans = wholeOrNil(data.DeductionsAndReliefs.NonTradeDeficitsBroughtForward)

		d := data.DeductionsAndReliefs
		calc.DeductionsAndReliefs = &DeductionsAndReliefsXML{
			UnquotedShares:                 wholeOrNil(d.LossesOnUnquotedShares),
			ManagementExpenses:             wholeOrNil(d.ManagementExpenses),
			UKpropertyBusinessLosses:       wholeOrNil(data.ExtraFields.UkPropertyBusinessLossesForThisOrPreviousAccountingPeriod),
			CapitalAllowances:              wholeOrNil(d.CapitalAllowancesForManagement),
			NonTradeDeficits:               wholeOrNil(d.NonTradeDeficitsForThisPeriod),
			CarriedForwardNonTradeDeficits: wholeOrNil(d.CarriedForwardNonTradeDeficits),
			NonTradingLossIntangibles:      wholeOrNil(d.NonTradingLossesOnIntangibleFixedAssets),
			TradingLosses:                  wholeOrNil(d.TradingLossesOfThisOrLaterPeriod),
			TradingLossesCarriedBack:       yesOrNil(d.AmountsCarriedBackFromLaterPeriodsIncluded),
			TradingLossesCarriedForward:    wholeOrNil(d.TradingLossesCarriedForward),
			NonTradeCapitalAllowances:      wholeOrNil(d.NonTradeCapitalAllowances),
			Total:                          wholeOrNil(&comp.TotalOfDeductionsAndReliefs), // 295
		}
	}

	if data.TaxCalculation != nil {
		calc.RingFenceProfitsIncluded = wholeOrNil(nil)
		calc.NorthernIrelandProfitsIncluded = wholeOrNil(nil)
	}

	if taxFigs.fy1Year != "" {
		calc.CorporationTaxChargeable.FinancialYearOne = FinancialYearXML{
			Year: taxFigs.fy1Year,
			Details: FinancialYearDetailsXML{
				Profit:  HMRCWholePound(taxFigs.fy1Profit),
				TaxRate: HMRCDecimal(taxFigs.fy1Rate * 100),
				Tax:     HMRCDecimal(taxFigs.fy1Tax),
			},
		}
	}

	if taxFigs.fy2Year != "" {
		calc.CorporationTaxChargeable.FinancialYearTwo = &FinancialYearXML{
			Year: taxFigs.fy2Year,
			Details: FinancialYearDetailsXML{
				Profit:  HMRCWholePound(taxFigs.fy2Profit),
				TaxRate: HMRCDecimal(taxFigs.fy2Rate * 100),
				Tax:     HMRCDecimal(taxFigs.fy2Tax),
			},
		}
	}

	// HMRC's rules require box 329 ("charging at small profits rate or
	// marginal relief") in two situations, and a single condition covers both:
	//
	//   F034.4/F041.4  a company of type 0 may only use the small profits
	//                  rate in the computational when box 329 is present;
	//   F047.0         box 435 (marginal relief) may only be completed when
	//                  box 329 is present, for periods ending after
	//                  31 March 2023.
	//
	// So the flag follows the rate applied *or* the claiming of marginal
	// relief; a company charged at the main rate that claims marginal relief
	// still needs it, and the gateway rejects the return with 9417 without it.
	assoc := &AssociatedCompaniesXML{}
	if taxFigs.usesSmallCompaniesRate() || taxFigs.marginalRateRelief > 0 {
		b := true
		assoc.StartingOrSmallCompaniesRate = yesOrNil(&b)
	}
	if payload.CT600 != nil && payload.CT600.ExtraFields != nil {
		assoc.ThisPeriod = payload.CT600.ExtraFields.NumberOfAssociatedCompaniesInThisPeriod
		first := payload.CT600.ExtraFields.NumberOfAssociatedCompaniesInTheFirstFinancialYear
		second := payload.CT600.ExtraFields.NumberOfAssociatedCompaniesInTheSecondFinancialYear
		if first != 0 || second != 0 {
			assoc.AssociatedCompaniesFinancialYears = &AssociatedCompaniesFinancialYears{
				FirstYear:  first,
				SecondYear: second,
			}
		}
	}
	if assoc.StartingOrSmallCompaniesRate != nil || assoc.ThisPeriod != nil || assoc.AssociatedCompaniesFinancialYears != nil {
		// Rule 9240 (N049.0): whenever the associated companies section is
		// present it must carry either box 326 or boxes 327 and 328. A company
		// with no associated companies still reports box 326 as zero.
		if assoc.ThisPeriod == nil && assoc.AssociatedCompaniesFinancialYears == nil {
			none := 0
			assoc.ThisPeriod = &none
		}
		calc.CorporationTaxChargeable.AssociatedCompanies = assoc
	}

	if taxFigs.marginalRateRelief > 0 {
		calc.MarginalReliefForRingFenceTrades = numOrNil(&taxFigs.marginalRateRelief)
	}

	if taxFigs.totalReliefsAndDeductions > 0 || data.ReliefsAndDeductions != nil {
		r := data.ReliefsAndDeductions
		calc.TaxReliefsAndDeductions = &TaxReliefsAndDeductionsXML{
			CommunityInvestmentRelief: numOrNil(r.CommunityInvestmentRelief),
			DoubleTaxation: &DoubleTaxationXML{
				DoubleTaxationRelief: numOrNil(r.DoubleTaxationRelief),
				UnderlyingRate:       yesOrNil(r.UnderlyingRateReliefClaim),
				AmountCarriedBack:    yesOrNil(r.AmountCarriedBackFromLaterPeriod),
			},
			AdvancedCorporationTax:    numOrNil(r.AdvanceCorporationTax),
			TotalReliefsAndDeductions: numOrNil(&taxFigs.totalReliefsAndDeductions),
		}
	}

	if data.ReliefsAndDeductions != nil && (data.ReliefsAndDeductions.CJRSAndJobSupportSchemeReceived != nil || data.ReliefsAndDeductions.CJRSAndJobSupportSchemeEntitlement != nil) {
		r := data.ReliefsAndDeductions
		calc.CJRS = &CJRSXML{
			CJRSreceived:                   numOrNil(r.CJRSAndJobSupportSchemeReceived),
			CJRSdue:                        numOrNil(r.CJRSAndJobSupportSchemeEntitlement),
			CJRSoverpaymentAlreadyAssessed: numOrNil(r.CJRSOverpaymentAlreadyAssessed),
			JobRetentionBonusOverpayment:   numOrNil(r.OtherCoronavirusOverpayments),
		}
	}

	ret.TaxCalc = calc

	// EnergyProfitsLevy
	if data.ExtraFields != nil && (data.ExtraFields.EnergyOilAndGasProfitsLevyEogplAmountsLiable != nil || data.ExtraFields.ElectricityGeneratorLevyEglExceptionalGenerationReceipts != nil) {
		ret.EnergyLevy = &EnergyProfitsLevyXML{
			EOGPLamounts: wholeOrNil(data.ExtraFields.EnergyOilAndGasProfitsLevyEogplAmountsLiable),
			EGLamounts:   wholeOrNil(data.ExtraFields.ElectricityGeneratorLevyEglExceptionalGenerationReceipts),
		}
	}

	// 5. TaxOutstanding / Overpaid
	out := &TaxOutstandingOrOverpaidXML{
		NetCorporationTaxLiability: HMRCDecimal(taxFigs.netLiability),
		TaxChargeable:              HMRCDecimal(taxFigs.taxChargeable),
		TaxPayable:                 HMRCDecimal(taxFigs.selfAssessment),
	}

	if data.TaxReconciliation != nil {
		out.LoansToParticipators = numOrNil(data.TaxReconciliation.TaxPayableOnLoansToParticipators)
		out.CT600AreliefDue = yesOrNil(data.TaxReconciliation.CompletedBoxA70)
		out.CFCtaxPayable = numOrNil(data.TaxReconciliation.CFCTaxPayable)
		out.BankLevyPayable = numOrNil(data.TaxReconciliation.BankLevyPayable)
		out.BankSurchargePayable = numOrNil(data.TaxReconciliation.BankSurchargePayable)
		if data.ExtraFields != nil {
			out.RPDTpayable = numOrNil(data.ExtraFields.ResidentialPropertyDeveloperTaxRpdtPayable)
			out.EOGPLpayable = numOrNil(data.ExtraFields.EogplPayable)
			out.EGLpayable = numOrNil(data.ExtraFields.EglPayable)
			out.TaxPayableIncludingRestitutionTax = numOrNil(data.ExtraFields.SelfAssessmentOfTaxPayable)
		}
		out.CFCandBankLevyTotal = numOrNil(data.TaxReconciliation.CFCTaxAndBankLevyPayable)
		out.SupplementaryCharge = numOrNil(data.TaxReconciliation.SupplementaryChargePayable)

		if data.TaxReconciliation.IncomeTaxDeductedFromGrossIncome != nil || data.TaxReconciliation.IncomeTaxRepayableToCompany != nil {
			out.IncomeTax = &IncomeTaxXML{
				DeductedIncomeTax: numOrNil(data.TaxReconciliation.IncomeTaxDeductedFromGrossIncome),
				TaxRepayable:      numOrNil(data.TaxReconciliation.IncomeTaxRepayableToCompany),
			}
		}

		out.CJRSoverpaymentsNowDue = numOrNil(data.TaxReconciliation.CoronavirusSupportSchemesOverpaymentNowDue)
		out.RestitutionTax = numOrNil(data.TaxReconciliation.RestitutionTax)
	} else if data.ExtraFields != nil {
		out.RPDTpayable = numOrNil(data.ExtraFields.ResidentialPropertyDeveloperTaxRpdtPayable)
		out.EOGPLpayable = numOrNil(data.ExtraFields.EogplPayable)
		out.EGLpayable = numOrNil(data.ExtraFields.EglPayable)
		out.TaxPayableIncludingRestitutionTax = numOrNil(data.ExtraFields.SelfAssessmentOfTaxPayable)
	}
	ret.TaxOutstanding = out

	// TaxReconciliation
	if data.TaxReconciliation != nil {
		tr := &TaxReconciliationXML{
			ResearchAndDevelopmentCredit: numOrNil(data.TaxReconciliation.ResearchAndDevelopmentCredit),
			CreativeCredit:               numOrNil(data.TaxReconciliation.CreativeTaxCredit),
			AVECandVGEC:                  numOrNil(data.ExtraFields.AVECAndVGECCredit),
			ResearchAndDevelopmentVaccineOrCreativeTaxCredit:            numOrNil(data.TaxReconciliation.TotalOfRAndDCreditAndCreativeTaxCredit),
			LandRemediationCredit:                                       numOrNil(data.TaxReconciliation.LandRemediationTaxCredit),
			LifeAssuranceCompanyCredit:                                  numOrNil(data.TaxReconciliation.LifeAssuranceCompanyTaxCredit),
			LandOrLifeCredit:                                            numOrNil(data.TaxReconciliation.TotalLandRemediationAndLifeAssurance),
			CapitalAllowancesFirstYearCredit:                            numOrNil(data.TaxReconciliation.CapitalAllowancesFirstYearTaxCredit),
			SurplusResearchAndDevelopmentCreditsOrCreativeCreditPayable: numOrNil(data.TaxReconciliation.SurplusRAndDOrCreativeTaxCreditPayable),
			LandOrLifeCreditPayable:                                     numOrNil(data.TaxReconciliation.LandRemediationOrLifeAssurancePayable),
			CapitalAllowancesFirstYearCreditPayable:                     numOrNil(data.TaxReconciliation.CapitalAllowancesFirstYearTaxCreditPayable),
			RingFenceCorpTaxIncluded:                                    numOrNil(nil),
			NIcorporationTaxIncluded:                                    numOrNil(nil),
			RingFenceSupplementaryChargeIncluded:                        numOrNil(data.ExtraFields.RingFenceSupplementaryChargeIncluded),
			TaxAlreadyPaid:                                              numOrNil(data.TaxReconciliation.TaxAlreadyPaid),
			RefundsSurrendered:                                          numOrNil(data.TaxReconciliation.GroupTaxRefundsSurrenderedToThisCompany),
			AVECVGECsurrenderedToThisCompany:                            numOrNil(data.ExtraFields.AVECAndVGECSurrenderedToThisCompany),
			RandDExpenditureCreditsSurrendered:                          numOrNil(data.TaxReconciliation.RAndDExpenditureCreditsSurrendered),
		}

		hasExportInfo := false
		if data.Indicators != nil && (data.Indicators.ExportYesGoods != nil || data.Indicators.ExportYesServices != nil || data.Indicators.ExportNoNeither != nil) {
			hasExportInfo = true
		}
		if data.ExtraFields != nil && (data.ExtraFields.YesGoods_616 != nil || data.ExtraFields.YesGoods_617 != nil || data.ExtraFields.YesGoods != nil) {
			hasExportInfo = true
		}

		if hasExportInfo {
			tr.ExporterInformation = &ExporterInformationXML{}
			if data.Indicators != nil {
				tr.ExporterInformation.GoodsExported = yesOrNil(data.Indicators.ExportYesGoods)
				tr.ExporterInformation.ServicesExported = yesOrNil(data.Indicators.ExportYesServices)
				tr.ExporterInformation.NeitherGoodsNorServicesExported = yesOrNil(data.Indicators.ExportNoNeither)
			}
			if tr.ExporterInformation.GoodsExported == nil && data.ExtraFields != nil {
				tr.ExporterInformation.GoodsExported = yesOrNil(data.ExtraFields.YesGoods_616)
			}
			if tr.ExporterInformation.ServicesExported == nil && data.ExtraFields != nil {
				tr.ExporterInformation.ServicesExported = yesOrNil(data.ExtraFields.YesGoods_617)
			}
			if tr.ExporterInformation.NeitherGoodsNorServicesExported == nil && data.ExtraFields != nil {
				tr.ExporterInformation.NeitherGoodsNorServicesExported = yesOrNil(data.ExtraFields.YesGoods)
			}
		}

		if data.ExtraFields != nil && (data.ExtraFields.TaxOutstanding != nil || data.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits != nil) {
			tr.TaxOutstandingOrOverpaid = &TaxOutstandingOrOverpaidSubXML{
				TaxOutstanding: numOrNil(data.ExtraFields.TaxOutstanding),
				TaxOverpaid:    numOrNil(data.ExtraFields.TaxOverpaidIncludingSurplusOrPayableCredits),
			}
		}

		ret.TaxRecon = tr
	}

	// IndicatorsAndInformation
	if data.Indicators != nil {
		ind := &IndicatorsAndInfoXML{
			FrankedInvestmentIncome:  wholeOrNil(data.Indicators.FrankedInvestmentIncome),
			NumberOf51groupCompanies: data.Indicators.NumberOf51PercentGroupCompanies,
			InstalmentPayments:       yesOrNil(data.Indicators.ShouldHaveMadeInstalmentPaymentsLarge),
			VeryLargeQIPs:            yesOrNil(data.Indicators.ShouldHaveMadeInstalmentPaymentsVeryLarge),
			GroupPayment:             yesOrNil(data.Indicators.WithinAGroupPaymentsArrangement),
			IntangibleAssets:         yesOrNil(data.Indicators.WrittenDownOrSoldIntangibleAssets),
			CrossBorderRoyalty:       yesOrNil(data.Indicators.MadeCrossBorderRoyaltyPayments),
			EatOutToHelpOutScheme:    wholeOrNil(data.Indicators.EatOutToHelpOutScheme),
		}
		ret.Indicators = ind
	}

	// EnhancedExpenditure
	if data.InformationAboutEnhancedExpenditure != nil || data.Indicators != nil || data.ExtraFields != nil {
		ee := &EnhancedExpenditureXML{
			SMEclaim:                            yesOrNil(data.Indicators.ClaimMadeBySME),
			RAndDIntensiveSMEclaim:              yesOrNil(data.ExtraFields.PutAnXInBox653IfTheClaimIsMadeByAnRdIntensiveSme),
			LargeCompanyClaim:                   yesOrNil(data.Indicators.ClaimMadeByLargeCompany),
			RAndDClaimNotificationForm:          yesOrNil(data.ExtraFields.RDClaimNotificationFormSubmitted),
			AdditionalRAndDForm:                 yesOrNil(data.ExtraFields.RDAdditionalInformationFormSubmitted),
			AdditionalCreativesForm:             yesOrNil(data.ExtraFields.CreativesAdditionalInformationFormSubmitted),
			RAndDExpenditureSME:                 wholeOrNil(data.ExtraFields.RdExpenditureQualifyingForSmeRdIntensiveSmeRelief),
			RandDEnhancedExpenditure:            wholeOrNil(data.InformationAboutEnhancedExpenditure.RAndDEnhancedExpenditure),
			CreativesCoreExpenditure:            wholeOrNil(data.ExtraFields.CreativesCoreExpenditure),
			CreativeEnhancedExpenditure:         wholeOrNil(data.InformationAboutEnhancedExpenditure.CreativeEnhancedExpenditure),
			RandDAndCreativeEnhancedExpenditure: wholeOrNil(data.InformationAboutEnhancedExpenditure.RAndDAndCreativeEnhancedExpenditure),
			SMEclaimAsLargeCompany:              wholeOrNil(data.InformationAboutEnhancedExpenditure.RAndDEnhancedExpenditureSMEOnWorkSubcontracted),
			VaccineResearch:                     wholeOrNil(data.InformationAboutEnhancedExpenditure.VaccinesResearchExpenditure),
		}
		if ee.LargeCompanyClaim == nil && data.ExtraFields != nil {
			ee.LargeCompanyClaim = yesOrNil(data.ExtraFields.PutAnXInBox655IfTheClaimIsMadeByALargeCompany)
		}
		ret.EnhancedExp = ee
	}

	// Box 685: LandRemediationEnhancedExpenditure
	if data.InformationAboutEnhancedExpenditure != nil && data.InformationAboutEnhancedExpenditure.TotalEnhancedExpenditure != nil {
		ret.LandRemediationExp = wholeOrNil(data.InformationAboutEnhancedExpenditure.TotalEnhancedExpenditure)
	}

	// AllowancesAndCharges
	if data.CapitalAllowances != nil {
		ca := data.CapitalAllowances
		var fullExp688, fullExp689, fullExp733, fullExp734 *float64
		if data.ExtraFields != nil {
			fullExp688 = data.ExtraFields.FullExpensing_688
			fullExp689 = data.ExtraFields.FullExpensing_689
			fullExp733 = data.ExtraFields.FullExpensing
			fullExp734 = data.ExtraFields.FullExpensing_734
		}

		ret.Allowances = &AllowancesAndChargesXML{
			FullExpensing:                           makeChargeAndAllowance(fullExp688, fullExp689),
			AIACapitalAllowancesInc:                 wholeOrNil(ca.AnnualInvestmentAllowance),
			MachineryAndPlantSuperDeduction:         makeChargeAndAllowance(ca.MachineryAndPlantSuperDeductionBalancing, ca.MachineryAndPlantSuperDeduction),
			MachineryAndPlantSpecialRateAllowance:   makeChargeAndAllowance(ca.MachineryAndPlantSpecialRateAllowanceBalancing, ca.MachineryAndPlantSpecialRateAllowance),
			MachineryAndPlantSpecialRatePool:        makeChargeAndAllowance(ca.MachineryAndPlantSpecialRatePoolBalancing, ca.MachineryAndPlantSpecialRatePool),
			MachineryAndPlantMainPool:               makeChargeAndAllowance(ca.MachineryAndPlantMainPoolBalancing, ca.MachineryAndPlantMainPool),
			StructuresAndBuildingsCapitalAllowances: wholeOrNil(ca.StructuresAndBuildings),
			ElectricChargePoints:                    makeChargeAndAllowance(ca.ElectricChargePointsBalancing, ca.ElectricChargePoints),
			BusinessPremisesRenovationIncluded:      makeChargeAndAllowance(ca.BusinessPremisesRenovationBalancing, ca.BusinessPremisesRenovation),
			EnterpriseZones:                         makeChargeAndAllowance(ca.EnterpriseZonesBalancing, ca.EnterpriseZones),
			ZeroEmissionsGoodsVehicles:              makeChargeAndAllowance(ca.ZeroEmissionsGoodsVehiclesBalancing, ca.ZeroEmissionsGoodsVehicles),
			ZeroEmissionsCars:                       makeChargeAndAllowance(ca.ZeroEmissionsCarsBalancing, ca.ZeroEmissionsCars),
			Others:                                  makeChargeAndAllowance(ca.OtherAllowancesAndChargesBalancing, ca.OtherAllowancesAndCharges),
		}

		ret.NotIncluded = &NotIncludedXML{
			FullExpensing:                           makeChargeAndAllowance(fullExp733, fullExp734),
			AIACapitalAllowancesNotInc:              wholeOrNil(ca.QualifyingAnnualInvestmentAllowance),
			StructuresAndBuildingsCapitalAllowances: wholeOrNil(ca.QualifyingStructuresAndBuildings),
			ElectricChargePoints:                    makeChargeAndAllowance(ca.QualifyingElectricChargePointsBalancing, ca.QualifyingElectricChargePoints),
			BusinessPremisesRenovationNotIncluded:   makeChargeAndAllowance(ca.QualifyingBusinessPremisesRenovationBalancing, ca.QualifyingBusinessPremisesRenovation),
			MachineryAndPlantSuperDeduction:         makeChargeAndAllowance(ca.QualifyingMachineryAndPlantSuperDeductionBalancing, ca.QualifyingMachineryAndPlantSuperDeduction),
			MachineryAndPlantSpecialRateAllowance:   makeChargeAndAllowance(ca.QualifyingMachineryAndPlantSpecialRateAllowanceBalancing, ca.QualifyingMachineryAndPlantSpecialRateAllowance),
			EnterpriseZones:                         makeChargeAndAllowance(ca.QualifyingEnterpriseZonesBalancing, ca.QualifyingEnterpriseZones),
			ZeroEmissionsGoodsVehicles:              makeChargeAndAllowance(ca.QualifyingZeroEmissionsGoodsVehiclesBalancing, ca.QualifyingZeroEmissionsGoodsVehicles),
			ZeroEmissionsCars:                       makeChargeAndAllowance(ca.QualifyingZeroEmissionsCarsBalancing, ca.QualifyingZeroEmissionsCars),
			OtherAllowancesAndCharges:               makeChargeAndAllowance(ca.QualifyingOtherAllowancesAndChargesBalancing, ca.QualifyingOtherAllowancesAndCharges),
		}

		ret.QualifyingExp = &QualifyingExpenditureXML{
			MachineryAndPlantExpenditure:                       wholeOrNil(ca.MachineryAndPlantFirstYearAllowanceClaimed),
			DesignatedEnvironmentallyFriendlyMachineryAndPlant: wholeOrNil(ca.DesignatedEnvironmentallyFriendlyMachinery),
			MachineryAndPlantLongLife:                          wholeOrNil(ca.MachineryAndPlantOnLongLifeAssets),
			StructuresAndBuildings:                             wholeOrNil(ca.QualifyingExpenditureStructuresAndBuildings),
			MachineryAndPlantSuperDeduction:                    wholeOrNil(ca.QualifyingExpenditureMachineryAndPlantSuperDeduction),
			MachineryAndPlantSpecialRateAllowance:              wholeOrNil(ca.QualifyingExpenditureMachineryAndPlantSpecialRate),
			OtherMachineryAndPlant:                             wholeOrNil(ca.OtherMachineryAndPlant),
		}
	}

	// LossesDeficitsAndExcess
	if data.LossesDeficitsAndExcessAmounts != nil {
		l := data.LossesDeficitsAndExcessAmounts
		ret.Losses = &LossesDeficitsXML{}
		ret.Losses.AmountArising.LossesOfTradesUK = makeArisingAndMax(l.LossesOfTradesWhollyOrPartlyInUK, l.LossesOfTradesWhollyOrPartlyInUKMaxForGroupRelief)
		ret.Losses.AmountArising.LossesOfTradesOutsideUK = wholeOrNil(l.LossesOfTradesWhollyOutsideUK)
		ret.Losses.AmountArising.Loans = makeArisingAndMax(l.NonTradeDeficitsOnLoanRelationships, l.NonTradeDeficitsOnLoanRelationshipsMaxForGroupRelief)
		ret.Losses.AmountArising.UKpropertyBusinessLosses = makeArisingAndMax(l.UKPropertyBusinessLosses, l.UKPropertyBusinessLossesMaxForGroupRelief)
		ret.Losses.AmountArising.OverseasPropertyBusinessLosses = wholeOrNil(l.OverseasPropertyBusinessLosses)
		ret.Losses.AmountArising.MiscLosses = wholeOrNil(l.LossesFromMiscellaneousTransactions)
		ret.Losses.AmountArising.CapitalLosses = wholeOrNil(l.CapitalLosses)
		ret.Losses.AmountArising.NonTradingLossesIntangibles = makeArisingAndMax(l.NonTradingLossesOnIntangibleFixedAssets, l.NonTradingLossesOnIntangibleFixedAssetsMaxForGroupRelief)

		ret.Losses.ExcessAmounts.NonTradeCapital = wholeOrNil(l.NonTradeCapitalAllowancesMaxForGroupRelief)
		ret.Losses.ExcessAmounts.QualifyingDonations = wholeOrNil(l.QualifyingDonationsMaxForGroupRelief)
		ret.Losses.ExcessAmounts.ManagementExpenses = makeArisingAndMax(l.ManagementExpensesAmount, l.ManagementExpensesMaxForGroupRelief)
	}

	// NorthernIrelandInformation
	if data.LossesDeficitsAndExcessAmounts != nil && (data.LossesDeficitsAndExcessAmounts.GroupReliefNITradingLossesAgainstUKProfits != nil || data.LossesDeficitsAndExcessAmounts.GroupReliefNITradingLossesAgainstNIProfits != nil || data.LossesDeficitsAndExcessAmounts.GroupReliefUKLossesAgainstNIProfits != nil) {
		l := data.LossesDeficitsAndExcessAmounts
		if ci.NorthernIreland == nil {
			ci.NorthernIreland = &NorthernIrelandInfoXML{}
		}
		ci.NorthernIreland.NIagainstUK = wholeOrNil(l.GroupReliefNITradingLossesAgainstUKProfits)
		ci.NorthernIreland.NIagainstNI = wholeOrNil(l.GroupReliefNITradingLossesAgainstNIProfits)
		ci.NorthernIreland.UKagainstNI = wholeOrNil(l.GroupReliefUKLossesAgainstNIProfits)
	}

	// OverpaymentsAndRepayments
	if data.OverpaymentsAndRepayments != nil || data.ExtraFields != nil {
		op := data.OverpaymentsAndRepayments
		if op == nil {
			op = &models.OverpaymentsAndRepayments{}
		}

		var repaymentsPeriod *RepaymentsPeriodXML
		corpTax := numOrNil(op.RepaymentOfCorporationTax)
		incTax := numOrNil(op.RepaymentOfIncomeTax)
		rdTax := numOrNil(op.PayableResearchAndDevelopmentTaxCredit)
		rdExp := numOrNil(op.PayableResearchAndDevelopmentExpenditureCredit)
		creative := numOrNil(op.PayableCreativeTaxCredit)
		var avec *HMRCDecimal
		if data.ExtraFields != nil {
			avec = numOrNil(data.ExtraFields.PayableAudioVisualExpenditureCreditAndVideoGamesExpenditureCredit)
		}
		land := numOrNil(op.PayableLandRemediationOrLifeAssuranceTaxCredit)
		capAllow := numOrNil(op.PayableCapitalAllowancesFirstYearTaxCredit)

		if corpTax != nil || incTax != nil || rdTax != nil || rdExp != nil || creative != nil || avec != nil || land != nil || capAllow != nil {
			repaymentsPeriod = &RepaymentsPeriodXML{
				CorporationTax:                          corpTax,
				IncomeTax:                               incTax,
				RandDTaxCredit:                          rdTax,
				RandDExpenditureCredit:                  rdExp,
				CreativeCredit:                          creative,
				PayableAVECandVGEC:                      avec,
				LandRemediationCredit:                   land,
				PayableCapitalAllowancesFirstYearCredit: capAllow,
			}
		}

		var surrender *SurrenderXML
		amt := numOrNil(op.AmountSurrendered)
		jointAtt := yesOrNil(op.JointNoticeAttached)
		if jointAtt == nil && data.ExtraFields != nil {
			jointAtt = yesOrNil(data.ExtraFields.TheJointNoticeIsAttached)
		}
		jointFol := yesOrNil(op.JointNoticeWillFollow)
		if jointFol == nil && data.ExtraFields != nil {
			jointFol = yesOrNil(data.ExtraFields.WillFollow)
		}

		if amt != nil || jointAtt != nil || jointFol != nil {
			surrender = &SurrenderXML{
				Amount:          amt,
				StopUntilNotice: numOrNil(op.StopRepaymentUntilNotice),
			}
			if jointAtt != nil || jointFol != nil {
				surrender.JointNotice = &JointNoticeXML{
					Attached:   jointAtt,
					WillFollow: jointFol,
				}
			}
		}

		bankDetails := buildBankAccountDetails(op.BankDetails)

		// The schema requires Recipient, Address and NomineeReference together,
		// so the block is emitted only when all three are present and the
		// address has a valid 2-3 line encoding. ValidateCT600 rejects the
		// incomplete and unencodable cases; filing a trimmed address would pay
		// someone other than the nominated person.
		paymentToPerson := buildPaymentToPerson(op)

		var rdCond *string
		if data.ExtraFields != nil {
			rdCond = yesOrNil(data.ExtraFields.RDPayableCreditConditionApplicable)
		}

		ownLimit := wholeOrNil(op.SmallRepayments)

		if ownLimit != nil || repaymentsPeriod != nil || surrender != nil || bankDetails != nil || rdCond != nil || paymentToPerson != nil {
			ret.Overpayments = &OverpaymentsRepaymentsXML{
				OwnRepaymentsLowerLimit:                   ownLimit,
				RepaymentsForThePeriodCoveredByThisReturn: repaymentsPeriod,
				Surrender:                surrender,
				BankAccountDetails:       bankDetails,
				RAndDCreditWithCondition: rdCond,
				PaymentToPerson:          paymentToPerson,
			}
		}
	}

	return ret, nil
}

// buildPaymentToPerson renders the box 960 nominated-person block, or nil when
// it is absent or incomplete. Emitting only complete blocks keeps the
// mandatory Recipient/Address/NomineeReference sequence intact; the inputs
// have already been validated, so anything missing here is data the user was
// never asked for.
func buildPaymentToPerson(op *models.OverpaymentsAndRepayments) *PaymentToPersonXML {
	if op == nil {
		return nil
	}
	if blankPtr(op.NominatedPersonName) || blankPtr(op.NominatedPersonAddress) || blankPtr(op.NominatedPersonReference) {
		return nil
	}
	lines, ok := models.NormalizeCTAddress(*op.NominatedPersonAddress)
	if !ok {
		return nil
	}
	return &PaymentToPersonXML{
		Recipient:        strings.TrimSpace(*op.NominatedPersonName),
		Address:          AddressXML{Line: lines},
		NomineeReference: strings.TrimSpace(*op.NominatedPersonReference),
	}
}

func blankPtr(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

// buildBankAccountDetails renders the box 920 repayment account, or nil when it
// is absent, incomplete or not in the schema's fixed-width digit form. The four
// mandatory children must be present together, and a sort code or account
// number that cannot be reduced to bare digits is left for ValidateCT600 to
// reject rather than guessed at — a wrong digit pays the wrong account.
func buildBankAccountDetails(bd *models.BankDetails) *BankAccountDetailsXML {
	if bd == nil {
		return nil
	}
	if blankPtr(bd.BankName) || blankPtr(bd.NameOfAccount) || blankPtr(bd.BranchSortCode) || blankPtr(bd.AccountNumber) {
		return nil
	}
	sortCode, ok := models.NormalizeSortCode(*bd.BranchSortCode)
	if !ok {
		return nil
	}
	accountNumber, ok := models.NormalizeAccountNumber(*bd.AccountNumber)
	if !ok {
		return nil
	}
	details := &BankAccountDetailsXML{
		BankName:      strings.TrimSpace(*bd.BankName),
		SortCode:      sortCode,
		AccountNumber: accountNumber,
		AccountName:   strings.TrimSpace(*bd.NameOfAccount),
	}
	if !blankPtr(bd.BuildingSocietyReference) {
		details.BuildingSocReference = strings.TrimSpace(*bd.BuildingSocietyReference)
	}
	return details
}

func makeChargeAndAllowance(bal, cap *float64) *ChargeAndAllowanceXML {
	if bal == nil && cap == nil {
		return nil
	}
	if (bal == nil || *bal == 0) && (cap == nil || *cap == 0) {
		return nil
	}
	return &ChargeAndAllowanceXML{
		BalancingCharges:  wholeOrNil(bal),
		CapitalAllowances: wholeOrNil(cap),
	}
}

func makeArisingAndMax(arising, max *float64) *ArisingAndMaximumXML {
	if arising == nil && max == nil {
		return nil
	}
	if (arising == nil || *arising == 0) && (max == nil || *max == 0) {
		return nil
	}
	return &ArisingAndMaximumXML{
		Arising:          wholeOrNil(arising),
		SurrenderMaximum: wholeOrNil(max),
	}
}

func ptrBoolGovTalk(b bool) *bool {
	return &b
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

	// Build full schema-compliant CompanyTaxReturn
	ctr, _ := BuildCompanyTaxReturnXML(payload, ctData)
	if ctr == nil {
		ctr = &CompanyTaxReturnXML{ReturnType: "new"}
	}

	// Accounts / Computations attachment info in ReturnInfoSummary
	if computation != "" {
		ctr.ReturnInfo.Computations.ThisPeriodComputations = "yes"
		ctr.ReturnInfo.Computations.NoComputationsReason = ""
	} else {
		ctr.ReturnInfo.Computations.ThisPeriodComputations = ""
		ctr.ReturnInfo.Computations.NoComputationsReason = "Not within charge to CT"
	}

	if accounts != "" {
		ctr.ReturnInfo.Accounts.ThisPeriodAccounts = "yes"
		ctr.ReturnInfo.Accounts.NoAccountsReason = ""
	} else {
		ctr.ReturnInfo.Accounts.ThisPeriodAccounts = ""
		ctr.ReturnInfo.Accounts.NoAccountsReason = "Not within charge to CT"
	}

	// Attached files (iXBRL)
	if computation != "" || accounts != "" {
		ctr.AttachedFiles = &AttachedFiles{}

		if accounts != "" {
			ctr.AttachedFiles.XBRLSubmission.Accounts = &XBRLInstance{}
			ctr.AttachedFiles.XBRLSubmission.Accounts.Instance.InlineXBRLDocument.Content = accounts
		}

		if computation != "" {
			ctr.AttachedFiles.XBRLSubmission.Computation = &XBRLInstance{}
			ctr.AttachedFiles.XBRLSubmission.Computation.Instance.InlineXBRLDocument.Content = computation
		}
	}

	msg.Body.IRenvelope.TaxReturn = *ctr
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

// usesSmallCompaniesRate reports whether any financial year in the return was
// charged at the small profits rate.
func (f taxFigures) usesSmallCompaniesRate() bool {
	return isSmallCompaniesRate(f.fy1Year, f.fy1Rate) || isSmallCompaniesRate(f.fy2Year, f.fy2Rate)
}

// isSmallCompaniesRate reports whether rate is the small profits rate for the
// given financial year. Financial years before 2023 had a single rate, so
// there the main rate is also the small profits rate.
func isSmallCompaniesRate(year string, rate float64) bool {
	if year == "" || rate == 0 {
		return false
	}
	rules, ok := FinancialYears[atoi(year)]
	if !ok {
		return false
	}
	return rate == rules.SmallProfitsRate
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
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
