package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"sync"
)

type contextKey string

const (
	SandboxContextKey contextKey = "sandbox"
)

func ApiKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// allow /health path to pass through unauthenticated
		if r.URL.Path == "/health" || r.URL.Path == "/openapi.yml" || r.URL.Path == "/swagger.yaml" || r.URL.Path == "/swagger.yml" || r.URL.Path == "/docs" || r.URL.Path == "/docs/" || r.URL.Path == "/preview/accounts" || r.URL.Path == "/preview/ixbrl" || r.URL.Path == "/prefill" {
			next.ServeHTTP(w, r)
			return
		}

		apiKey := r.Header.Get("X-API-Key")
		if apiKey == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"success":false,"error":{"code":"unauthorized","message":"Missing X-API-Key header"}}`))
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

		if apiKey != liveKey && apiKey != testKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"success":false,"error":{"code":"unauthorized","message":"Invalid API Key"}}`))
			return
		}

		isSandbox := apiKey == testKey
		ctx := context.WithValue(r.Context(), SandboxContextKey, isSandbox)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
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

// Simple rate limiter could also live here
