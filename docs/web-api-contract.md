# Web App API Contract

Contract between the Go backend and the React frontend (same origin in production; Vite dev proxy in development). Every JSON response uses the envelope:

```json
{"success": true|false, "data": {...}, "error": {"code": "...", "message": "..."}, "request_id": "..."}
```

Error codes: `unauthenticated` (401), `forbidden` (403), `sandbox_not_enabled` (403, sandbox filing without the `sandbox-submissions` WorkOS feature flag), `not_found` (404), `invalid_request` (400), `live_confirmation_required` (400), `payment_required` (402), `render_error`/`tax_calculation_error` (500), `db_unavailable` (503).

Auth: httpOnly cookie session (`kea_session`). 401 on any protected route without it. No bearer tokens for web routes.

## Auth

| Method | Path | Notes |
|---|---|---|
| GET | `/auth/login?screen_hint=sign-in\|sign-up` | Browser navigation (not fetch). 302 → WorkOS hosted AuthKit. |
| GET | `/auth/callback` | Backend-only. Ends with 302 → `/` on success, `/login?error=auth_failed` on failure. |
| GET | `/auth/me` | `data: {user: {id, email, first_name, last_name}, organization: {id}, feature_flags: string[]}`. Names may be empty strings when WorkOS has no profile name. `feature_flags` carries the WorkOS flag slugs enabled for the session (empty array when none). 401 when signed out. |
| POST | `/auth/logout` | Ends session. `data: {}`. |

## Companies

| Method | Path | Body / Notes |
|---|---|---|
| GET | `/api/v1/companies` | `data: {companies: [Company]}` |
| POST | `/api/v1/companies` | `{company_number, company_name?, utr?, address?, principal_activities?}` → 201 `data: Company`. Name/address optional: backend prefills from Companies House when absent. |
| GET | `/api/v1/companies/{id}` | `data: Company` |
| DELETE | `/api/v1/companies/{id}` | 204, empty body. |
| POST | `/api/v1/companies/prefill` | `{company_number}` → `data: {company_name, address?, principal_activities?, prior_year?, period?: {start, end}}` |

```ts
type Company = {
  id: string;               // uuid
  company_number: string;   // 8 chars
  company_name: string;
  utr?: string;             // 10 digits
  address?: { line1?, line2?, line3?, city?, postal_code? };
  principal_activities?: string;
  created_at: string;       // RFC3339
}
type PriorYear = { fixed_assets?, current_assets?, creditors_within_one_year?, creditors_after_one_year?,
  share_capital?, members_capital?, profit_and_loss_account?, turnover?, profit_before_tax?,
  other_income?, staff_costs?, other_operating_expenses?, tax_charge?, profit_for_period? } // all number|null
```

**Idempotency-Key is required on every POST except `/auth/*` routes and dry-run bodies** — include it on `POST /api/v1/companies` and `POST /api/v1/keys` too (any UUID).

## Filings (CT600)

`POST /api/v1/filings/ct600` — the one submission endpoint for the web app. Body = the existing `CT600Request` plus two fields:

```ts
type WebCT600Request = CT600Request & {
  company_id: string;                  // Company.id
  environment: "sandbox" | "live";     // per-filing; default "sandbox"; sandbox requires the "sandbox-submissions" feature flag
  confirmation?: "FILE_LIVE";          // REQUIRED when environment=="live" else 400 live_confirmation_required
}
```

`environment: "sandbox"` is only accepted when the session's WorkOS feature flags include `sandbox-submissions`; otherwise the request fails 403 `sandbox_not_enabled`.

`CT600Request`: `{company_number, utr, period: {start, end}, credentials: {government_gateway_id, government_gateway_password}, declarant?: {name, status}, dry_run?, first_year?, accounts_type?, financials?, ct600?}`.

`financials.profit_and_loss?`: `{turnover?, cost_of_sales?, staff_costs?, depreciation?, tax_charge?}` (all number). There is **no** `other_income` or `other_operating_expenses` input: accounts "Other income" and the tax computation derive it by summing `financials.income_breakdown`; "Other charges" derives by summing `financials.expenses`.

`financials.expenses?`: `{directors_pension?, directors_remuneration?, bank_charges?, insurance?, travel_subsistence?, admin_expenses?, sundry_expenses?}` (all number). Explicit expense breakdown rendered in the computations section of the accounts; `total_expenses` is computed as their sum. Not derived from `profit_and_loss.staff_costs` or property income.

**Validation (hard block).** Every request runs `ValidateCT600` before rendering. Failures return 400:

```json
{"success": false, "error": {"code": "validation_error",
  "message": "Filing failed validation with N error(s)",
  "issues": [{"field": "ct600.declaration.date", "box": "980", "message": "..."}]}}
```

`field` is the JSON path of the offending input (usable as a DOM id suffix for deep-linking), `box` is the official CT600 box number when applicable. Required: company_number; 10-digit UTR; valid ordered period dates; declarant name+status; declaration date (box 980); P&L turnover and at least one balance-sheet figure; Government Gateway credentials on real submissions only (dry runs skip the credential check). Nominated person name and address (boxes 955/960) live in the repayments and bank details section and are required only when a repayment to an external account is requested (any bank detail supplied). Ticked supplementary pages (boxes 95–144, incl. 96) hard-fail: this service files the core CT600 only. Warnings (balance-sheet mismatch, turnover > £632k / balance sheet total > £316k micro-entity thresholds, periods over 12 months, box-220 arithmetic) never block; dry-run responses carry them in `data.warnings`.

- **Dry run**: `dry_run: true` → 200 `data: {dry_run: true, validation: "passed", filing_type: "ct600", ixbrl: <base64 XHTML>, warnings?: [FieldIssue]}`. The preview document is rendered through the same tax-calculation path as a real submission. No Idempotency-Key needed.
- **Submit**: `dry_run: false` → 202 `data: {filing_id}`. Requires header `Idempotency-Key: <uuid>` (fresh uuid per submission attempt; same uuid on retry).

The `ct600` object accepts every section of the CT600 form (`company_info`, `about_this_return` incl. `supplementary_pages`, `income`, `chargeable_gains`, `deductions_and_reliefs`, `reliefs_and_deductions`, `tax_reconciliation`, `indicators`, `information_about_enhanced_expenditure`, `capital_allowances`, `losses_deficits_and_excess_amounts`, `overpayments_and_repayments` incl. `bank_details`, `declaration`) — field names mirror the Go structs in `internal/models/ct600.go`. Tax boxes 430–600 are derived server-side; values submitted for them are ignored.
- **Fraud prevention headers** (submit only): frontend sends `Gov-Client-Device-Id`, `Gov-Client-Timezone`, `Gov-Client-Local-Ips` (omit if unobtainable), `Gov-Client-Screens`, `Gov-Client-Window-Size`, `Gov-Client-Browser-Plugins`, `Gov-Client-Browser-Do-Not-Track`, `Gov-Client-Browser-Js-User-Agent`. Backend injects `Gov-Client-Public-IP`, `Gov-Client-Public-Port` (from the connection) and `Gov-Client-User-Ids` (from the session).

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/filings` | `data: {filings: [Filing], pagination: {}}` org-scoped |
| GET | `/api/v1/filings/{filing_id}` | `data: Filing` |

```ts
type Filing = {
  filing_id: string; filing_type: "ct600";
  company_number: string; company_name: string;
  environment: "sandbox" | "live";
  status: "DRAFT" | "PENDING" | "TRANSMITTING" | "POLLING" | "ACCEPTED" | "REJECTED";
  hmrc_status?: string; hmrc_correlation_id?: string;
  created_at: string; updated_at: string;
}
```

Frontend polls `GET /api/v1/filings/{filing_id}` every 5s while status is PENDING/TRANSMITTING/POLLING. For DRAFT filings the response also carries `draft_data` — the stored request snapshot — which the wizard uses to rehydrate its state when a draft is resumed from the filings list. Gateway credentials are stripped from the snapshot server-side before storage and must be re-entered at submission time.

**Drafts.** The wizard can store in-progress returns so they appear in the filings list as `status: "DRAFT"`:

| Method | Path | Notes |
|---|---|---|
| POST | `/api/v1/filings/drafts` | Body = the same partial request the wizard would submit, plus optional `draft_id`. Stores the body verbatim as a JSONB snapshot; no validation runs (drafts are incomplete by nature). With `draft_id` it refreshes that draft in place (must be this org's, still DRAFT, else 404); without it a new draft is created → 200 `data: {filing_id, status: "DRAFT"}`. No Idempotency-Key needed — saves are upserts and cannot duplicate. |
| DELETE | `/api/v1/filings/{filing_id}` | Permanently removes a filing. Only DRAFT filings qualify: anything else → 409 `not_deletable`; unknown or other org's → 404. |

The wizard's "Save draft"/"Update draft" button calls POST with its current state and remembers the returned `filing_id` for subsequent updates; on successful submission any saved draft is deleted best-effort.

## API Keys

| Method | Path | Body / Notes |
|---|---|---|
| GET | `/api/v1/keys` | `data: {keys: [{id, name, obfuscated_value, created_at, expires_at?, last_used_at?}]}` |
| POST | `/api/v1/keys` | `{name}` → 201 `data: {id, name, value}`. `value` shown exactly once. |
| DELETE | `/api/v1/keys/{id}` | 204. |

## Preview

No dedicated endpoint: the wizard calls `POST /api/v1/filings/ct600` with `dry_run: true` and renders the returned base64-decoded iXBRL XHTML in a sandboxed iframe.

## Dev proxy

Vite dev server proxies `/auth` and `/api/v1` to `http://localhost:8080`.
