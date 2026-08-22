package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"kea-api/internal/models"
	"kea-api/internal/workos"
)

type contextKey string

const (
	SandboxContextKey  contextKey = "sandbox"
	IdentityContextKey contextKey = "identity"
	OrgContextKey      contextKey = "org_id"
)

// Cookie names for the web session.
const (
	SessionCookieName = "kea_session"
	RefreshCookieName = "kea_refresh"
)

// Identity describes the authenticated caller, whether a signed-in web user
// or a machine client presenting an API key.
type Identity struct {
	Kind   string // "session" or "api_key"
	UserID string // WorkOS user ID; session only
	Email  string // session only
	OrgID  string
}

// identityFromContext extracts the identity injected by the auth middlewares.
func identityFromContext(r *http.Request) *Identity {
	id, _ := r.Context().Value(IdentityContextKey).(*Identity)
	return id
}

// requireSession wraps a handler so only signed-in web users may call it.
func requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := identityFromContext(r)
		if id == nil || id.Kind != "session" {
			writeJSON(w, http.StatusUnauthorized, models.ApiResponse{
				Success: false,
				Error:   &models.ApiError{Code: "unauthenticated", Message: "Sign-in required"},
			})
			return
		}
		next(w, r)
	}
}

// SessionMiddleware validates the web session cookie and injects the session
// identity when present. Requests without a valid cookie pass through
// unchanged so API-key and public routes keep working.
func SessionMiddleware(sessions *workos.SessionValidator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if sessions != nil {
				if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
					if claims, err := sessions.Validate(cookie.Value); err == nil {
						id := &Identity{
							Kind:   "session",
							UserID: claims.UserID,
							Email:  claims.Email,
							OrgID:  claims.OrgID,
						}
						ctx := context.WithValue(r.Context(), IdentityContextKey, id)
						ctx = context.WithValue(ctx, SandboxContextKey, false)
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CORSMiddleware allows credentialed cross-origin requests from the origins
// named in CORS_ORIGINS (comma-separated). Same-origin production traffic is
// unaffected.
func CORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o != "" {
			allowed[strings.TrimRight(o, "/")] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && allowed[strings.TrimRight(origin, "/")] {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Allow-Credentials", "true")
				h.Set("Vary", "Origin")
				if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
					h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
					h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, Idempotency-Key, Gov-Client-Device-Id, Gov-Client-Timezone, Gov-Client-Local-Ips, Gov-Client-Screens, Gov-Client-Window-Size, Gov-Client-Browser-Plugins, Gov-Client-Browser-Do-Not-Track, Gov-Client-Browser-Js-User-Agent")
					h.Set("Access-Control-Max-Age", "86400")
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// apiKeyProtected reports whether a path belongs to the machine API surface
// guarded by API-key auth. The web-app surface (SPA assets, /auth,
// /companies, /keys, /prefill) is guarded per-route by requireSession
// instead, and static assets pass through entirely.
func apiKeyProtected(path string) bool {
	return strings.HasPrefix(path, "/filings") ||
		strings.HasPrefix(path, "/mcp") ||
		path == "/preview/ch-accounts"
}

func ApiKeyMiddleware(workosClient workos.WorkOSClient) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Requests authenticated by a web session skip API-key checks.
			if id := identityFromContext(r); id != nil && id.Kind == "session" {
				next.ServeHTTP(w, r)
				return
			}

			// Only the machine API surface requires an API key.
			if !apiKeyProtected(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			var apiKey string
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				apiKey = strings.TrimPrefix(authHeader, "Bearer ")
			} else if authHeader != "" {
				apiKey = authHeader
			}

			if apiKey == "" {
				apiKey = r.Header.Get("X-API-Key")
			}

			if apiKey == "" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"success":false,"error":{"code":"unauthorized","message":"Missing or invalid authorization credentials"}}`))
				return
			}

			liveKey := os.Getenv("KEA_LIVE_KEY")
			testKey := os.Getenv("KEA_TEST_KEY")
			if liveKey == "" {
				liveKey = "tt_live_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4" // Fallback example
			}
			if testKey == "" {
				testKey = "tt_test_k1a2b3c4d5e6_s9x8y7z6w5v4u3t2r1q0p9o8n7m6l5k4"
			}

			// Bypass WorkOS if it is one of the fallback local keys
			if apiKey == liveKey || apiKey == testKey {
				isSandbox := apiKey == testKey
				ctx := context.WithValue(r.Context(), SandboxContextKey, isSandbox)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			// If WorkOS client is nil (not configured), and key didn't match local keys, it is unauthorized
			if workosClient == nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"success":false,"error":{"code":"unauthorized","message":"Invalid API Key"}}`))
				return
			}

			// Validate key via WorkOS
			orgID, err := workosClient.ValidateAPIKey(r.Context(), apiKey)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"success":false,"error":{"code":"unauthorized","message":"Invalid API Key"}}`))
				return
			}

			if orgID == "" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"success":false,"error":{"code":"forbidden","message":"API Key is not associated with an organization"}}`))
				return
			}

			// Retrieve organization details to verify credits
			org, err := workosClient.GetOrganization(r.Context(), orgID)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"success":false,"error":{"code":"forbidden","message":"Failed to retrieve organization details"}}`))
				return
			}

			// Check organization credits in metadata
			creditsStr, ok := org.Metadata["credits"]
			if !ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusPaymentRequired)
				w.Write([]byte(`{"success":false,"error":{"code":"insufficient_credits","message":"Organization has no credits metadata"}}`))
				return
			}

			credits, err := strconv.Atoi(creditsStr)
			if err != nil || credits <= 0 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusPaymentRequired)
				w.Write([]byte(`{"success":false,"error":{"code":"insufficient_credits","message":"Organization has no credits available"}}`))
				return
			}

			isSandbox := strings.Contains(apiKey, "test")
			ctx := context.WithValue(r.Context(), SandboxContextKey, isSandbox)
			ctx = context.WithValue(ctx, OrgContextKey, orgID)
			ctx = context.WithValue(ctx, IdentityContextKey, &Identity{Kind: "api_key", OrgID: orgID})

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// In-memory idempotency store for demonstration
var idempotencyStore sync.Map

type cachedResponse struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
}

type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       *bytes.Buffer
}

func (rr *responseRecorder) WriteHeader(code int) {
	if rr.statusCode == 0 {
		rr.statusCode = code
		rr.ResponseWriter.WriteHeader(code)
	}
}

func (rr *responseRecorder) Write(b []byte) (int, error) {
	if rr.statusCode == 0 {
		rr.WriteHeader(http.StatusOK)
	}
	rr.body.Write(b)
	return rr.ResponseWriter.Write(b)
}

func IdempotencyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}

		// Session-authenticated auth endpoints manage their own semantics.
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			next.ServeHTTP(w, r)
			return
		}

		// Read body to string for hashing
		bodyBytes, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

		// Check for dry_run
		if string(bodyBytes) != "" && bytes.Contains(bodyBytes, []byte(`"dry_run": true`)) {
			// Dry runs don't need idempotency
			next.ServeHTTP(w, r)
			return
		}

		idempotencyKey := r.Header.Get("Idempotency-Key")
		if idempotencyKey == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"success":false,"error":{"code":"bad_request","message":"Missing Idempotency-Key header"}}`))
			return
		}

		if len(idempotencyKey) > 64 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"success":false,"error":{"code":"bad_request","message":"Idempotency-Key exceeds max 64 characters"}}`))
			return
		}

		// Generate hash of body and key
		hasher := sha256.New()
		hasher.Write([]byte(idempotencyKey))
		hasher.Write(bodyBytes)
		hashStr := hex.EncodeToString(hasher.Sum(nil))

		if cachedRaw, ok := idempotencyStore.Load(hashStr); ok {
			cached := cachedRaw.(cachedResponse)
			for k, v := range cached.Headers {
				w.Header()[k] = v
			}
			w.WriteHeader(cached.StatusCode)
			w.Write(cached.Body)
			return
		}

		// Or, if idempotency key exists but body changed -> 409 Conflict
		// Real implementation handles just key collision without matching body, mapped simply for now

		rec := &responseRecorder{
			ResponseWriter: w,
			statusCode:     0,
			body:           &bytes.Buffer{},
		}

		next.ServeHTTP(rec, r)

		if rec.statusCode >= 200 && rec.statusCode < 300 {
			idempotencyStore.Store(hashStr, cachedResponse{
				StatusCode: rec.statusCode,
				Body:       rec.body.Bytes(),
				Headers:    rec.Header().Clone(),
			})
		}
	})
}
