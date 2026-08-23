package models

// JSON Wrapper response
type ApiResponse struct {
	Success   bool        `json:"success"`
	Data      interface{} `json:"data,omitempty"`
	Error     *ApiError   `json:"error,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}

type ApiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ApiSuccessResponse is the envelope for non-error responses (e.g. a 202
// submission accepted): it deliberately has no error field, so generated
// docs cannot suggest an error is possible.
type ApiSuccessResponse struct {
	Success   bool        `json:"success"`
	Data      interface{} `json:"data,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}

// CT600DryRunResponse is the data payload of a CT600 dry run.
type CT600DryRunResponse struct {
	DryRun     bool   `json:"dry_run"`
	Validation string `json:"validation"`
	FilingType string `json:"filing_type"`
	// Ixbrl is the base64-encoded rendered iXBRL XHTML document.
	Ixbrl string `json:"ixbrl"`
}

// CHAccountsDryRunResponse is the data payload of a Companies House accounts
// dry run.
type CHAccountsDryRunResponse struct {
	DryRun     bool   `json:"dry_run"`
	Validation string `json:"validation"`
	FilingType string `json:"filing_type"`
	IncludePL  bool   `json:"include_pl"`
}

// Common Structs
type Credentials struct {
	GovernmentGatewayID       string `json:"government_gateway_id,omitempty"`
	GovernmentGatewayPassword string `json:"government_gateway_password,omitempty"`
	CompanyAuthCode           string `json:"company_auth_code,omitempty"`
}

type Period struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type Declarant struct {
	Name   string `json:"name,omitempty"`
	Status string `json:"status,omitempty"`
}

// Address holds a UK registered office address.
type Address struct {
	Line1      string `json:"line1,omitempty"`
	Line2      string `json:"line2,omitempty"`
	Line3      string `json:"line3,omitempty"`
	City       string `json:"city,omitempty"`
	PostalCode string `json:"postal_code,omitempty"`
}

type ProfitAndLoss struct {
	Turnover               *float64 `json:"turnover,omitempty"`
	CostOfSales            *float64 `json:"cost_of_sales,omitempty"`
	StaffCosts             *float64 `json:"staff_costs,omitempty"`
	Depreciation           *float64 `json:"depreciation,omitempty"`
	OtherOperatingExpenses *float64 `json:"other_operating_expenses,omitempty"`
	OtherIncome            *float64 `json:"other_income,omitempty"`
	TaxCharge              *float64 `json:"tax_charge,omitempty"`
}

type PropertyIncome struct {
	RentalIncome         *float64 `json:"rental_income,omitempty"`
	PropertyExpenses     *float64 `json:"property_expenses,omitempty"`
	PropertyFinanceCosts *float64 `json:"property_finance_costs,omitempty"`
}

type TaxAdjustments struct {
	DepreciationAddback  *float64 `json:"depreciation_addback,omitempty"`
	CapitalAllowances    *float64 `json:"capital_allowances,omitempty"`
	DisallowableExpenses *float64 `json:"disallowable_expenses,omitempty"`
	OtherAdditions       *float64 `json:"other_additions,omitempty"`
	OtherDeductions      *float64 `json:"other_deductions,omitempty"`
}

type Losses struct {
	BroughtForward               *float64 `json:"brought_forward,omitempty"`
	PropertyLossesBroughtForward *float64 `json:"property_losses_brought_forward,omitempty"`
}

type PriorYear struct {
	FixedAssets            *float64 `json:"fixed_assets,omitempty"`
	CurrentAssets          *float64 `json:"current_assets,omitempty"`
	CreditorsWithinOneYear *float64 `json:"creditors_within_one_year,omitempty"`
	CreditorsAfterOneYear  *float64 `json:"creditors_after_one_year,omitempty"`
	ShareCapital           *float64 `json:"share_capital,omitempty"`
	MembersCapital         *float64 `json:"members_capital,omitempty"`
	ProfitAndLossAccount   *float64 `json:"profit_and_loss_account,omitempty"`
	Turnover               *float64 `json:"turnover,omitempty"`
	ProfitBeforeTax        *float64 `json:"profit_before_tax,omitempty"`
	// P&L prior-year fields missing from the original struct
	OtherIncome            *float64 `json:"other_income,omitempty"`
	StaffCosts             *float64 `json:"staff_costs,omitempty"`
	OtherOperatingExpenses *float64 `json:"other_operating_expenses,omitempty"`
	TaxCharge              *float64 `json:"tax_charge,omitempty"`
	ProfitForPeriod        *float64 `json:"profit_for_period,omitempty"`
}

type BalanceSheet struct {
	FixedAssets                 *float64   `json:"fixed_assets,omitempty"`
	CurrentAssets               *float64   `json:"current_assets,omitempty"`
	CreditorsWithinOneYear      *float64   `json:"creditors_within_one_year,omitempty"`
	ProfitAndLossAccount        *float64   `json:"profit_and_loss_account,omitempty"`
	CreditorsAfterOneYear       *float64   `json:"creditors_after_one_year,omitempty"`
	ShareCapital                *float64   `json:"share_capital,omitempty"`
	MembersCapital              *float64   `json:"members_capital,omitempty"`
	Provisions                  *float64   `json:"provisions,omitempty"`
	AccrualsAndDeferredIncome   *float64   `json:"accruals_and_deferred_income,omitempty"`
	CalledUpShareCapitalNotPaid *float64   `json:"called_up_share_capital_not_paid,omitempty"`
	PriorYear                   *PriorYear `json:"prior_year,omitempty"`
}

type Financials struct {
	ProfitAndLoss    *ProfitAndLoss  `json:"profit_and_loss,omitempty"`
	PropertyIncome   *PropertyIncome `json:"property_income,omitempty"`
	TaxAdjustments   *TaxAdjustments `json:"tax_adjustments,omitempty"`
	Losses           *Losses         `json:"losses,omitempty"`
	BalanceSheet     *BalanceSheet   `json:"balance_sheet,omitempty"`
	AverageEmployees *int            `json:"average_employees,omitempty"`
}

// ComputationsExpenses holds the detailed expense breakdown shown in the
// computations section of the combined accounts/computations document.
type ComputationsExpenses struct {
	DirectorsPension      *float64 `json:"directors_pension,omitempty"`
	DirectorsRemuneration *float64 `json:"directors_remuneration,omitempty"`
	BankCharges           *float64 `json:"bank_charges,omitempty"`
	Insurance             *float64 `json:"insurance,omitempty"`
	TravelSubsistence     *float64 `json:"travel_subsistence,omitempty"`
	AdminExpenses         *float64 `json:"admin_expenses,omitempty"`
	SundryExpenses        *float64 `json:"sundry_expenses,omitempty"`
}

// ComputationsAdjustments holds the tax adjustment figures in the computations.
type ComputationsAdjustments struct {
	ProfitBeforeTax          *float64 `json:"profit_before_tax,omitempty"`
	LossOnSaleOfFixedAssets  *float64 `json:"loss_on_sale_of_fixed_assets,omitempty"`
	NonTradeInterestReceived *float64 `json:"non_trade_interest_received,omitempty"`
	NetCapitalAllowances     *float64 `json:"net_capital_allowances,omitempty"`
	AdjustedTradingProfit    *float64 `json:"adjusted_trading_profit,omitempty"`
}

// FiguresTransferred holds the summary figures carried forward to the CT600.
type FiguresTransferred struct {
	AdjustedTradingProfit        *float64 `json:"adjusted_trading_profit,omitempty"`
	NetTradingProfits            *float64 `json:"net_trading_profits,omitempty"`
	ProfitsFromNonTradingLoan    *float64 `json:"profits_from_non_trading_loan,omitempty"`
	ProfitsBeforeOtherDeductions *float64 `json:"profits_before_other_deductions,omitempty"`
	TotalProfitsChargeable       *float64 `json:"total_profits_chargeable,omitempty"`
}

// AccountsComputations holds computation-section values derived by the server.
type AccountsComputations struct {
	GrossProfit        *float64                 `json:"gross_profit,omitempty"`
	InterestReceived   *float64                 `json:"interest_received,omitempty"`
	Expenses           *ComputationsExpenses    `json:"expenses,omitempty"`
	Adjustments        *ComputationsAdjustments `json:"adjustments,omitempty"`
	FiguresTransferred *FiguresTransferred      `json:"figures_transferred,omitempty"`
}

// Required for endpoints
type CT600Request struct {
	CompanyNumber string      `json:"company_number"`
	UTR           string      `json:"utr"`
	Period        Period      `json:"period"`
	Credentials   Credentials `json:"credentials"`
	Declarant     *Declarant  `json:"declarant,omitempty"`
	DryRun        bool        `json:"dry_run,omitempty"`
	FirstYear     bool        `json:"first_year,omitempty"`
	AccountsType  string      `json:"accounts_type,omitempty"`
	Financials    *Financials `json:"financials,omitempty"`
	CT600         *CT600Data  `json:"ct600,omitempty"`

	// Submission routing metadata set server-side; never accepted from JSON.
	ProductID      string `json:"-"`
	VendorID       string `json:"-"`
	ProductVersion string `json:"-"`
}

type AccountsRequest struct {
	CompanyNumber       string      `json:"company_number"`
	CompanyName         string      `json:"company_name,omitempty"`
	IsDormant           bool        `json:"is_dormant,omitempty"`
	IsPartnerInFirm     bool        `json:"is_partner_in_firm,omitempty"`
	UTR                 string      `json:"utr,omitempty"`
	Period              Period      `json:"period"`
	Credentials         Credentials `json:"credentials"`
	Declarant           *Declarant  `json:"declarant,omitempty"`
	Address             *Address    `json:"address,omitempty"`
	PrincipalActivities string      `json:"principal_activities,omitempty"`
	ApprovalDate        string      `json:"approval_date,omitempty"`
	FiledAt             string      `json:"filed_at,omitempty"`
	DryRun              bool        `json:"dry_run,omitempty"`
	FirstYear           bool        `json:"first_year,omitempty"`
	AccountsType        string      `json:"accounts_type,omitempty"`
	IncludePL           bool        `json:"include_pl,omitempty"`
	Financials          *Financials `json:"financials,omitempty"`
	// Computations are derived from Financials and are not accepted in input JSON.
	Computations *AccountsComputations `json:"-"`
	CT600 *CT600Data `json:"ct600,omitempty"`

	// Companies House submission fields: target environment ("sandbox" or
	// "live"; defaults from the API key) and the explicit confirmation
	// string required to file live.
	Environment  string `json:"environment,omitempty"`
	Confirmation string `json:"confirmation,omitempty"`

	ProductID string `json:"-"`
}

// CHAccountsRequest is the payload for a Companies House accounts filing.
// Unlike AccountsRequest (used by the HMRC path) it carries no CT600 data
// and no Government Gateway credentials: CH accounts are standalone accounts
// authenticated server-side via the Companies House OAuth token, not by
// anything in the request.
type CHAccountsRequest struct {
	CompanyNumber       string      `json:"company_number"`
	CompanyName         string      `json:"company_name,omitempty"`
	IsDormant           bool        `json:"is_dormant,omitempty"`
	IsPartnerInFirm     bool        `json:"is_partner_in_firm,omitempty"`
	UTR                 string      `json:"utr,omitempty"`
	Period              Period      `json:"period"`
	Declarant           *Declarant  `json:"declarant,omitempty"`
	Address             *Address    `json:"address,omitempty"`
	PrincipalActivities string      `json:"principal_activities,omitempty"`
	ApprovalDate        string      `json:"approval_date,omitempty"`
	FiledAt             string      `json:"filed_at,omitempty"`
	DryRun              bool        `json:"dry_run,omitempty"`
	FirstYear           bool        `json:"first_year,omitempty"`
	AccountsType        string      `json:"accounts_type,omitempty"`
	IncludePL           bool        `json:"include_pl,omitempty"`
	Financials          *Financials `json:"financials,omitempty"`

	// Companies House submission fields: target environment ("sandbox" or
	// "live"; defaults from the API key) and the explicit confirmation
	// string required to file live.
	Environment  string `json:"environment,omitempty"`
	Confirmation string `json:"confirmation,omitempty"`
}

// ToAccountsRequest maps the CH request onto the shared presentation-model
// input; the rendering pipeline is shared with the HMRC path.
func (c CHAccountsRequest) ToAccountsRequest() AccountsRequest {
	return AccountsRequest{
		CompanyNumber:       c.CompanyNumber,
		CompanyName:         c.CompanyName,
		IsDormant:           c.IsDormant,
		IsPartnerInFirm:     c.IsPartnerInFirm,
		UTR:                 c.UTR,
		Period:              c.Period,
		Declarant:           c.Declarant,
		Address:             c.Address,
		PrincipalActivities: c.PrincipalActivities,
		ApprovalDate:        c.ApprovalDate,
		FiledAt:             c.FiledAt,
		DryRun:              c.DryRun,
		FirstYear:           c.FirstYear,
		AccountsType:        c.AccountsType,
		IncludePL:           c.IncludePL,
		Financials:          c.Financials,
		Environment:         c.Environment,
		Confirmation:        c.Confirmation,
	}
}

type FilingStatusResponse struct {
	FilingID           string `json:"filing_id"`
	FilingType         string `json:"filing_type"`
	CompanyNumber      string `json:"company_number"`
	CompanyName        string `json:"company_name"`
	Status             string `json:"status"`
	Environment        string `json:"environment,omitempty"`
	PeriodSplit        bool   `json:"period_split,omitempty"`
	HMRCStatus         string `json:"hmrc_status,omitempty"`
	HMRCCorrelationID  string `json:"hmrc_correlation_id,omitempty"`
	CHStatus           string `json:"ch_status,omitempty"`
	CHSubmissionNumber string `json:"ch_submission_number,omitempty"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
}

type FilingListResponse struct {
	Filings    []FilingStatusResponse `json:"filings"`
	Pagination map[string]interface{} `json:"pagination"`
}

// FilingCreatedResponse is the data payload of a 202 submission response.
type FilingCreatedResponse struct {
	FilingID    string `json:"filing_id"`
	Environment string `json:"environment"`
	Status      string `json:"status"`
}

type DocumentListResponse struct {
	FilingID  string     `json:"filing_id"`
	Documents []Document `json:"documents"`
}

type Document struct {
	Type string `json:"type"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type HealthResponse struct {
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
	Version   string `json:"version"`
}

// Environment selects the HMRC gateway a filing is routed to.
const (
	EnvSandbox = "sandbox"
	EnvLive    = "live"
)

// LiveCHConfirmation is the literal string a caller must supply to submit a
// live Companies House filing, guarding against accidental real submissions.
const LiveCHConfirmation = "FILE_CH_LIVE"

// LiveConfirmation is the literal string a caller must supply to submit a
// live filing, guarding against accidental real submissions.
const LiveConfirmation = "FILE_LIVE"

// Company is a saved UK company profile owned by an organization.
type Company struct {
	ID                  string   `json:"id"`
	OrgID               string   `json:"-"`
	CompanyNumber       string   `json:"company_number"`
	CompanyName         string   `json:"company_name"`
	UTR                 string   `json:"utr,omitempty"`
	Address             *Address `json:"address,omitempty"`
	PrincipalActivities string   `json:"principal_activities,omitempty"`
	CreatedAt           string   `json:"created_at"`
}

// WebCT600Request extends CT600Request with the fields the web app submits:
// the saved company it files for and the explicit target environment.
type WebCT600Request struct {
	CT600Request
	CompanyID    string `json:"company_id"`
	Environment  string `json:"environment"`
	Confirmation string `json:"confirmation,omitempty"`
}
