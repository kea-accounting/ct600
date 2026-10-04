package models

import "encoding/json"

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
	// Issues carries field-level validation findings for
	// code="validation_error": each names the offending input so callers can
	// deep-link to it.
	Issues []FieldIssue `json:"issues,omitempty"`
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
	// Warnings are non-blocking plausibility findings (e.g. balance-sheet
	// mismatch, micro-entity size thresholds).
	Warnings []FieldIssue `json:"warnings,omitempty"`
}

// FilingViewResponse is the data payload when fetching a rendered iXBRL preview for a filing.
type FilingViewResponse struct {
	FilingID   string `json:"filing_id"`
	FilingType string `json:"filing_type"`
	Ixbrl      string `json:"ixbrl"`
}

// Common Structs
type Credentials struct {
	GovernmentGatewayID       string `json:"government_gateway_id,omitempty"`
	GovernmentGatewayPassword string `json:"government_gateway_password,omitempty"`
}

type Period struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type Declarant struct {
	Name   string `json:"name,omitempty"`
	Status string `json:"status,omitempty"`
	Date   string `json:"date,omitempty"`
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
	Turnover     *float64 `json:"turnover,omitempty"`
	CostOfSales  *float64 `json:"cost_of_sales,omitempty"`
	StaffCosts   *float64 `json:"staff_costs,omitempty"`
	Depreciation *float64 `json:"depreciation,omitempty"`
	TaxCharge    *float64 `json:"tax_charge,omitempty"`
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
	ProfitAndLoss    *ProfitAndLoss        `json:"profit_and_loss,omitempty"`
	IncomeBreakdown  *IncomeBreakdown      `json:"income_breakdown,omitempty"`
	Expenses         *ComputationsExpenses `json:"expenses,omitempty"`
	TaxAdjustments   *TaxAdjustments       `json:"tax_adjustments,omitempty"`
	Losses           *Losses               `json:"losses,omitempty"`
	BalanceSheet     *BalanceSheet         `json:"balance_sheet,omitempty"`
	AverageEmployees *int                  `json:"average_employees,omitempty"`
}

// IncomeBreakdown itemises non-trading income streams so they can be shown
// line-by-line in the detailed P&L and carried to the matching CT600 boxes.
// Accepted as the `financials.income_breakdown` request block.
type IncomeBreakdown struct {
	BankBuildingSocietyInterest       *float64 `json:"bank_building_society_interest,omitempty"`
	OtherInterestReceived             *float64 `json:"other_interest_received,omitempty"`
	UKDividendsReceived               *float64 `json:"uk_dividends_received,omitempty"`
	OverseasDividendsNonExempt        *float64 `json:"overseas_dividends_non_exempt,omitempty"`
	AnnualPaymentsNotOtherwiseCharged *float64 `json:"annual_payments_not_otherwise_charged,omitempty"`
	UKPropertyBusinessIncome          *float64 `json:"uk_property_business_income,omitempty"`
	SundryOtherIncome                 *float64 `json:"sundry_other_income,omitempty"`
}

// ComputationsExpenses is the explicit expense breakdown for the computations
// section of the combined accounts/computations document. Accepted as the
// `financials.expenses` request block and echoed back in computations output.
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
	CompanyNumber       string      `json:"company_number"`
	UTR                 string      `json:"utr"`
	Period              Period      `json:"period"`
	Credentials         Credentials `json:"credentials"`
	Declarant           *Declarant  `json:"declarant,omitempty"`
	Address             *Address    `json:"address,omitempty"`
	PrincipalActivities string      `json:"principal_activities,omitempty"`
	DryRun              bool        `json:"dry_run,omitempty"`
	FirstYear           bool        `json:"first_year,omitempty"`
	AccountsType        string      `json:"accounts_type,omitempty"`
	Financials          *Financials `json:"financials,omitempty"`
	CT600               *CT600Data  `json:"ct600,omitempty"`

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
	DryRun              bool        `json:"dry_run,omitempty"`
	FirstYear           bool        `json:"first_year,omitempty"`
	AccountsType        string      `json:"accounts_type,omitempty"`
	IncludePL           bool        `json:"include_pl,omitempty"`
	Financials          *Financials `json:"financials,omitempty"`
	// Computations are derived from Financials and are not accepted in input JSON.
	Computations *AccountsComputations `json:"-"`
	CT600        *CT600Data            `json:"ct600,omitempty"`

	// Companies House submission fields: target environment ("sandbox" or
	// "live"; defaults from the API key) and the explicit confirmation
	// string required to file live.
	Environment  string `json:"environment,omitempty"`
	Confirmation string `json:"confirmation,omitempty"`

	ProductID string `json:"-"`
}

type FilingStatusResponse struct {
	FilingID          string `json:"filing_id"`
	FilingType        string `json:"filing_type"`
	CompanyNumber     string `json:"company_number"`
	CompanyName       string `json:"company_name"`
	Status            string `json:"status"`
	Environment       string `json:"environment,omitempty"`
	HMRCStatus        string `json:"hmrc_status,omitempty"`
	HMRCCorrelationID string `json:"hmrc_correlation_id,omitempty"`
	// CHSubmissionID is the S00001-form identifier of a Companies House
	// submission. CHStatus is the status Companies House last reported for it.
	// Both are set only on ch_accounts filings.

	CHSubmissionID string `json:"ch_submission_id,omitempty"`
	CHStatus       string `json:"ch_status,omitempty"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`

	// DraftData carries the stored request snapshot for DRAFT filings so a
	// client can resume editing; omitted for submitted filings.
	DraftData json.RawMessage `json:"draft_data,omitempty" swaggertype:"object"`

	// SubmittedData carries the stored request snapshot (credentials
	// stripped) for filings that reached HMRC, so the exact return can be
	// re-rendered for viewing or printing later; omitted for drafts.
	SubmittedData json.RawMessage `json:"submitted_data,omitempty" swaggertype:"object"`

	// HMRCResponse carries the raw/parsed GovTalk response (including error messages and details).
	HMRCResponse json.RawMessage `json:"hmrc_response,omitempty" swaggertype:"object"`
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

// DraftSavedResponse is the data payload of a draft save.
type DraftSavedResponse struct {
	FilingID string `json:"filing_id"`
	Status   string `json:"status"`
}

// FilingDeletedResponse is the data payload of a successful delete.
type FilingDeletedResponse struct {
	FilingID string `json:"filing_id"`
	Deleted  bool   `json:"deleted"`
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
