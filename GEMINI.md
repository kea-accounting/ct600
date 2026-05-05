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

## Technical Context

- **Environment:** Supports Sandbox (ETS) and Production. Use the `GatewayTest` flag to route requests appropriately.
- **Fraud Prevention:** Mandate and validate all HMRC-specified fraud prevention headers for filing endpoints.
- **State Machine:** Submissions are asynchronous. Use the internal state machine (Pending -> Polling -> Resolved -> Cleanup) to manage the lifecycle.
