// API types derived from docs/web-api-contract.md (authoritative).

export interface ApiErrorBody {
  code: string
  message: string
  /** Field-level findings when code is "validation_error". */
  issues?: FieldIssue[]
}

export interface Envelope<T> {
  success: boolean
  data?: T
  error?: ApiErrorBody
  request_id?: string
}

export interface User {
  id: string
  email: string
  first_name: string
  last_name: string
}

export interface Organization {
  id: string
}

export interface AuthMe {
  user: User
  organization: Organization
  /** WorkOS feature-flag slugs enabled for this session. */
  feature_flags?: string[]
}

export interface LogoutResult {
  logout_url?: string
}

export interface CompanyAddress {
  line1?: string
  line2?: string
  line3?: string
  city?: string
  postal_code?: string
}

export interface Company {
  id: string
  company_number: string
  company_name: string
  utr?: string
  address?: CompanyAddress
  principal_activities?: string
  created_at: string
}

export interface CreateCompanyRequest {
  company_number: string
  company_name?: string
  utr?: string
  address?: CompanyAddress
  principal_activities?: string
}

/** All figures number-or-null per contract. */
export interface PriorYear {
  fixed_assets?: number
  current_assets?: number
  creditors_within_one_year?: number
  creditors_after_one_year?: number
  share_capital?: number
  members_capital?: number
  profit_and_loss_account?: number
  turnover?: number
  profit_before_tax?: number
  other_income?: number
  staff_costs?: number
  other_operating_expenses?: number
  tax_charge?: number
  profit_for_period?: number
}

export interface PrefillResult {
  company_name: string
  address?: CompanyAddress
  principal_activities?: string
  prior_year?: PriorYear
  period?: Period
}

export type Environment = 'sandbox' | 'live'

export type FilingStatus =
  | 'DRAFT'
  | 'PENDING'
  | 'TRANSMITTING'
  | 'POLLING'
  | 'ACCEPTED'
  | 'REJECTED'

export interface DraftSaveResult {
  filing_id: string
  status: string
}

export interface Period {
  start: string
  end: string
}

export interface Credentials {
  government_gateway_id: string
  government_gateway_password: string
}

export interface Declarant {
  /** Box 970 — optional; HMRC falls back to "Company Director" when blank. */
  name?: string
  status: string
}

export interface ProfitAndLoss {
  turnover?: number
  cost_of_sales?: number
  staff_costs?: number
  depreciation?: number
  tax_charge?: number
}

export interface BalanceSheet {
  fixed_assets?: number
  current_assets?: number
  creditors_within_one_year?: number
  creditors_after_one_year?: number
  share_capital?: number
  members_capital?: number
  profit_and_loss_account?: number
  prior_year?: PriorYear
}

export interface ExpenseBreakdown {
  directors_pension?: number
  directors_remuneration?: number
  bank_charges?: number
  insurance?: number
  travel_subsistence?: number
  admin_expenses?: number
  sundry_expenses?: number
}

export interface IncomeBreakdown {
  bank_building_society_interest?: number
  other_interest_received?: number
  uk_dividends_received?: number
  overseas_dividends_non_exempt?: number
  annual_payments_not_otherwise_charged?: number
  uk_property_business_income?: number
  sundry_other_income?: number
}

export interface Financials {
  profit_and_loss?: ProfitAndLoss
  expenses?: ExpenseBreakdown
  income_breakdown?: IncomeBreakdown
  balance_sheet?: BalanceSheet
  average_employees?: number
}

export interface CT600Request {
  company_number: string
  utr: string
  period: Period
  credentials: Credentials
  declarant?: Declarant
  address?: CompanyAddress
  principal_activities?: string
  dry_run?: boolean
  first_year?: boolean
  accounts_type?: string
  financials?: Financials
  /** Full CT600 form data; see lib/ct600-form.ts for the wizard's schema. */
  ct600?: CT600Data
}

// --- CT600 form sections (mirrors internal/models/ct600.go) ---------------

export interface CompanyInfo {
  company_name?: string
  type_of_company?: string
}

export interface SupplementaryPages {
  ct600_a?: boolean
  ct600_b?: boolean
  ct600_c?: boolean
  ct600_d?: boolean
  ct600_e?: boolean
  ct600_f?: boolean
  ct600_g?: boolean
  ct600_h?: boolean
  ct600_i?: boolean
  ct600_j?: boolean
  ct600_k?: boolean
  ct600_l?: boolean
  ct600_m?: boolean
  ct600_n?: boolean
  ct600_p?: boolean
}

export interface AboutThisReturn {
  repayments_this_period?: boolean
  making_more_than_one_return_now?: boolean
  estimated_figures?: boolean
  company_part_of_group_not_small?: boolean
  notice_of_disclosable_avoidance_schemes?: boolean
  compensating_adjustment_claimed?: boolean
  company_qualifies_for_sme_exemption?: boolean
  attached_accounts_and_computations_for_this_period?: boolean
  attached_accounts_and_computations_for_different_period?: boolean
  reason_for_not_attaching_accounts?: string
  supplementary_pages?: SupplementaryPages
}

export interface Income {
  banks_and_other_financial_concerns?: boolean
  net_of_carrying_back_deficit?: boolean
  annual_payments_not_otherwise_charged?: number
  non_exempt_dividends_from_non_uk_resident?: number
  income_tax_deducted?: number
  non_trading_gains_on_intangible_fixed_assets?: number
  tonnage_tax_profits?: number
  income_not_under_any_other_heading?: number
}

export interface ChargeableGains {
  gross_chargeable_gains?: number
  allowable_losses_including_brought_forward?: number
  net_chargeable_gains?: number
}

export interface DeductionsAndReliefs {
  losses_brought_forward_against_investment_income?: number
  non_trade_deficits_brought_forward?: number
  losses_on_unquoted_shares?: number
  management_expenses?: number
  capital_allowances_for_management?: number
  non_trade_deficits_for_this_period?: number
  carried_forward_non_trade_deficits?: number
  non_trading_losses_on_intangible_fixed_assets?: number
  trading_losses_of_this_or_later_period?: number
  amounts_carried_back_from_later_periods_included?: boolean
  trading_losses_carried_forward?: number
  non_trade_capital_allowances?: number
  qualifying_donations?: number
  group_relief?: number
  group_relief_for_carried_forward_losses?: number
}

export interface ReliefsAndDeductions {
  community_investment_relief?: number
  double_taxation_relief?: number
  underlying_rate_relief_claim?: boolean
  amount_carried_back_from_later_period?: boolean
  advance_corporation_tax?: number
  cjrs_and_job_support_scheme_received?: number
  cjrs_and_job_support_scheme_entitlement?: number
  cjrs_overpayment_already_assessed?: number
  other_coronavirus_overpayments?: number
}

export interface TaxReconciliation {
  tax_payable_on_loans_to_participators?: number
  completed_box_a70?: boolean
  cfc_tax_payable?: number
  bank_levy_payable?: number
  bank_surcharge_payable?: number
  cfc_tax_and_bank_levy_payable?: number
  supplementary_charge_payable?: number
  income_tax_deducted_from_gross_income?: number
  income_tax_repayable_to_company?: number
  self_assessment_before_restitution_and_coronavirus?: number
  coronavirus_support_schemes_overpayment_now_due?: number
  restitution_tax?: number
  research_and_development_credit?: number
  creative_tax_credit?: number
  total_of_r_and_d_credit_and_creative_tax_credit?: number
  tax_already_paid?: number
}

export interface Indicators {
  export_yes_goods?: boolean
  export_yes_services?: boolean
  export_no_neither?: boolean
  franked_investment_income?: number
  number_of_51_percent_group_companies?: number
  within_a_group_payments_arrangement?: boolean
}

export interface CapitalAllowances {
  annual_investment_allowance?: number
  machinery_and_plant_main_pool?: number
  machinery_and_plant_special_rate_pool?: number
  structures_and_buildings?: number
  electric_charge_points?: number
  enterprise_zones?: number
  zero_emissions_goods_vehicles?: number
  zero_emissions_cars?: number
  business_premises_renovation?: number
  other_allowances_and_charges?: number
}

export interface LossesDeficitsAndExcessAmounts {
  losses_of_trades_wholly_or_partly_in_uk?: number
  uk_property_business_losses_amount?: number
  capital_losses?: number
}

export interface BankDetails {
  bank_name?: string
  branch_sort_code?: string
  account_number?: string
  name_of_account?: string
  building_society_reference?: string
}

export interface OverpaymentsAndRepayments {
  small_repayments?: number
  repayment_of_corporation_tax?: number
  joint_notice_attached?: boolean
  bank_details?: BankDetails
  nominated_person_status?: string
  nominated_person_name?: string
  nominated_person_address?: string
  nominated_person_reference?: string
}

export interface Declaration {
  company_name?: string
  /** Box 975 — name of the person making the declaration. */
  name?: string
  date?: string
}

export interface CT600Data {
  company_info?: CompanyInfo
  about_this_return?: AboutThisReturn
  income?: Income
  chargeable_gains?: ChargeableGains
  deductions_and_reliefs?: DeductionsAndReliefs
  reliefs_and_deductions?: ReliefsAndDeductions
  tax_reconciliation?: TaxReconciliation
  indicators?: Indicators
  capital_allowances?: CapitalAllowances
  losses_deficits_and_excess_amounts?: LossesDeficitsAndExcessAmounts
  overpayments_and_repayments?: OverpaymentsAndRepayments
  extra_fields?: {
    /** Box 329 — small profits rate or marginal relief. */
    charging_at_small_profit_rate_or_marginal_relief?: boolean
  }
  declaration?: Declaration
}

/** A validation finding from POST /filings/ct600 (code validation_error or dry-run warnings). */
export interface FieldIssue {
  field: string
  box?: string
  message: string
}

export interface WebCT600Request extends CT600Request {
  company_id: string
  environment: Environment
  /** REQUIRED when environment === "live", must be the literal "FILE_LIVE". */
  confirmation?: 'FILE_LIVE'
}

export interface DryRunResult {
  dry_run: boolean
  validation: string
  filing_type: string
  /** Base64-encoded iXBRL XHTML document. */
  ixbrl: string
  /** Non-blocking plausibility findings. */
  warnings?: FieldIssue[]
}

export interface SubmitResult {
  filing_id: string
}

export interface FilingViewResult {
  filing_id: string
  filing_type: string
  /** Base64-encoded iXBRL XHTML document. */
  ixbrl: string
}

export interface GovTalkErrorItem {
  raised_by?: string
  number?: string
  type?: string
  message?: string
  location?: string
}

export interface HMRCResponse {
  header?: {
    message_details?: {
      correlation_id?: string
      poll_interval?: number
    }
  }
  gov_talk_details?: {
    gov_talk_errors?: {
      error?: GovTalkErrorItem[]
    }
  }
  body?: {
    error_response?: {
      errors?: GovTalkErrorItem[]
    }
  }
}

export interface Filing {
  filing_id: string
  filing_type: 'ct600'
  company_number: string
  company_name: string
  environment: Environment
  status: FilingStatus
  hmrc_status?: string
  hmrc_correlation_id?: string
  created_at: string
  updated_at: string
  /** Stored wizard snapshot; present only while status is DRAFT. */
  draft_data?: WebCT600Request
  /** Stored request snapshot for submitted filings. */
  submitted_data?: WebCT600Request
  /** Final raw/parsed GovTalk response received from HMRC. */
  hmrc_response?: HMRCResponse
}

export interface ApiKeyInfo {
  id: string
  name: string
  obfuscated_value: string
  created_at: string
  expires_at?: string
  last_used_at?: string
}

/** POST /keys response — `value` is shown exactly once. */
export interface ApiKeyCreated {
  id: string
  name: string
  value: string
}
