package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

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
	// SessionIDCookieName holds the upstream WorkOS session ID (the JWT's "sid"
	// claim) outside the short-lived access token, so logout can still end the
	// upstream session after the access token has expired. It shares the
	// refresh cookie's lifetime.
	SessionIDCookieName = "kea_session_id"
	// OAuthStateCookieName holds the one-time OAuth state nonce used to bind a
	// login redirect to its callback (login CSRF protection).
	OAuthStateCookieName = "kea_oauth_state"
)

// Dedicated (non-tenant) org identities used for the operator-configured local
// API keys so a filing made with them is never attributed to — nor readable
// from — a real organization. They are not valid WorkOS org IDs.
const (
	localLiveOrg = "kea-local-live"
	localTestOrg = "kea-local-test"
)

// randomHex returns nBytes of cryptographically-random data hex-encoded. It is
// used for OAuth state nonces and unpredictable filing IDs.
func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// newFilingID returns a filing identifier with a high-entropy component so IDs
// cannot be enumerated after observing one (previously wall-clock nanoseconds).
func newFilingID(environment string) string {
	return fmt.Sprintf("fil_%s_%s", environment, randomHex(12))
}

// Identity describes the authenticated caller, whether a signed-in web user
// or a machine client presenting an API key.
type Identity struct {
	Kind   string // "session" or "api_key"
	UserID string // WorkOS user ID; session, or a user-owned API key
	Email  string // session only
	OrgID  string
	// FeatureFlags are WorkOS feature-flag slugs enabled for the session's
	// user/organization (from the access-token claim). Empty for API keys.
	FeatureFlags []string
}

// HasFeatureFlag reports whether the WorkOS feature flag with the given slug
// is enabled for this identity.
func (i *Identity) HasFeatureFlag(slug string) bool {
	for _, f := range i.FeatureFlags {
		if f == slug {
			return true
		}
	}
	return false
}

// FeatureFlagSandboxSubmissions is the WorkOS feature-flag slug that grants
// web-session callers the ability to file to the HMRC sandbox (ETS).
const FeatureFlagSandboxSubmissions = "sandbox-submissions"

// identityFromContext extracts the identity injected by the auth middlewares.
func identityFromContext(r *http.Request) *Identity {
	id, _ := r.Context().Value(IdentityContextKey).(*Identity)
	return id
}

// FeatureFlagCHFiling is the WorkOS feature-flag slug that grants web-session
// callers the ability to file accounts to Companies House.
//
// The flag gates a new, legally effective filing route that spends real
// Companies House presenter credentials, so it is off by default and rolled
// out per organization. API-key callers are not gated: a key is issued
// contractually, so enabling the route for a key holder is a decision already
// made when the key was issued.
const FeatureFlagCHFiling = "ch-filing"

// IdentityFromRequest returns the authenticated identity resolved by the
// middleware chain, or nil when the request is unauthenticated. It is exported
// so the MCP transport can propagate the caller's identity into the HTTP
// handlers it re-invokes (otherwise per-org scoping would be bypassed).
func IdentityFromRequest(r *http.Request) *Identity {
	return identityFromContext(r)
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
func SessionMiddleware(sessions workos.SessionValidator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if sessions != nil {
				if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
					if claims, err := sessions.Validate(cookie.Value); err == nil {
						id := &Identity{
							Kind:         "session",
							UserID:       claims.UserID,
							Email:        claims.Email,
							OrgID:        claims.OrgID,
							FeatureFlags: claims.FeatureFlags,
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

// SecurityHeadersMiddleware sets hardening headers. The SPA gets a CSP;
// API/MCP responses get MIME-sniffing and framing protection.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/mcp") {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; frame-src 'self' blob:")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
		}
		next.ServeHTTP(w, r)
	})
}

// apiKeyProtected reports whether a path belongs to the machine API surface
// guarded by API-key auth. The web-app surface (SPA assets, /auth) is guarded
// per-route by requireSession instead, and static assets pass through
// entirely.
func apiKeyProtected(path string) bool {
	return strings.HasPrefix(path, "/api/v1/filings") ||
		strings.HasPrefix(path, "/mcp")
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

			// Operator-configured local API keys for development/sandbox. They must
			// be set explicitly in the environment: a hardcoded fallback credential
			// would let anyone who read the source bypass WorkOS auth and submit
			// live filings. Each key is bound to a dedicated non-tenant org so a
			// filing made locally is never attributed to, or readable from, a real
			// organization.
			if key := os.Getenv("KEA_LIVE_KEY"); key != "" && apiKey == key {
				ctx := context.WithValue(r.Context(), SandboxContextKey, false)
				ctx = context.WithValue(ctx, OrgContextKey, localLiveOrg)
				ctx = context.WithValue(ctx, IdentityContextKey, &Identity{Kind: "api_key", OrgID: localLiveOrg})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			if key := os.Getenv("KEA_TEST_KEY"); key != "" && apiKey == key {
				ctx := context.WithValue(r.Context(), SandboxContextKey, true)
				ctx = context.WithValue(ctx, OrgContextKey, localTestOrg)
				ctx = context.WithValue(ctx, IdentityContextKey, &Identity{Kind: "api_key", OrgID: localTestOrg})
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

			// Validate key via WorkOS. The validated record carries the
			// owner: org-owned keys resolve to the organization, user-owned
			// keys also carry the WorkOS user they were issued to.
			keyInfo, err := workosClient.ValidateAPIKey(r.Context(), apiKey)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"success":false,"error":{"code":"unauthorized","message":"Invalid API Key"}}`))
				return
			}

			orgID := keyInfo.OrganizationID()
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

			// The environment for a WorkOS-validated key is inferred from the key
			// value. This is a heuristic (a live key containing "test" would be
			// misrouted to the sandbox and vice versa); the local env-configured
			// keys above use an explicit match instead.
			isSandbox := strings.Contains(apiKey, "test")
			ctx := context.WithValue(r.Context(), SandboxContextKey, isSandbox)
			ctx = context.WithValue(ctx, OrgContextKey, orgID)
			userID := ""
			if keyInfo.Owner != nil && keyInfo.Owner.Type == "user" {
				userID = keyInfo.Owner.ID
			}
			ctx = context.WithValue(ctx, IdentityContextKey, &Identity{Kind: "api_key", UserID: userID, OrgID: orgID})

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Idempotency responses are cached per tenant (org namespace) for a bounded
// window: a replay can never receive another tenant's response body, and
// memory cannot grow without bound. See IdempotencyMiddleware.
const (
	idempotencyTTL        = 24 * time.Hour
	idempotencyMaxEntries = 10_000
)

type cachedResponse struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
}

type cachedEntry struct {
	resp      cachedResponse
	expiresAt time.Time
}

type idempotencyCache struct {
	mu sync.Mutex
	m  map[string]cachedEntry
}

func newIdempotencyCache() *idempotencyCache {
	return &idempotencyCache{m: make(map[string]cachedEntry)}
}

func (c *idempotencyCache) load(key string) (cachedResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok {
		return cachedResponse{}, false
	}
	if time.Now().After(e.expiresAt) {
		delete(c.m, key)
		return cachedResponse{}, false
	}
	return e.resp, true
}

func (c *idempotencyCache) store(key string, resp cachedResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= idempotencyMaxEntries {
		// Expire old entries; if still over budget, drop everything to keep
		// memory bounded rather than letting an untrusted caller grow it.
		now := time.Now()
		for k, e := range c.m {
			if now.After(e.expiresAt) {
				delete(c.m, k)
			}
		}
		if len(c.m) >= idempotencyMaxEntries {
			c.m = make(map[string]cachedEntry)
		}
	}
	c.m[key] = cachedEntry{resp: resp, expiresAt: time.Now().Add(idempotencyTTL)}
}

var idempotencyStore = newIdempotencyCache()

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

		// Draft saves are idempotent upserts server-side (the draft_id in the
		// body selects the row to refresh), so replaying one cannot duplicate
		// anything.
		if r.URL.Path == "/api/v1/filings/drafts" {
			next.ServeHTTP(w, r)
			return
		}

		// Read body to string for hashing
		bodyBytes, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

		// Dry runs are exempt from idempotency. Decode rather than
		// substring-match: JSON.stringify emits "dry_run":true with no
		// space, which a literal check never catches.
		var probe struct {
			DryRun bool `json:"dry_run"`
		}
		if len(bodyBytes) > 0 && json.Unmarshal(bodyBytes, &probe) == nil && probe.DryRun {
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

		// Generate a cache key scoped to the caller's organization so a replay
		// with an identical key+body cannot leak another tenant's response.
		ns := "anon"
		if id := identityFromContext(r); id != nil && id.OrgID != "" {
			ns = id.OrgID
		}
		hasher := sha256.New()
		hasher.Write([]byte(ns))
		hasher.Write([]byte(idempotencyKey))
		hasher.Write(bodyBytes)
		cacheKey := ns + "|" + hex.EncodeToString(hasher.Sum(nil))

		if cached, ok := idempotencyStore.load(cacheKey); ok {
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
			idempotencyStore.store(cacheKey, cachedResponse{
				StatusCode: rec.statusCode,
				Body:       rec.body.Bytes(),
				Headers:    rec.Header().Clone(),
			})
		}
	})
}
