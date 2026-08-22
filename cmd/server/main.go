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
	"kea-api/internal/hmrc"
	"kea-api/internal/mcp"
	"kea-api/internal/repository"
	"kea-api/internal/service"
	"kea-api/internal/workos"
)

// @title Kea API
// @version 2.0.0
// @description API for filing CT600 and Accounts.
// @host ct600.tallstreet.com
// @BasePath /
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
func main() {
	// Initialize Dependencies
	hmrcURL := os.Getenv("HMRC_GATEWAY_URL")
	if hmrcURL == "" {
		hmrcURL = "https://transaction-engine.tax.service.gov.uk/submission"
	}
	hmrcClient := hmrc.NewClient(hmrcURL)

	store := repository.NewFilingStore()
	companies := repository.NewCompanyStore()
	renderer := service.NewRenderer("templates")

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
	if workosApiKey := os.Getenv("WORKOS_API_KEY"); workosApiKey != "" {
		clientID := os.Getenv("WORKOS_CLIENT_ID")
		redirectURI := os.Getenv("WORKOS_REDIRECT_URI")
		workosClient = workos.NewClient(workosApiKey, clientID, "", redirectURI)
		if clientID != "" {
			client := workosClient.(*workos.Client)
			authKit = client
			sessions = workos.NewSessionValidator(clientID, client.APIURL())
		}
	} else {
		log.Println("WORKOS_API_KEY not set — sign-in and API-key management disabled")
	}

	apiHandler := &api.API{
		HMRCClient:   hmrcClient,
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

	// Apply Middlewares (outermost first):
	// SPA intercept -> CORS -> Idempotency -> Session -> API key.
	// The SPA intercept serves the app shell for browser navigations to routes
	// that share a path with an API endpoint (e.g. /companies, /filings),
	// distinguished from API calls by the Accept: text/html header.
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
	handler = spaIntercept(spaHandler(spaDir))(handler)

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

// wantsHTML reports whether the request is a browser navigation expecting an
// HTML document, as opposed to a JSON API call.
func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// isAppRoute reports whether a path is a client-side route of the web app
// that may collide with an API endpoint path.
func isAppRoute(path string) bool {
	return path == "/" ||
		strings.HasPrefix(path, "/companies") ||
		strings.HasPrefix(path, "/filings") ||
		strings.HasPrefix(path, "/keys") ||
		strings.HasPrefix(path, "/settings") ||
		strings.HasPrefix(path, "/login") ||
		strings.HasPrefix(path, "/dashboard")
}

// spaIntercept serves the SPA shell for browser navigations to app routes so
// that fetching JSON and rendering pages can share a path.
func spaIntercept(spa http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				wantsHTML(r) && isAppRoute(r.URL.Path) {
				spa.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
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
