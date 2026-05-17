package models

// AccountsView is the presentation model used to render the combined
// accounts / computations / CT600 HTML template.  All derived totals and
// date-format variants are pre-computed by BuildAccountsView so the template
// itself stays logic-free.
type AccountsView struct {
	// Company identity
	CompanyName   string
	CompanyNumber string
	UTR           string

	// Filing metadata
	FiledAt string

	// Registered office address
	Address *Address

	// Principal activities and dormancy
	PrincipalActivities string
	IsDormant           bool
	IsPartnerInFirm     bool

	// Director who signed the accounts
	DirectorName   string
	DirectorStatus string

	// Pre-computed approval date string (e.g. "8 January 2026")
	ApprovalDate string

	// Period dates in the various formats required by the template
	Dates AccountsDateFields

	// Profit and Loss – current year and prior year
	PL      PLView
	PLPrior PLView

	// Balance sheet – current year-end and prior year-end
	BS      BSView
	BSPrior BSView

	// Average number of employees during the period
	AverageEmployees int

	// Off-balance-sheet disclosure note (note 2)
	OffBalanceSheetDisclosure string

	// Computations section
	Comp ComputationsView

	// Full CT600 Data for rendering the CT600 section
	CT600 *CT600Data

	// IncludePL controls whether the Profit and Loss section is rendered in the
	// Companies House accounts template (ch_accounts.html).  The Balance Sheet
	// is always included; P&L is optional.
	IncludePL bool

	// ProductID is the name of the production software, used in the
	// uk-bus:NameProductionSoftware iXBRL tag.
	ProductID string
}

// AccountsDateFields carries every date-format variant that the template needs.
type AccountsDateFields struct {
	// ISO (YYYY-MM-DD) – used in xbrli:startDate / xbrli:endDate elements
	PeriodStart    string
	PeriodEnd      string
	PriorYearStart string
	PriorYearEnd   string

	// ixt2:datedaymonthyear (D.M.YY, no leading zeros)
	PeriodStartShort string // e.g. "1.12.24"
	PeriodEndShort   string // e.g. "30.11.25"

	// ixt:datelonguk (DD Month YYYY)
	PeriodStartLong string // e.g. "01 December 2024"
	PeriodEndLong   string // e.g. "30 November 2025"

	// ixt2:datedaymonthyearen (D Month YYYY, no leading zero on day)
	PeriodEndEN string // e.g. "30 November 2025"

	// DD/MM/YYYY – used in the computations section headers
	PeriodStartSlash string // e.g. "01/12/2024"
	PeriodEndSlash   string // e.g. "30/11/2025"

	// DDMMYYYY – 8-digit compact format used in the CT600 date boxes (30, 35)
	PeriodStartCT600 string // e.g. "01122024"
	PeriodEndCT600   string // e.g. "30112025"

	// Four-digit year labels used in table column headings
	CurrentYear string // e.g. "2025"
	PriorYear   string // e.g. "2024"
}

// PLView holds the profit-and-loss figures for one accounting period.
type PLView struct {
	Turnover               float64
	OtherIncome            float64
	StaffCosts             float64
	OtherOperatingExpenses float64
	TaxCharge              float64
	ProfitForPeriod        float64 // derived
}

// BSView holds the balance sheet figures for one year-end date.
type BSView struct {
	FixedAssets            float64
	CurrentAssets          float64
	CreditorsWithinOneYear float64
	NetCurrentAssets       float64 // derived
	TotalNetAssets         float64 // derived
	TotalEquity            float64 // derived
}

// ComputationsView holds all figures for the computations section of the document.
type ComputationsView struct {
	// Detailed P&L summary
	GrossProfit      float64
	InterestReceived float64

	// Expense detail
	DirectorsPension      float64
	DirectorsRemuneration float64
	BankCharges           float64
	Insurance             float64
	TravelSubsistence     float64
	AdminExpenses         float64
	SundryExpenses        float64
	TotalExpenses         float64 // derived

	// Adjustments to arrive at taxable profit
	ProfitBeforeTax          float64
	LossOnSaleOfFixedAssets  float64
	NonTradeInterestReceived float64
	NetCapitalAllowances     float64
	AdjustedTradingProfit    float64

	// Figures transferred to CT600
	NetTradingProfits            float64
	ProfitsFromNonTradingLoan    float64
	ProfitsBeforeOtherDeductions float64
	QualifyingDonations          float64 // derived from CT600
	TotalProfitsChargeable       float64
}
