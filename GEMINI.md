# Project kea-api (CT600 & iXBRL Submission API)

This project is a RESTful JSON API designed to abstract the complexity of UK Corporation Tax (CT600) and statutory accounts submissions to HMRC and Companies House.

## Core Mandates

- **Architecture:** Modular monolith. Segregate responsibilities between API handlers (`internal/api`), business logic/services (`internal/service`), and data models (`internal/models`).
- **REST Principles:** Strictly follow RESTful principles for all endpoints. Use OpenAPI (Swagger) for documentation.
- **Language:** Go (Golang). Adhere to standard Go idioms and project structure.
- **Testing:** Maintain high test coverage. Use `testify` for assertions and `pgxmock` for database mocking. Run `make test` to verify changes.
- **Security:** Rigorously protect credentials and sensitive tax data. Use the `internal/crypto` module for all cryptographic operations (e.g., IRmark).

## Engineering Standards

- **Models:** Use the comprehensive structures in `internal/models/ct600.go` and `internal/models/models.go` as the single source of truth for tax data.
- **iXBRL Rendering:** The rendering pipeline (`internal/service/renderer.go`) must produce valid XHTML enriched with FRS 105/CT Computational tags. Avoid Byte-Order Marks (BOM) in encoded outputs.
- **GovTalk XML:** The GovTalk XML builder must strictly adhere to HMRC schema versions (3 or 5) and include mandatory elements like the IRmark and Vendor ID.
- **Error Handling:** Translate cryptic HMRC error codes into actionable JSON responses using the `explain_errors` logic.
- **MCP Integration:** Maintain and extend the MCP server in `internal/mcp` to expose tools for AI-driven debugging and operations.

## Workflows

1. **Research:** Always check `PRD.md` for specific regulatory and technical requirements before implementing tax-related logic.
2. **Strategy:** Plan changes carefully, especially when modifying the state machine for asynchronous submissions.
3. **Execution:** Use surgical edits. After any code change, run `make test` and update relevant tests.
4. **Validation:** Verify iXBRL and XML outputs against HMRC/Companies House schemas where possible.

## Mock Mode (local run & browser/API verification)

Start the server fully self-contained with `MOCK_MODE=true go run ./cmd/server` (also accepts `MOCK_MODE=1`). Use it whenever you need to exercise the running app without real WorkOS, Postgres, or HMRC credentials:

- **Auth bypass:** WorkOS is replaced by an in-process stub. Open `/auth/mock-login` and click Continue — signs in as `dev@kea.local` (organization "Mock Organization") by completing the real OAuth callback with a mock code. No credential check happens.
- **Storage:** in-memory stores replace Postgres, lazily seeded per organization (company `Acme Industries Ltd` / `12345678`, one draft and one accepted filing).
- **Filings:** nothing is transmitted to HMRC; submissions jump straight to ACCEPTED with a `mock-correlation-id`. Sandbox environment + company numbers `00000004` (deterministic timeout failure) or `00000005` (accepted) short-circuit further.
- **API keys:** every non-empty key validates and maps to the mock organization.
- **Prefill:** sandbox-context Companies House lookups return static dummy data (`SANDBOX TEST LTD`) instead of hitting the live API.
- **Cookies:** session cookies drop the `Secure` attribute so plain `http://localhost` works.
- **Companies House filing:** `POST /api/v1/filings/ch-accounts` files a caller-supplied iXBRL accounts document over the Software Filing API. It is configured by `CH_PRESENTER_ID` and `CH_AUTHENTICATION_VALUE` (operator-wide; optional `CH_PRESENTER_EMAIL`, `CH_PACKAGE_REFERENCE`, `CH_GATEWAY_URL`, `CH_GATEWAY_TEST_FLAG`). Absent presenter credentials the route fails closed with `ch_filing_unavailable`; `dry_run` still works, because it contacts nothing. In mock mode no submission leaves the process, but the submission number is still drawn from the counter.

Mock mode exists only for local development and testing; it must never be enabled in production.

## Technical Context

- **Environment:** Supports Sandbox (ETS) and Production. Use the `GatewayTest` flag to route requests appropriately.
- **Fraud Prevention:** Mandate and validate all HMRC-specified fraud prevention headers for filing endpoints.
- **Companies House:** accounts go over the Software Filing API (`xmlgw.companieshouse.gov.uk`), not the public Web API. Presenter credentials are configuration; the company authentication code is per-filing and never stored. The document is supplied by the caller — the renderer targets HMRC's CT600 taxonomy and is not a Companies House document. See `docs/adr/0004-ch-software-filing-api.md`.
- **State Machine:** Submissions are asynchronous. Use the internal state machine (Pending -> Polling -> Resolved -> Cleanup) to manage the lifecycle.

## HMRC submission polling (verdicts and diagnosis)

A CT600 submission is asynchronous: the Transaction Engine acknowledges the message, then the filing must be polled until it produces a result. Only the **Qualifier** on each response says whether there is one yet, and `service.classifyPollResponse` is the single place a filing is allowed to become successful:

| Qualifier | Meaning | Filing state |
| --- | --- | --- |
| `poll` | HMRC has queued the return; nothing has been decided | keep polling at the requested interval |
| `response` | final result | `ACCEPTED`, unless the body carries errors |
| `error` | the submission failed | `REJECTED` |

Any `GovTalkErrors` (gateway) or `Body/ErrorResponse/Error` (business) entries make the response a rejection regardless of the qualifier — a failed return is never recorded as `ACCEPTED`. Where a gateway omits the qualifier, a non-zero requested poll interval is treated as "not yet" and a zero interval as a result. Polling stops at the first terminal response, on a context cancellation, or after 120 attempts (`hmrc_status: poll_timeout`).

### The associated companies block

`CompanyTaxCalculation/CorporationTaxChargeable/AssociatedCompanies` carries boxes 326–329, and HMRC's rules interlock three of them. They are emitted together, in `internal/service/govtalk.go`:

| Box | Element | Emitted when |
| --- | --- | --- |
| 326 | `ThisPeriod` | always, when the block is emitted — zero if the company has none |
| 327/328 | `AssociatedCompaniesFinancialYears` | the caller supplied either count |
| 329 | `StartingOrSmallCompaniesRate` | the small profits rate applies **or** marginal relief is claimed |

Box 329 is "charging at small profits rate or marginal relief", and two rules depend on it:

- **F034.4 / F041.4** — a company of type 0 may only use the small profits rate (19%) in the computational when box 329 is present, else the gateway rejects with `9200`/`9209`.
- **F047.0** — box 435 (`MarginalReliefForRingFenceTrades`) may only be completed when box 329 is present, for periods ending after 31 March 2023, else `9417`.

Because a company in the marginal band is charged at the *main* rate, the rate alone does not imply box 329 — the condition has to include the claiming of marginal relief. And rule `N049.0` (`9240`) requires the block to carry box 326 or boxes 327/328 whenever it appears at all.

`scripts/validate_ct600.py` enforces F046.0, F220.3, F047.0, N049.0 and the F034/F041 rate rules locally, so these are caught before a filing is spent.

### The computation taxonomy window (error 3320)

The computation taxonomy is referenced by the `ct-comp` namespace and a `schemaRef` in the attached computations. HMRC accepts each version only for accounting periods ending within a published window — *Taxonomies accepted by HMRC*, section 1.1 — regardless of when the version was released:

| CT computational | Accepted for accounting periods ending |
| --- | --- |
| 2023 | on or before 31 March 2025 |
| 2024 | on or before 31 March 2026 |
| 2025 | to be advised |

A return whose accounting period ends after the referenced version's limit is rejected with **3320**, "the period to which this Return's Computation applies does not coincide with the effective from/to dates of the referenced Computation Taxonomy". The window is keyed on the period **end** date alone: `internal/integration/taxonomy_window_test.go` demonstrates that a 365-day period ending 31 March 2026 is accepted while a 61-day period ending 30 April 2026 is rejected under the 2024 taxonomy, so neither the length of the accounting period nor a change of accounting date is the cause.

`models.ComputationTaxonomyFor` selects the version from the period end date. The **renderer** applies it (`Renderer.prepare`), not the view builder: the templates emit it as both the `ct-comp` namespace and the computation's `schemaRef`, and an unset value renders as `xmlns:ct-comp=""` and `xlink:href=""` — a document HMRC rejects and that fails Arelle with `ix10.11.1.2:missingReferences` on every fact. Deriving it in the renderer means a view built by hand cannot produce an invalid document; `TestRenderer_AlwaysReferencesAComputationTaxonomy` covers that, including an empty period end.

A version is only adopted once a filing would otherwise fall outside the window of the one in use — earlier periods keep the version they already file under, because the tags this service emits target the current taxonomy and moving a working filing onto an older one risks using concepts that version does not define.

The 2025 taxonomy is **not publicly distributed**: `CT2025-v1.0.0.zip` redirects to the National Archives and `.../comp/2025-01-01/ct-comp-2025.xsd` returns 404. HMRC issues it to recognised software developers directly. Its namespace and entry point are confirmed against HMRC's validator by the integration test above, which files a real return under it. If HMRC ever changes the namespace, that test is what catches it.

Because that URL is not publicly resolvable, the Arelle CI job can only validate a return whose period end is on or before 31 March 2026 — the sentinel view in `renderer_accounts_ixbrl_test.go` uses 2024-12-31 for that reason. Moving it past the boundary makes Arelle fetch a taxonomy that 404s, and the failure looks nothing like its cause.

Every poll response is stored verbatim on the filing (`hmrc_response.raw_xml`) because the CT600 result body — the `IREnvelope` acknowledgement — has no typed representation; without the raw document a success and an empty response are indistinguishable after the fact.

To ask HMRC about a submission that has already been filed, use the correlation ID recorded on the filing (`GET /api/v1/filings/{filing_id}` → `hmrc_correlation_id`). No Gateway credentials are needed to poll, so the original return does not have to be reconstructed:

```
go run ./cmd/hmrc-status -correlation-id 27F59ADFD5E44EC293CCE933AEF9569C
go run ./cmd/hmrc-status -correlation-id <id> -sandbox -xml   # print raw documents
```
