package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"kea-api/internal/api"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// simulateRequest executes an HTTP handler function and returns the JSON response body.
func simulateRequest(handler http.HandlerFunc, r *http.Request) (string, error) {
	recorder := httptest.NewRecorder()
	handler(recorder, r)

	return recorder.Body.String(), nil
}

type ctxKey string

const (
	mcpIdentityKey ctxKey = "mcp_identity"
	mcpSandboxKey  ctxKey = "mcp_sandbox"
)

// sseContextFunc copies the caller's authenticated identity (injected by the
// API-key middleware into the /mcp HTTP request) into the MCP message context,
// so tool handlers can scope their work to the caller's organization. Without
// this, tools re-invoking handlers on a fresh request would run with an empty
// org identity and defeat the per-org scoping checks.
func sseContextFunc(ctx context.Context, r *http.Request) context.Context {
	if id := api.IdentityFromRequest(r); id != nil {
		ctx = context.WithValue(ctx, mcpIdentityKey, id)
	}
	if v, ok := r.Context().Value(api.SandboxContextKey).(bool); ok {
		ctx = context.WithValue(ctx, mcpSandboxKey, v)
	}
	return ctx
}

// seedRequest carries the authenticated identity from the MCP connection into
// a fabricated request before it is passed to an API handler, restoring the
// org-scoping that the API-key middleware would normally provide.
func seedRequest(ctx context.Context, req *http.Request) *http.Request {
	rc := req.Context()
	if id, ok := ctx.Value(mcpIdentityKey).(*api.Identity); ok && id != nil {
		rc = context.WithValue(rc, api.IdentityContextKey, id)
		if id.OrgID != "" {
			rc = context.WithValue(rc, api.OrgContextKey, id.OrgID)
		}
	}
	if v, ok := ctx.Value(mcpSandboxKey).(bool); ok {
		rc = context.WithValue(rc, api.SandboxContextKey, v)
	}
	return req.WithContext(rc)
}

// newHandlerRequest builds a request suitable for simulateRequest, carrying
// the MCP connection's authenticated identity.
func newHandlerRequest(ctx context.Context, method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	return seedRequest(ctx, req)
}

// RegisterMCPServer initializes the MCP server and registers the tools to interact with the API endpoints.
func RegisterMCPServer(apiHandler *api.API, mux *http.ServeMux) {
	// Create MCP server
	s := server.NewMCPServer(
		"kea-api-mcp",
		"1.0.0",
	)

	// Tool: get_health
	healthTool := mcp.NewTool("get_health",
		mcp.WithDescription("Get the health status of the Kea API."),
	)
	s.AddTool(healthTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		req := newHandlerRequest(ctx, http.MethodGet, "/health", nil)
		respStr, err := simulateRequest(apiHandler.HandleHealth, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(respStr), nil
	})

	// Tool: list_filings
	listFilingsTool := mcp.NewTool("list_filings",
		mcp.WithDescription("List all filings."),
	)
	s.AddTool(listFilingsTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		req := newHandlerRequest(ctx, http.MethodGet, "/filings", nil)
		respStr, err := simulateRequest(apiHandler.HandleListFilings, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(respStr), nil
	})

	// Tool: create_ct600
	createCT600Tool := mcp.NewTool("create_ct600_filing",
		mcp.WithDescription("Create a new CT600 filing. Requires a valid JSON string of the CT600Request payload."),
		mcp.WithString("payload",
			mcp.Required(),
			mcp.Description("The JSON string of the CT600Request payload"),
		),
	)
	s.AddTool(createCT600Tool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payloadStr, err := request.RequireString("payload")
		if err != nil {
			return mcp.NewToolResultError("missing payload"), nil
		}

		req := newHandlerRequest(ctx, http.MethodPost, "/filings/ct600", strings.NewReader(payloadStr))
		req.Header.Set("Content-Type", "application/json")
		respStr, err := simulateRequest(apiHandler.HandleCreateCT600, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(respStr), nil
	})

	// Tool: create_accounts
	createAccountsTool := mcp.NewTool("create_accounts_filing",
		mcp.WithDescription("Create a new Accounts filing. Requires a valid JSON string of the AccountsRequest payload."),
		mcp.WithString("payload",
			mcp.Required(),
			mcp.Description("The JSON string of the AccountsRequest payload"),
		),
	)
	s.AddTool(createAccountsTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payloadStr, err := request.RequireString("payload")
		if err != nil {
			return mcp.NewToolResultError("missing payload"), nil
		}

		req := newHandlerRequest(ctx, http.MethodPost, "/filings/accounts", strings.NewReader(payloadStr))
		req.Header.Set("Content-Type", "application/json")
		respStr, err := simulateRequest(apiHandler.HandleCreateAccounts, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(respStr), nil
	})

	// Tool: get_filing_status
	getFilingStatusTool := mcp.NewTool("get_filing_status",
		mcp.WithDescription("Get the status of a specific filing."),
		mcp.WithString("filing_id",
			mcp.Required(),
			mcp.Description("The ID of the filing"),
		),
	)
	s.AddTool(getFilingStatusTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		filingID, err := request.RequireString("filing_id")
		if err != nil {
			return mcp.NewToolResultError("missing filing_id"), nil
		}

		req := newHandlerRequest(ctx, http.MethodGet, "/filings/"+filingID, nil)
		req.SetPathValue("filing_id", filingID)
		respStr, err := simulateRequest(apiHandler.HandleGetFilingStatus, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(respStr), nil
	})

	// Add the SSE handlers to the HTTP mux
	addMoreTools(s, apiHandler)
	sseServer := server.NewSSEServer(s, server.WithSSEContextFunc(sseContextFunc))
	mux.Handle("/mcp/sse", sseServer.SSEHandler())
	mux.Handle("/mcp/messages", sseServer.MessageHandler())
}

// Adding the remaining tools here:
func addMoreTools(s *server.MCPServer, apiHandler *api.API) {
	// Tool: list_documents
	listDocsTool := mcp.NewTool("list_documents",
		mcp.WithDescription("List documents for a specific filing."),
		mcp.WithString("filing_id",
			mcp.Required(),
			mcp.Description("The ID of the filing"),
		),
	)
	s.AddTool(listDocsTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		filingID, err := request.RequireString("filing_id")
		if err != nil {
			return mcp.NewToolResultError("missing filing_id"), nil
		}

		req := newHandlerRequest(ctx, http.MethodGet, "/filings/"+filingID+"/documents", nil)
		req.SetPathValue("filing_id", filingID)
		respStr, err := simulateRequest(apiHandler.HandleListDocuments, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(respStr), nil
	})

	// Tool: explain_errors (PRD mentioned this)
	// We'll implement a stub as requested to interpret complex HMRC validation codes.
	explainErrorsTool := mcp.NewTool("explain_errors",
		mcp.WithDescription("Explain HMRC validation error codes and provide actionable remediation steps."),
		mcp.WithString("error_code",
			mcp.Required(),
			mcp.Description("The HMRC error code to explain (e.g. 1046, 1608, 3304)"),
		),
	)
	s.AddTool(explainErrorsTool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		code, err := request.RequireString("error_code")
		if err != nil {
			return mcp.NewToolResultError("missing error_code"), nil
		}

		var explanation string
		switch code {
		case "1046":
			explanation = "Authentication Failure: The credentials supplied in the SenderDetails block are invalid. Verify the Government Gateway User ID and Password."
		case "1608":
			explanation = "Incorrect UTR Number: The Unique Taxpayer Reference is not recognized by the backend. The 10-digit UTR must strictly match the company registration."
		case "3304":
			explanation = "Duplicate Accounts Submitted: An original return for this exact accounting period has already been processed. If the intent is to correct data, the payload must be flagged explicitly as an amendment."
		case "1610":
			explanation = "Accounting Period Mismatch: The submitted start_date and end_date do not match HMRC's internal records for this entity. The dates must be validated against the company's official filing obligations."
		case "1611":
			explanation = "Amendment History Missing: An amended return was submitted, but HMRC possesses no record of an original return being successfully processed for this period."
		case "3300":
			explanation = "Amendment Limit Exceeded: The entity has exceeded the maximum allowable limit of 12 electronic amendments for a single accounting period."
		case "1604", "1605":
			explanation = "Invalid Attachment Format: The attachments provided are not the required iXBRL format, or a PDF was submitted without the mandatory explanatory tags in the CT600."
		case "1606":
			explanation = "Accounts/CRN Mismatch: The Company Registration Number declared in the CT600 structure does not strictly match the number tagged within the Base64-encoded iXBRL accounts."
		case "1607":
			explanation = "Computations/UTR Mismatch: The UTR and period end date embedded in the iXBRL computations do not match the metadata in the CT600 envelope."
		case "7782":
			explanation = "Accounting Period Overlap: The dates covered by the iXBRL accounts must exhibit at least a single-day overlap with the period covered by the primary CT600 return."
		case "3317":
			explanation = "Unrecognized Taxonomy: The iXBRL documents utilize a taxonomy not recognized by HMRC (only specific FRC UK taxonomies are permitted)."
		case "5001":
			explanation = "Invalid Schema Version: The GovTalk message utilized an unsupported namespace. Only versions 3 or 5 of the CT600 schema are currently accepted by the Gateway."
		case "5016":
			explanation = "Virus Detected: HMRC backend scanning flagged the submission payload as containing malicious signatures. The payload is immediately discarded."
		case "1614":
			explanation = "Maximum File Size Exceeded: The total message size, heavily influenced by the Base64-encoded iXBRL attachments, exceeded the strict 25MB limitation. The API must pre-validate size to prevent this."
		default:
			explanation = "Unknown error code: Please consult the full HMRC documentation or attempt submitting a dry-run."
		}

		response := map[string]string{
			"error_code":  code,
			"explanation": explanation,
		}
		respBytes, _ := json.Marshal(response)
		return mcp.NewToolResultText(string(respBytes)), nil
	})
}
