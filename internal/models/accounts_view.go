package models

// AccountsView is the presentation model used to render the combined
// accounts / computations / CT600 HTML template.  All derived totals and
// date-format variants are pre-computed by BuildAccountsView so the template
// itself stays logic-free.
type AccountsView struct {
	CompanyName                    string             `json:"company_name"`
	CompanyNumber                  string             `json:"company_number"`
	UTR                            string             `json:"utr"`
	FiledAt                        string             `json:"filed_at,omitempty"`
	IsDraft                        bool               `json:"is_draft,omitempty"`
	Address                        *Address           `json:"address,omitempty"`
	PrincipalActivities            string             `json:"principal_activities"`
	IsDormant                      bool               `json:"is_dormant"`
	IsPartnerInFirm                bool               `json:"is_partner_in_firm"`
	DirectorName                   string             `json:"director_name"`
	DirectorStatus                 string             `json:"director_status"`
	DeclarationDate                string             `json:"declaration_date"`
	ApprovalDate                   string             `json:"approval_date"`
	Dates                          AccountsDateFields `json:"dates"`
	PL                             PLView             `json:"pl"`
	PLPrior                        PLView             `json:"pl_prior"`
	BS                             BSView             `json:"bs"`
	BSPrior                        BSView             `json:"bs_prior"`
	AverageEmployees               int                `json:"average_employees"`
	OffBalanceSheetDisclosure      string             `json:"off_balance_sheet_disclosure"`
	Comp                           ComputationsView   `json:"comp"`
	CT600                          *CT600Data         `json:"ct600,omitempty"`
	IncludePL                      bool               `json:"include_pl"`
	ProductID                      string             `json:"product_id"`
	IncludeComputationMeasurements bool               `json:"include_computation_measurements"`

	// CompTaxonomyNamespace and CompTaxonomyEntryPoint identify the HMRC
	// Corporation Tax computation taxonomy this return references, chosen from
	// the accounting period end date (see ComputationTaxonomyFor). Not exposed
	// in the API: they exist only for the rendering templates.
	CompTaxonomyNamespace  string `json:"-"`
	CompTaxonomyEntryPoint string `json:"-"`
}

// AccountsDateFields carries every date-format variant that the template needs.
type AccountsDateFields struct {
	PeriodStart      string `json:"period_start"`
	PeriodEnd        string `json:"period_end"`
	PriorYearStart   string `json:"prior_year_start"`
	PriorYearEnd     string `json:"prior_year_end"`
	PeriodStartShort string `json:"period_start_short"`
	PeriodEndShort   string `json:"period_end_short"`
	PeriodStartLong  string `json:"period_start_long"`
	PeriodEndLong    string `json:"period_end_long"`
	PeriodEndEN      string `json:"period_end_en"`
	PeriodStartSlash string `json:"period_start_slash"`
	PeriodEndSlash   string `json:"period_end_slash"`
	PeriodStartCT600 string `json:"period_start_ct600"`
	PeriodEndCT600   string `json:"period_end_ct600"`
	CurrentYear      string `json:"current_year"`
	PriorYear        string `json:"prior_year"`
}

type PLView struct {
	Turnover               float64 `json:"turnover"`
	OtherIncome            float64 `json:"other_income"`
	StaffCosts             float64 `json:"staff_costs"`
	OtherOperatingExpenses float64 `json:"other_operating_expenses"`
	TaxCharge              float64 `json:"tax_charge"`
	ProfitForPeriod        float64 `json:"profit_for_period"`
}

type BSView struct {
	FixedAssets            float64 `json:"fixed_assets"`
	CurrentAssets          float64 `json:"current_assets"`
	CreditorsWithinOneYear float64 `json:"creditors_within_one_year"`
	NetCurrentAssets       float64 `json:"net_current_assets"`
	TotalNetAssets         float64 `json:"total_net_assets"`
	TotalEquity            float64 `json:"total_equity"`
}

type ComputationsView struct {
	GrossProfit                                    float64 `json:"gross_profit"`
	InterestReceived                               float64 `json:"interest_received"`
	OtherInterestReceived                          float64 `json:"other_interest_received"`
	DividendsReceived                              float64 `json:"dividends_received"`
	DirectorsPension                               float64 `json:"directors_pension"`
	DirectorsRemuneration                          float64 `json:"directors_remuneration"`
	BankCharges                                    float64 `json:"bank_charges"`
	Insurance                                      float64 `json:"insurance"`
	TravelSubsistence                              float64 `json:"travel_subsistence"`
	AdminExpenses                                  float64 `json:"admin_expenses"`
	SundryExpenses                                 float64 `json:"sundry_expenses"`
	TotalExpenses                                  float64 `json:"total_expenses"`
	ProfitBeforeTax                                float64 `json:"profit_before_tax"`
	LossOnSaleOfFixedAssets                        float64 `json:"loss_on_sale_of_fixed_assets"`
	NonTradeInterestReceived                       float64 `json:"non_trade_interest_received"`
	NetCapitalAllowances                           float64 `json:"net_capital_allowances"`
	AdjustedTradingProfit                          float64 `json:"adjusted_trading_profit"`
	NetTradingProfits                              float64 `json:"net_trading_profits"`                 // 155
	TradingLossesBroughtForward                    float64 `json:"trading_losses_brought_forward"`      // 160
	NetTradingProfitsAfterLosses                   float64 `json:"net_trading_profits_after_losses"`    // 165
	ProfitsFromNonTradingLoan                      float64 `json:"profits_from_non_trading_loan"`       // 170
	OtherIncomeBoxes                               float64 `json:"other_income_boxes"`                  // 175+180+185+190+195+200+205
	NetChargeableGains                             float64 `json:"net_chargeable_gains"`                // 220
	LossesBroughtForwardAgainstInvestmentIncome    float64 `json:"losses_against_investment_income"`    // 225
	NonTradeDeficitsBroughtForward                 float64 `json:"non_trade_deficits_brought_forward"`  // 230
	ProfitsBeforeOtherDeductions                   float64 `json:"profits_before_other_deductions"`     // 235
	QualifyingDonations                            float64 `json:"qualifying_donations"`                // 305
	TotalOfDeductionsAndReliefs                    float64 `json:"total_of_deductions_and_reliefs"`     // 295
	ProfitsBeforeQualifyingDonationsAndGroupRelief float64 `json:"profits_before_qualifying_donations"` // 300
	TotalProfitsChargeable                         float64 `json:"total_profits_chargeable"`            // 315
}
