# Status: Accepted, supersedes 0003

# Companies House accounts are filed through the Software Filing API, not a transactions model

Statutory accounts are filed to Companies House over the Software Filing API: an
authenticated GovTalk XML gateway at `xmlgw.companieshouse.gov.uk`, addressed by
the presenter rather than by a public API key. It is a Go port of the reference
client at `github.com/cybermaggedon/companies-house-filing`, in
`internal/ch/filing`.

This is the revisit ADR 0003 asked for. ADR 0003 concluded that Companies House
publishes no accounts-filing API and filed only with HMRC. That conclusion was
right about the *public* Web API, which does only cover transactions, registered
office address, registered email address and insolvency. It was wrong about
Companies House as a whole: CH runs the Software Filing gateway for approved
software filers, and it is the documented route for submitting iXBRL accounts.
ADR 0003's transactions-and-upload model is therefore withdrawn rather than
reinstated.

## Considered Options

- **The Software Filing API (chosen).** Documented schema
  (`Egov_ch-v2-0.xsd` and friends), accounts submitted directly as an iXBRL
  document, no packaging step, and status polling by submission number. It needs
  approved-software-filer registration, which is a one-off operator step, not a
  per-filing cost.

- **The transactions model from ADR 0003, reinstated.** Rejected because its
  upload hop is undocumented. The design had to invent a multipart contract for
  the zip upload endpoint and put it behind `CH_FILING_UPLOAD_URL`; that guess
  was never verified, and building on it again would repeat the same debt.

- **Wrapping the Python tool as a subprocess.** Rejected: it needs lxml and
  objectify, adds a Python runtime to the deployment for one integration, and its
  counters live in a local `state.json` that cannot work for a multi-tenant
  service.

## Credentials

Three secrets, none persisted, extending ADR 0002 to the CH side. The presenter
ID and authentication value belong to the operator and are registered once with
Companies House; the company authentication code belongs to the company being
filed for. Only MD5 digests of the presenter credentials ever cross the wire —
that is what the gateway specifies, not a security choice, and the schema offers
no stronger method. The client logs whether credentials are present, never their
values.

## Counters must be durable and presenter-scoped

The gateway rejects a reused transaction ID, and addresses submissions by a
submission number that must be unique within the presenter. The reference client
keeps both in a local `state.json`. Here they come from a `Counter` the caller
supplies, because a process-local counter resets on restart and the first
reused identifier after a restart is a rejected submission. The shipped
`MemoryCounter` is for tests and single-instance deployments only; anything
multi-instance must back `Counter` with shared durable storage.

## The document is supplied, not rendered

`POST /api/v1/filings/ch-accounts` takes a caller-supplied iXBRL accounts
document, base64-encoded. It does not render one. Kea's renderer targets HMRC's
CT600 computational taxonomy — its own validator asserts HMRC concepts such as
`TaxReference` and `UKCompaniesHouseRegisteredNumber` — so its output is not a
Companies House document and posting it would be rejected. Bridging the two is
separate work: a renderer that emits a document conforming to a taxonomy
Companies House accepts.

## Consequences

A company can file accounts to both HMRC and Companies House without a second
submission route, and the two share the `filings` table, the status endpoint and
the org scoping.

A submission number is drawn before the request is sent and is returned even
when the outcome is unknown, so an ambiguous failure is resolved with
`GetSubmissionStatus` rather than by resubmitting — a second attempt would
consume a second submission number and could file the accounts twice. The
failure response names the submission to look up.

The filing record is written *before* the submission is sent. The reverse order
would risk a submission reaching Companies House with no local record of it.

Companies House has no sandbox for accounts filing, so there is no safe place to
try this: every real submission requires `confirmation: "FILE_LIVE"`, and the
route is additionally behind the `ch-filing` WorkOS feature flag for
web-session callers. `dry_run` validates a request and contacts nothing, so a
client can be integration-tested before the flag is enabled.

The port fixes one upstream defect: the reference error classifier chains `if`
instead of `elif`, so its specific error types are always downgraded to a
generic runtime error.

The counters are durable and presenter-scoped in Postgres. `MemoryCounter`
remains for tests and single-instance deployments only.