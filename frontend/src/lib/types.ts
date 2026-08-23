// API types derived from docs/web-api-contract.md (authoritative).

export interface ApiErrorBody {
  code: string
  message: string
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
  name: string
}

export interface AuthMe {
  user: User
  organization: Organization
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
  fixed_assets?: number | null
  current_assets?: number | null
  creditors_within_one_year?: number | null
  creditors_after_one_year?: number | null
  share_capital?: number | null
  members_capital?: number | null
  profit_and_loss_account?: number | null
  turnover?: number | null
  profit_before_tax?: number | null
  other_income?: number | null
  staff_costs?: number | null
  other_operating_expenses?: number | null
  tax_charge?: number | null
  profit_for_period?: number | null
}

export interface PrefillResult {
  company_name: string
  address?: CompanyAddress
  principal_activities?: string
  period_start?: string
  period_end?: string
  prior_year?: PriorYear
}

export type Environment = 'sandbox' | 'live'

export type FilingStatus =
  | 'PENDING'
  | 'TRANSMITTING'
  | 'POLLING'
  | 'ACCEPTED'
  | 'REJECTED'

export interface Period {
  start: string
  end: string
}

export interface Credentials {
  government_gateway_id: string
  government_gateway_password: string
  company_auth_code?: string
}

export interface Declarant {
  name: string
  status: string
}

export interface ProfitAndLoss {
  turnover?: number
  cost_of_sales?: number
  staff_costs?: number
  depreciation?: number
  other_operating_expenses?: number
  other_income?: number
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
}

export interface Financials {
  profit_and_loss?: ProfitAndLoss
  balance_sheet?: BalanceSheet
  average_employees?: number
}

export interface CT600Request {
  company_number: string
  utr: string
  period: Period
  credentials: Credentials
  declarant?: Declarant
  dry_run?: boolean
  first_year?: boolean
  accounts_type?: string
  financials?: Financials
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
}

export interface SubmitResult {
  filing_id: string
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
