// Schema driving the wizard's "Tax return" step. Every field maps 1:1 to a
// key inside WebCT600Request.ct600 (see internal/models/ct600.go); box is the
// official CT600 box number printed next to the input.
//
// Tax-computed boxes (430–615 server-derived) are deliberately absent: HMRC
// takes those from the computation, not from user entry.
import type { CT600Data } from '@/lib/types'

export interface CtField {
  /** Path relative to the ct600 object, e.g. "income.income_tax_deducted". */
  path: string
  label: string
  type: 'number' | 'text' | 'bool' | 'date' | 'calc'
  box?: string
  hint?: string
  /** For type "calc": value = left − right, recomputed in the UI. */
  calc?: { left: string; right: string }
}

export interface CtSection {
  id: string
  title: string
  description: string
  fields: CtField[]
}

export const ctSections: CtSection[] = [
  {
    id: 'about_this_return',
    title: 'About this return',
    description: 'Background questions HMRC requires on every return.',
    fields: [
      { path: 'about_this_return.repayments_this_period', label: 'A repayment is due for this return period', type: 'bool', box: '40' },
      { path: 'about_this_return.making_more_than_one_return_now', label: 'Making more than one return for this company now', type: 'bool', box: '50' },
      { path: 'about_this_return.estimated_figures', label: 'This return contains estimated figures', type: 'bool', box: '55' },
      { path: 'about_this_return.company_part_of_group_not_small', label: 'Company part of a group that is not small', type: 'bool', box: '60' },
      { path: 'about_this_return.notice_of_disclosable_avoidance_schemes', label: 'Notice of disclosable avoidance schemes', type: 'bool', box: '65' },
      { path: 'about_this_return.compensating_adjustment_claimed', label: 'Compensating adjustment claimed', type: 'bool', box: '70' },
      { path: 'about_this_return.company_qualifies_for_sme_exemption', label: 'Company qualifies for SME exemption', type: 'bool', box: '75' },
    ],
  },
  {
    id: 'income',
    title: 'Income',
    description:
      'Income not already covered by the accounts figures you entered. Interest, dividends, annual payments and property income are entered on the Accounts step (income breakdown).',
    fields: [
      { path: 'income.banks_and_other_financial_concerns', label: 'Banks or other financial concern', type: 'bool', box: '150' },
      { path: 'income.net_of_carrying_back_deficit', label: 'Box 170 figure is net of carrying back a deficit from a later period', type: 'bool', box: '172' },
      { path: 'income.income_tax_deducted', label: 'Income tax deducted from income', type: 'number', box: '185' },
      { path: 'income.non_trading_gains_on_intangible_fixed_assets', label: 'Non-trading gains on intangible fixed assets', type: 'number', box: '195' },
      { path: 'income.tonnage_tax_profits', label: 'Tonnage tax profits', type: 'number', box: '200' },
      { path: 'income.income_not_under_any_other_heading', label: 'Income not under any other heading', type: 'number', box: '205' },
    ],
  },
  {
    id: 'chargeable_gains',
    title: 'Chargeable gains',
    description: 'Only for disposals of chargeable assets in this period.',
    fields: [
      { path: 'chargeable_gains.gross_chargeable_gains', label: 'Gross chargeable gains', type: 'number', box: '210' },
      { path: 'chargeable_gains.allowable_losses_including_brought_forward', label: 'Allowable losses (incl. brought forward)', type: 'number', box: '215' },
      {
        path: 'chargeable_gains.net_chargeable_gains',
        label: 'Net chargeable gains',
        type: 'calc',
        box: '220',
        calc: {
          left: 'chargeable_gains.gross_chargeable_gains',
          right: 'chargeable_gains.allowable_losses_including_brought_forward',
        },
        hint: 'Calculated automatically: box 210 less box 215.',
      },
    ],
  },
  {
    id: 'deductions_and_reliefs',
    title: 'Deductions and reliefs',
    description: 'Reliefs claimed against total profits.',
    fields: [
      { path: 'deductions_and_reliefs.losses_brought_forward_against_investment_income', label: 'Losses brought forward against investment income', type: 'number', box: '225' },
      { path: 'deductions_and_reliefs.non_trade_deficits_brought_forward', label: 'Non-trade deficits brought forward', type: 'number', box: '230' },
      { path: 'deductions_and_reliefs.management_expenses', label: 'Management expenses', type: 'number', box: '245' },
      { path: 'deductions_and_reliefs.qualifying_donations', label: 'Qualifying charitable donations', type: 'number', box: '305' },
      { path: 'deductions_and_reliefs.group_relief', label: 'Group relief (current period)', type: 'number', box: '310' },
      { path: 'deductions_and_reliefs.group_relief_for_carried_forward_losses', label: 'Group relief for carried-forward losses', type: 'number', box: '312' },
    ],
  },
  {
    id: 'capital_allowances',
    title: 'Capital allowances',
    description: 'Allowances claimed on equipment, vehicles and buildings.',
    fields: [
      { path: 'capital_allowances.annual_investment_allowance', label: 'Annual investment allowance', type: 'number', box: '690' },
      { path: 'capital_allowances.machinery_and_plant_main_pool', label: 'Machinery and plant — main pool', type: 'number', box: '705' },
      { path: 'capital_allowances.machinery_and_plant_special_rate_pool', label: 'Machinery and plant — special rate pool', type: 'number', box: '695' },
      { path: 'capital_allowances.structures_and_buildings', label: 'Structures and buildings allowance', type: 'number', box: '711' },
      { path: 'capital_allowances.electric_charge_points', label: 'Electric charge-point allowance', type: 'number', box: '713' },
      { path: 'capital_allowances.zero_emissions_goods_vehicles', label: 'Zero-emission goods vehicles allowance', type: 'number', box: '723' },
      { path: 'capital_allowances.zero_emissions_cars', label: 'Zero-emission cars allowance', type: 'number', box: '726' },
      { path: 'capital_allowances.business_premises_renovation', label: 'Business premises renovation allowance', type: 'number', box: '715' },
      { path: 'capital_allowances.other_allowances_and_charges', label: 'Other allowances and charges', type: 'number', box: '725' },
    ],
  },
  {
    id: 'losses',
    title: 'Losses',
    description: 'Trading and capital losses arising in this period.',
    fields: [
      { path: 'losses_deficits_and_excess_amounts.losses_of_trades_wholly_or_partly_in_uk', label: 'Losses of UK trades', type: 'number', box: '780' },
      { path: 'losses_deficits_and_excess_amounts.uk_property_business_losses_amount', label: 'UK property business losses', type: 'number', box: '805' },
      { path: 'losses_deficits_and_excess_amounts.capital_losses', label: 'Capital losses', type: 'number', box: '825' },
    ],
  },
  {
    id: 'reliefs_and_deductions',
    title: 'Further reliefs and deductions',
    description: 'Less common reliefs expressed in monetary terms.',
    fields: [
      { path: 'reliefs_and_deductions.double_taxation_relief', label: 'Double taxation relief', type: 'number', box: '450' },
      { path: 'reliefs_and_deductions.community_investment_relief', label: 'Community investment relief', type: 'number', box: '445' },
      { path: 'reliefs_and_deductions.advance_corporation_tax', label: 'Advance corporation tax', type: 'number', box: '465' },
      { path: 'reliefs_and_deductions.cjrs_and_job_support_scheme_received', label: 'Coronavirus scheme support received', type: 'number', box: '471' },
    ],
  },
  {
    id: 'tax_calculation',
    title: 'Tax calculation',
    description: 'Questions that determine how the computation charges your profits.',
    fields: [
      {
        path: 'extra_fields.charging_at_small_profit_rate_or_marginal_relief',
        label: 'Company is chargeable at the small profits rate or entitled to marginal relief',
        type: 'bool',
        box: '329',
      },
    ],
  },
  {
    id: 'tax_reconciliation',
    title: 'Tax reconciliation',
    description: 'Tax already paid or deducted — reduces the amount payable.',
    fields: [
      { path: 'tax_reconciliation.tax_already_paid', label: 'Corporation tax already paid for this period', type: 'number', box: '595', hint: 'Quarterly instalments or payments on account.' },
      { path: 'tax_reconciliation.income_tax_deducted_from_gross_income', label: 'Income tax deducted at source', type: 'number', box: '515' },
      { path: 'tax_reconciliation.income_tax_repayable_to_company', label: 'Income tax repayable to the company', type: 'number', box: '520' },
      { path: 'tax_reconciliation.coronavirus_support_schemes_overpayment_now_due', label: 'Coronavirus support schemes overpayment now due', type: 'number', box: '526' },
    ],
  },
  {
    id: 'indicators',
    title: 'Company indicators',
    description: 'Yes/no questions used to identify returns needing extra checks.',
    fields: [
      { path: 'indicators.export_yes_goods', label: 'Exports — goods', type: 'bool', box: '616' },
      { path: 'indicators.export_yes_services', label: 'Exports — services', type: 'bool', box: '617' },
      { path: 'indicators.number_of_51_percent_group_companies', label: 'Number of 51% group companies', type: 'number', box: '625' },
      { path: 'indicators.within_a_group_payments_arrangement', label: 'Within a group payments arrangement', type: 'bool', box: '635' },
    ],
  },
  {
    id: 'repayments',
    title: 'Repayments',
    description: 'Repayment amounts and notices.',
    fields: [
      { path: 'overpayments_and_repayments.small_repayments', label: 'Do not repay sums of this amount or less', type: 'number', box: '860', hint: 'Read the overpayments and repayments section of the Company Tax Return Guide before entering an amount.' },
      { path: 'overpayments_and_repayments.repayment_of_corporation_tax', label: 'Corporation tax repayable', type: 'number', box: '865' },
      { path: 'overpayments_and_repayments.joint_notice_attached', label: 'Joint notice of attachment attached', type: 'bool', box: '905' },
    ],
  },
  {
    id: 'bank_details',
    title: 'Bank details (for a person to whom a repayment is to be made)',
    description: "The account HMRC should pay any repayment into.",
    fields: [
      { path: 'overpayments_and_repayments.bank_details.bank_name', label: 'Name of bank or building society', type: 'text', box: '920' },
      { path: 'overpayments_and_repayments.bank_details.branch_sort_code', label: 'Branch sort code', type: 'text', box: '925' },
      { path: 'overpayments_and_repayments.bank_details.account_number', label: 'Account number', type: 'text', box: '930' },
      { path: 'overpayments_and_repayments.bank_details.name_of_account', label: 'Name of account', type: 'text', box: '935' },
      { path: 'overpayments_and_repayments.bank_details.building_society_reference', label: 'Building society reference (roll number)', type: 'text', box: '940' },
    ],
  },
  {
    id: 'nominee_authority',
    title: 'Payments to a person other than the company',
    description: 'Complete only if you want the repayment made to someone other than the company.',
    fields: [
      { path: 'overpayments_and_repayments.nominated_person_status', label: 'Authority status (e.g. Director, Company Secretary)', type: 'text', box: '945' },
      { path: 'overpayments_and_repayments.nominated_person_name', label: 'Nominated person name', type: 'text', box: '955', hint: 'Only required when requesting a repayment to an external account.' },
      { path: 'overpayments_and_repayments.nominated_person_address', label: 'Nominated person address', type: 'text', box: '960' },
      { path: 'overpayments_and_repayments.nominated_person_reference', label: 'Nominee reference (optional)', type: 'text', box: '965' },
    ],
  },
]

export interface SupplementaryPageDef {
  key: string
  label: string
  box: string
}

/** Supplementary pages this service cannot file; ticking one blocks submission. */
export const supplementaryPages: SupplementaryPageDef[] = [
  { key: 'ct600_a', label: 'CT600A — Loans and arrangements to participators by close companies', box: '95' },
  { key: 'ct600_p', label: 'CT600P — Creative industries', box: '96' },
  { key: 'ct600_b', label: 'CT600B — CFCs, foreign PE exemptions, hybrid and other mismatches', box: '100' },
  { key: 'ct600_c', label: 'CT600C — Group and consortium', box: '105' },
  { key: 'ct600_d', label: 'CT600D — Insurance', box: '110' },
  { key: 'ct600_e', label: 'CT600E — Charities and Community Amateur Sports Clubs', box: '115' },
  { key: 'ct600_f', label: 'CT600F — Tonnage tax', box: '120' },
  { key: 'ct600_g', label: 'CT600G — Northern Ireland', box: '125' },
  { key: 'ct600_h', label: 'CT600H — Cross-border royalties', box: '130' },
  { key: 'ct600_i', label: 'CT600I — Supplementary charge in respect of ring fence trades', box: '135' },
  { key: 'ct600_j', label: 'CT600J — Disclosure of Tax Avoidance Schemes', box: '140' },
  { key: 'ct600_k', label: 'CT600K — Restitution tax', box: '141' },
  { key: 'ct600_l', label: 'CT600L — Research and Development', box: '142' },
  { key: 'ct600_m', label: 'CT600M — Freeports and Investment Zones', box: '143' },
  { key: 'ct600_n', label: 'CT600N — Residential Property Developer Tax', box: '144' },
]


function toNumber(value: string): number | undefined {
  const trimmed = value.trim()
  if (trimmed === '') return undefined
  const parsed = Number(trimmed)
  return Number.isFinite(parsed) ? parsed : undefined
}

/**
 * Assembles the nested ct600 request object from the wizard's flat stores:
 * `values` holds text/number inputs keyed by field path, `flags` the booleans,
 * `declarationDate` the declaration date (box 980).
 */
export function buildCt600(
  values: Record<string, string>,
  flags: Record<string, boolean>,
  companyName: string,
  declarationDate: string,
): CT600Data {
  const data: CT600Data = {}

  const setAt = (obj: Record<string, unknown>, segments: string[], val: unknown) => {
    let node = obj
    for (let i = 0; i < segments.length - 1; i += 1) {
      const seg = segments[i]
      if (typeof node[seg] !== 'object' || node[seg] === null) node[seg] = {}
      node = node[seg] as Record<string, unknown>
    }
    node[segments[segments.length - 1]] = val
  }

  const add = (field: CtField) => {
    const segments = field.path.split('.')
    if (field.type === 'bool') {
      if (flags[field.path]) setAt(data as Record<string, unknown>, segments, true)
      return
    }
    if (field.type === 'calc' && field.calc) {
      const left = toNumber(values[field.calc.left] ?? '')
      const right = toNumber(values[field.calc.right] ?? '')
      if (left === undefined && right === undefined) return
      const result = Math.round(((left ?? 0) - (right ?? 0)) * 100) / 100
      setAt(data as Record<string, unknown>, segments, result)
      return
    }
    const raw = values[field.path]?.trim() ?? ''
    if (raw === '') return
    setAt(data as Record<string, unknown>, segments, field.type === 'number' ? toNumber(raw) : raw)
  }

  for (const section of ctSections) section.fields.forEach(add)

  // Company name (box 1) comes from the saved company. Only one company type
  // is supported, so the HMRC company type code is always "0".
  data.company_info = {
    ...(companyName.trim() !== '' ? { company_name: companyName.trim() } : {}),
    type_of_company: '0',
  }
  if (declarationDate.trim() !== '') {
    data.declaration = { ...data.declaration, date: declarationDate.trim() }
  }
  const declarationName = values['declaration.name']?.trim() ?? ''
  if (declarationName !== '') {
    data.declaration = { ...data.declaration, name: declarationName }
  }

  // Supplementary pages: only ticked flags are sent so the validator can
  // refuse them explicitly.
  const pages: Record<string, boolean> = {}
  let anyPage = false
  for (const page of supplementaryPages) {
    if (flags[`supplementary.${page.key}`]) {
      pages[page.key] = true
      anyPage = true
    }
  }
  if (anyPage) {
    data.about_this_return = { ...data.about_this_return, supplementary_pages: pages }
  }

  return data
}

export function hasFinancialValue(values: Record<string, string>): boolean {
  return Object.values(values).some((v) => v.trim() !== '')
}
