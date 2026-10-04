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
