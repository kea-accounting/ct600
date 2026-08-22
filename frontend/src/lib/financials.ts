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
