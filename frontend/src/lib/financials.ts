// Field metadata driving the wizard's financial inputs. Every field maps 1:1
// to a CT600Request financials key from the API contract.

export interface NumberFieldDef {
  key: string
  label: string
  hint?: string
}

export const profitAndLossFields: NumberFieldDef[] = [
  { key: 'turnover', label: 'Turnover' },
  { key: 'cost_of_sales', label: 'Cost of sales' },
  { key: 'staff_costs', label: 'Staff costs' },
  { key: 'depreciation', label: 'Depreciation' },
  { key: 'other_operating_expenses', label: 'Other operating expenses' },
  { key: 'other_income', label: 'Other income' },
  { key: 'tax_charge', label: 'Tax charge', hint: 'Corporation tax charge for the period' },
]

// Expense lines rendered in the computations section of the accounts. Maps 1:1
// to financials.expenses on CT600Request.
export const expenseBreakdownFields: NumberFieldDef[] = [
  { key: 'directors_pension', label: "Directors' pension" },
  { key: 'directors_remuneration', label: "Directors' remuneration" },
  { key: 'bank_charges', label: 'Bank, credit card and other financial charges' },
  { key: 'insurance', label: 'Insurance' },
  { key: 'travel_subsistence', label: 'Travel and subsistence' },
  { key: 'admin_expenses', label: 'Administration and office expenses' },
  { key: 'sundry_expenses', label: 'Sundry expenses' },
]

// Income lines rendered in the computations section of the accounts. Maps 1:1
export const incomeBreakdownFields: NumberFieldDef[] = [
  { key: 'bank_building_society_interest', label: 'Bank and building society interest', hint: 'Feeds CT600 box 170' },
  { key: 'other_interest_received', label: 'Other interest received', hint: 'Feeds CT600 box 170' },
  { key: 'uk_dividends_received', label: 'UK dividends received (franked investment income)', hint: 'Feeds CT600 box 620' },
  { key: 'overseas_dividends_non_exempt', label: 'Overseas dividends (non-exempt)', hint: 'Feeds CT600 box 180' },
  { key: 'annual_payments_not_otherwise_charged', label: 'Annual payments not otherwise charged', hint: 'Feeds CT600 box 175' },
  { key: 'uk_property_business_income', label: 'UK property business income', hint: 'Feeds CT600 box 190' },
  { key: 'sundry_other_income', label: 'Sundry other income', hint: 'Any other income not listed above' },
]

export const balanceSheetFields: NumberFieldDef[] = [
  { key: 'fixed_assets', label: 'Fixed assets' },
  { key: 'current_assets', label: 'Current assets' },
  { key: 'creditors_within_one_year', label: 'Creditors due within one year' },
  { key: 'creditors_after_one_year', label: 'Creditors due after more than one year' },
  { key: 'share_capital', label: 'Called-up share capital' },
  { key: 'members_capital', label: "Members' capital" },
  { key: 'profit_and_loss_account', label: 'Profit and loss account (reserves)' },
]

export const declarantStatuses = ['Director', 'Company Secretary', 'Officer', 'Authorised Agent']
