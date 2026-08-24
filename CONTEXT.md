# CT600 Filing Platform

A platform for UK companies (and their software) to prepare and submit Corporation Tax returns (CT600) and statutory accounts to HMRC and Companies House, through a web app and an API.

## Language

### Entities

**Company**:
A UK-registered legal entity (identified by Company Registration Number and UTR) for which returns are prepared and filed.
_Avoid_: Entity, customer, account

**Filing**:
A single submission of a return or accounts for one Company and one Accounting Period, tracked through its lifecycle until HMRC or Companies House resolves it.
_Avoid_: Return, submission, job, task

**Accounting Period**:
The start and end dates of the financial period a Filing covers, which must match HMRC's record for the Company.
_Avoid_: Tax year, period of account

**Declarant**:
The person who authorises a Filing; their name, date, and status appear on the return.
_Avoid_: Signatory, approver

**Government Gateway Credentials**:
The Company's HMRC Gateway User ID and password that authorise one Filing. Collected at filing time and never stored.
_Avoid_: HMRC login, tax credentials

### Environments

**Sandbox Filing**:
A Filing routed to HMRC's External Test Service, or short-circuited entirely by a magic company number. Never reaches live tax records.
_Avoid_: Test filing, dummy submission

**Live Filing**:
A Filing routed to the production Transaction Engine with legal effect. Requires explicit confirmation at creation.
_Avoid_: Real submission, production filing

### Platform

**API Key**:
A WorkOS-issued credential, owned by an Organization, that lets external software call the filing API.
_Avoid_: Token, secret

**Credits**:
A per-Organization allowance recorded in WorkOS organization metadata that gates API usage.
_Avoid_: Quota, balance

**Organization**:
The WorkOS tenant that owns a signed-up user's Companies, Filings, and API Keys. One per user, created automatically at first sign-in.
_Avoid_: Workspace, team, account

**Prefill**:
Populating Company and financial details from Companies House public data and prior-year iXBRL before the user enters anything.
_Avoid_: Autofill, import

**Preview**:
The rendered iXBRL document of a Filing shown to the user for review before submission.
_Avoid_: Draft, mock-up

**Validation**:
The pre-submission check that a return carries the minimum content HMRC requires (identity, period, declaration, accounts figures). Failures hard-block submission with field-level issues; size and balance plausibility problems are warnings only.
_Avoid_: Sanity check, lint

**Fraud Prevention Headers**:
The Gov-Client-* telemetry (device, screen, timezone, user agents) collected from the filing user's browser and forwarded to HMRC with each submission.
_Avoid_: Device fingerprint, telemetry
