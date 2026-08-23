package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"kea-api/internal/api"
	"kea-api/internal/ch"
	"kea-api/internal/envload"
	"kea-api/internal/hmrc"
	"kea-api/internal/mcp"
	"kea-api/internal/repository"
	"kea-api/internal/service"
	"kea-api/internal/workos"
)

// @title Kea API
// @version 2.0.0
// @description Kea prepares and submits UK company tax returns and statutory accounts:
// @description
// @description | Endpoint | Purpose | Produces |
// @description | --- | --- | --- |
// @description | `POST /filings/ct600` | **Submit** — the annual filing to HMRC | Combined iXBRL document: statutory accounts + tax computations + CT600 form |
// @description | `POST /filings/ch-accounts` | **Submit** — the annual accounts to Companies House | iXBRL accounts report: balance sheet always, profit and loss when `include_pl` is true |
// @description
// @description **HMRC submissions go through `POST /filings/ct600`** — accounts and return in one filing; preview it with `"dry_run": true`. **Companies House submissions go through `POST /filings/ch-accounts`**, which additionally requires a Companies House OAuth bearer token to be configured on the server (`CH_FILING_ACCESS_TOKEN`) — see docs/companies-house-authentication.md for how the token is obtained.
// @description
// @description **Preview before filing.** Every endpoint accepts `"dry_run": true`: nothing is transmitted. ct600 returns the full rendered iXBRL document in `data.ixbrl` (base64 XHTML) — exactly what HMRC would receive. The ch-accounts dry run returns a validation acknowledgement only.
// @description
// @description **Filing flow.** 1) Preview with `"dry_run": true` and review the document. 2) POST again with `"dry_run": false` and an `Idempotency-Key` header (a fresh UUID per attempt; reuse it on retries): returns 202 with a `filing_id`, and the filing is transmitted asynchronously. 3) Poll `GET /filings/{filing_id}` until `status` is `ACCEPTED` or `REJECTED` — the destination's outcome is carried in `hmrc_status` (ct600) or `ch_status` / `ch_submission_number` (ch-accounts).
// @description
// @description **Environments.** Keys containing "test" file to the test environment; other keys file live. `POST /filings/ct600` accepts an explicit `"environment": "sandbox" | "live"` per filing and requires `"confirmation": "FILE_LIVE"` to go live. `POST /filings/ch-accounts` takes the same environment field and requires `"confirmation": "FILE_CH_LIVE"` to go live.
// @description
// @description **Authentication.** Every filing endpoint requires a Kea API key. Create one in the web app under API keys (it is issued and stored by WorkOS, shown once at creation). Send it on every request in the `Authorization` header (`Authorization: Bearer <key>`) or as `X-API-Key: <key>`. The key identifies your organization — filings, filing status, and documents are scoped to it, and each submission consumes organization credits. Keys containing "test" route to the HMRC sandbox environment.
// @host ct600.tallstreet.com
// @BasePath /api/v1
// @schemes https
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name Authorization
func main() {
	envload.LoadDotEnv()

	// Initialize Dependencies
	hmrcURL := os.Getenv("HMRC_GATEWAY_URL")
	if hmrcURL == "" {
		hmrcURL = "https://transaction-engine.tax.service.gov.uk/submission"
	}
	hmrcClient := hmrc.NewClient(hmrcURL)

	store := repository.NewFilingStore()
	companies := repository.NewCompanyStore()
	renderer := service.NewRenderer("templates")

	// Companies House submission client: nil (submission disabled) unless
	// CH_FILING_ACCESS_TOKEN is configured with an OAuth presenter token.
	chClient := ch.NewSubmitClient()
	if chClient == nil {
		log.Println("CH_FILING_ACCESS_TOKEN not set — Companies House filing disabled (preview only)")
	}

	// Optional Postgres: when DATABASE_URL is set the filing/company stores
	// persist; otherwise submission endpoints run without persistence.
	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		if err := repository.InitDB(dbURL); err != nil {
			log.Fatalf("failed to initialize database: %v", err)
		}
		defer repository.CloseDB()
		if err := repository.EnsureSchema(context.Background()); err != nil {
			log.Fatalf("failed to ensure schema: %v", err)
		}
	} else {
		log.Println("DATABASE_URL not set — filings and companies will not be persisted")
	}

	// WorkOS: API-key validation plus AuthKit sessions for the web app.
	var workosClient workos.WorkOSClient
	var authKit workos.AuthKit
	var sessions *workos.SessionValidator
	workosApiKey := os.Getenv("WORKOS_API_KEY")
	clientID := os.Getenv("WORKOS_CLIENT_ID")
	switch {
	case workosApiKey == "":
		log.Println("WORKOS_API_KEY not set — sign-in and API-key management disabled")
	case clientID == "":
		log.Println("WORKOS_CLIENT_ID not set — AuthKit sign-in disabled; set it to enable sign-in/sign-up")
	default:
		redirectURI := os.Getenv("WORKOS_REDIRECT_URI")
		if redirectURI == "" {
			log.Println("WORKOS_REDIRECT_URI not set — relying on the WorkOS dashboard callback; set it to <your-origin>/auth/callback to be explicit")
		}
		workosClient = workos.NewClient(workosApiKey, clientID, "", redirectURI)
		client := workosClient.(*workos.Client)
		authKit = client
		sessions = workos.NewSessionValidator(clientID, client.APIURL())
	}

	apiHandler := &api.API{
		HMRCClient:   hmrcClient,
		CHClient:     chClient,
		Store:        store,
		Renderer:     renderer,
		Companies:    companies,
		WorkOSClient: workosClient,
		AuthKit:      authKit,
		Sessions:     sessions,
	}

	mux := http.NewServeMux()

	// API routes
	api.RegisterRoutes(mux, apiHandler)

	// Web app routes (session-authenticated)
	api.RegisterWebRoutes(mux, apiHandler)

	// Register MCP Server on SSE
	mcp.RegisterMCPServer(apiHandler, mux)

	// Serve the built frontend (vite build output) for all unmatched paths.
	spaDir := os.Getenv("SPA_DIR")
	if spaDir == "" {
		spaDir = "frontend/dist"
	}
	mux.Handle("/", spaHandler(spaDir))

	// Apply Middlewares (outermost first): CORS -> Idempotency -> Session ->
	// API key. The JSON API lives entirely under /api/v1, so the SPA fallback
	// on "/" never collides with an endpoint and no Accept-header sniffing is
	// needed.
	var handler http.Handler = mux
	handler = api.ApiKeyMiddleware(workosClient)(handler)
	handler = api.SessionMiddleware(sessions)(handler)
	handler = api.IdempotencyMiddleware(handler)
	corsOrigins := os.Getenv("CORS_ORIGINS")
	if corsOrigins == "" {
		// Dev default: the Vite dev server origin. Same-origin production
		// deployments never need CORS at all.
		corsOrigins = "http://localhost:5173"
	}
	origins := splitNonEmpty(corsOrigins)
	handler = api.CORSMiddleware(origins)(handler)
	// Outermost: hardening headers are applied to every response, including 404s.
	handler = api.SecurityHeadersMiddleware(handler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Printf("Server listening on port %s\n", port)
	if err := http.ListenAndServe(":"+port, handler); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func splitNonEmpty(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// spaHandler serves the built React app. Existing files are served as-is;
// any other path falls back to index.html so client-side routing works.
func spaHandler(dir string) http.Handler {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		// Frontend not built yet: keep the API running, 404 on unknown paths.
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}

	fileServer := http.FileServer(http.FS(os.DirFS(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
				// SPA fallback: unknown paths render the app shell.
				r.URL.Path = "/"
			}
		}
		fileServer.ServeHTTP(w, r)
	})
}
