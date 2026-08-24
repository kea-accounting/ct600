package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"kea-api/internal/workos"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApiKeyMiddleware(t *testing.T) {
	// Setup test keys
	testLiveKey := "test_live_key_123"
	testSandboxKey := "test_sandbox_key_456"

	os.Setenv("KEA_LIVE_KEY", testLiveKey)
	os.Setenv("KEA_TEST_KEY", testSandboxKey)
	defer os.Unsetenv("KEA_LIVE_KEY")
	defer os.Unsetenv("KEA_TEST_KEY")

	// Create a dummy handler to pass to the middleware
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isSandbox, ok := r.Context().Value(SandboxContextKey).(bool)
		if ok && isSandbox {
			w.WriteHeader(http.StatusAccepted) // Use 202 to signify sandbox for testing
		} else {
			w.WriteHeader(http.StatusOK) // Use 200 to signify live
		}
	})

	middleware := ApiKeyMiddleware(nil)(nextHandler)

	tests := []struct {
		name           string
		path           string
		apiKey         string
		expectedStatus int
		expectedBody   string
	}{
		{
			name:           "allow /health without key",
			path:           "/api/v1/health",
			apiKey:         "",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "allow /docs without key",
			path:           "/docs",
			apiKey:         "",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "allow /swagger.yaml without key",
			path:           "/swagger.yaml",
			apiKey:         "",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "allow /swagger.yml without key",
			path:           "/swagger.yml",
			apiKey:         "",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "missing key returns 401",
			path:           "/api/v1/filings",
			apiKey:         "",
			expectedStatus: http.StatusUnauthorized,
			expectedBody:   `{"success":false,"error":{"code":"unauthorized","message":"Missing or invalid authorization credentials"}}`,
		},
		{
			name:           "invalid key returns 401",
			path:           "/api/v1/filings",
			apiKey:         "invalid_key",
			expectedStatus: http.StatusUnauthorized,
			expectedBody:   `{"success":false,"error":{"code":"unauthorized","message":"Invalid API Key"}}`,
		},
		{
			name:           "valid live key returns 200 (live context)",
			path:           "/api/v1/filings",
			apiKey:         testLiveKey,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "valid sandbox key returns 202 (sandbox context)",
			path:           "/api/v1/filings",
			apiKey:         testSandboxKey,
			expectedStatus: http.StatusAccepted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tt.path, nil)
			require.NoError(t, err)

			if tt.apiKey != "" {
				req.Header.Set("X-API-Key", tt.apiKey)
			}

			rr := httptest.NewRecorder()
			middleware.ServeHTTP(rr, req)

			assert.Equal(t, tt.expectedStatus, rr.Code)

			if tt.expectedBody != "" {
				assert.Equal(t, tt.expectedBody, rr.Body.String())
				assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			}
		})
	}
}

func TestIdempotencyMiddleware(t *testing.T) {
	// Create a dummy handler to pass to the middleware
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Header", "test-value")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"success":true}`))
	})

	middleware := IdempotencyMiddleware(nextHandler)

	t.Run("ignore non-POST requests", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, "/some/path", nil)
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		middleware.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusCreated, rr.Code)
	})

	t.Run("ignore dry_run requests", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, "/some/path", bytes.NewBufferString(`{"dry_run": true}`))
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		middleware.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusCreated, rr.Code)
	})

	t.Run("ignore dry_run in compact browser JSON", func(t *testing.T) {
		// json.stringify emits no space after the colon; the exemption must
		// not rely on a literal `"dry_run": true` match.
		req, err := http.NewRequest(http.MethodPost, "/some/path",
			bytes.NewBufferString(`{"company_number":"99887766","dry_run":true}`))
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		middleware.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusCreated, rr.Code)
	})

	t.Run("missing idempotency key header", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, "/some/path", bytes.NewBufferString(`{"data": "value"}`))
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		middleware.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Missing Idempotency-Key header")
	})

	t.Run("idempotency key too long", func(t *testing.T) {
		longKey := string(make([]byte, 65))
		for i := range longKey {
			longKey = longKey[:i] + "a" + longKey[i+1:]
		}

		req, err := http.NewRequest(http.MethodPost, "/some/path", bytes.NewBufferString(`{"data": "value"}`))
		require.NoError(t, err)
		req.Header.Set("Idempotency-Key", longKey)

		rr := httptest.NewRecorder()
		middleware.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "exceeds max 64 characters")
	})

	t.Run("successful request caches response", func(t *testing.T) {
		bodyStr := `{"data": "value"}`
		key := "test_key_123"

		// First request - should be processed
		req1, err := http.NewRequest(http.MethodPost, "/some/path", bytes.NewBufferString(bodyStr))
		require.NoError(t, err)
		req1.Header.Set("Idempotency-Key", key)

		rr1 := httptest.NewRecorder()
		middleware.ServeHTTP(rr1, req1)

		assert.Equal(t, http.StatusCreated, rr1.Code)
		assert.Equal(t, "test-value", rr1.Header().Get("X-Test-Header"))
		assert.Equal(t, `{"success":true}`, rr1.Body.String())

		// Second request with same key and body - should return cached response
		req2, err := http.NewRequest(http.MethodPost, "/some/path", bytes.NewBufferString(bodyStr))
		require.NoError(t, err)
		req2.Header.Set("Idempotency-Key", key)

		rr2 := httptest.NewRecorder()
		// Wrap with a new handler that fails, to prove it was cached and didn't hit nextHandler
		failingMiddleware := IdempotencyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("Next handler should not have been called on cached request")
			w.WriteHeader(http.StatusInternalServerError)
		}))
		failingMiddleware.ServeHTTP(rr2, req2)

		assert.Equal(t, http.StatusCreated, rr2.Code)
		assert.Equal(t, "test-value", rr2.Header().Get("X-Test-Header"))
		assert.Equal(t, `{"success":true}`, rr2.Body.String())
	})
}

type mockWorkOSClient struct {
	validateAPIKeyFn     func(ctx context.Context, key string) (*workos.APIKeyInfo, error)
	getOrganizationFn    func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error)
	updateOrganizationFn func(ctx context.Context, orgID, name string) (*workos.OrganizationResponse, error)
	createVaultKVFn      func(ctx context.Context, params *workos.VaultCreateKvParams) (*workos.VaultObject, error)
	readVaultKVByNameFn  func(ctx context.Context, name string) (*workos.VaultObject, error)
	updateVaultKVFn      func(ctx context.Context, id, value, versionID string) (*workos.VaultObject, error)
}

func (m *mockWorkOSClient) CreateVaultKV(ctx context.Context, params *workos.VaultCreateKvParams) (*workos.VaultObject, error) {
	if m.createVaultKVFn != nil {
		return m.createVaultKVFn(ctx, params)
	}
	return &workos.VaultObject{ID: "kv_1", Name: params.Name}, nil
}

func (m *mockWorkOSClient) ReadVaultKVByName(ctx context.Context, name string) (*workos.VaultObject, error) {
	if m.readVaultKVByNameFn != nil {
		return m.readVaultKVByNameFn(ctx, name)
	}
	return &workos.VaultObject{ID: "kv_1", Name: name}, nil
}

func (m *mockWorkOSClient) UpdateVaultKV(ctx context.Context, id, value, versionID string) (*workos.VaultObject, error) {
	if m.updateVaultKVFn != nil {
		return m.updateVaultKVFn(ctx, id, value, versionID)
	}
	return &workos.VaultObject{ID: id}, nil
}

func (m *mockWorkOSClient) DeleteVaultKV(ctx context.Context, id string) error {
	return nil
}

func (m *mockWorkOSClient) ValidateAPIKey(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
	if m.validateAPIKeyFn != nil {
		return m.validateAPIKeyFn(ctx, key)
	}
	return &workos.APIKeyInfo{}, nil
}

func (m *mockWorkOSClient) GetOrganization(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
	if m.getOrganizationFn != nil {
		return m.getOrganizationFn(ctx, orgID)
	}
	return nil, nil
}

func (m *mockWorkOSClient) CreateOrganization(ctx context.Context, name string, metadata map[string]string) (*workos.OrganizationResponse, error) {
	return &workos.OrganizationResponse{ID: "org_new", Name: name, Metadata: metadata}, nil
}

func (m *mockWorkOSClient) UpdateOrganization(ctx context.Context, orgID, name string) (*workos.OrganizationResponse, error) {
	if m.updateOrganizationFn != nil {
		return m.updateOrganizationFn(ctx, orgID, name)
	}
	return &workos.OrganizationResponse{ID: orgID, Name: name}, nil
}

func (m *mockWorkOSClient) CreateOrganizationMembership(ctx context.Context, userID, orgID string) error {
	return nil
}

func (m *mockWorkOSClient) ListUserMemberships(ctx context.Context, userID string) ([]workos.OrganizationMembership, error) {
	return nil, nil
}

func (m *mockWorkOSClient) CreateAPIKey(ctx context.Context, orgID, name string) (*workos.APIKeyCreateResponse, error) {
	return &workos.APIKeyCreateResponse{ID: "key_1", Name: name, Value: "sk_secret"}, nil
}

func (m *mockWorkOSClient) ListAPIKeys(ctx context.Context, orgID string) ([]workos.APIKey, error) {
	return []workos.APIKey{}, nil
}

func (m *mockWorkOSClient) DeleteAPIKey(ctx context.Context, keyID string) error {
	return nil
}

func TestApiKeyMiddleware_WorkOS(t *testing.T) {
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isSandbox, ok := r.Context().Value(SandboxContextKey).(bool)
		if ok && isSandbox {
			w.WriteHeader(http.StatusAccepted) // Use 202 for sandbox
		} else {
			w.WriteHeader(http.StatusOK) // Use 200 for live
		}
	})

	tests := []struct {
		name              string
		authHeader        string
		xApiKeyHeader     string
		validateAPIKeyFn  func(ctx context.Context, key string) (*workos.APIKeyInfo, error)
		getOrganizationFn func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error)
		expectedStatus    int
		expectedBody      string
	}{
		{
			name:       "valid api key and organization with sufficient credits",
			authHeader: "Bearer sk_live_validkey",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{"credits": "100"},
				}, nil
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:       "valid test api key (sandbox context)",
			authHeader: "Bearer sk_test_validkey",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{"credits": "50"},
				}, nil
			},
			expectedStatus: http.StatusAccepted,
		},
		{
			name:          "valid api key passed via X-API-Key fallback",
			xApiKeyHeader: "sk_live_validkey",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{"credits": "10"},
				}, nil
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:       "invalid api key",
			authHeader: "Bearer sk_invalid",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return nil, errors.New("invalid key")
			},
			expectedStatus: http.StatusUnauthorized,
			expectedBody:   `{"success":false,"error":{"code":"unauthorized","message":"Invalid API Key"}}`,
		},
		{
			name:       "organization not associated (orgID empty)",
			authHeader: "Bearer sk_valid_but_no_org",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: ""}}, nil
			},
			expectedStatus: http.StatusForbidden,
			expectedBody:   `{"success":false,"error":{"code":"forbidden","message":"API Key is not associated with an organization"}}`,
		},
		{
			name:       "organization retrieval failed",
			authHeader: "Bearer sk_valid",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_error"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return nil, errors.New("retrieval failed")
			},
			expectedStatus: http.StatusForbidden,
			expectedBody:   `{"success":false,"error":{"code":"forbidden","message":"Failed to retrieve organization details"}}`,
		},
		{
			name:       "organization has no credits metadata",
			authHeader: "Bearer sk_valid",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{},
				}, nil
			},
			expectedStatus: http.StatusPaymentRequired,
			expectedBody:   `{"success":false,"error":{"code":"insufficient_credits","message":"Organization has no credits metadata"}}`,
		},
		{
			name:       "organization has zero credits",
			authHeader: "Bearer sk_valid",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{"credits": "0"},
				}, nil
			},
			expectedStatus: http.StatusPaymentRequired,
			expectedBody:   `{"success":false,"error":{"code":"insufficient_credits","message":"Organization has no credits available"}}`,
		},
		{
			name:       "organization has negative credits",
			authHeader: "Bearer sk_valid",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{"credits": "-5"},
				}, nil
			},
			expectedStatus: http.StatusPaymentRequired,
			expectedBody:   `{"success":false,"error":{"code":"insufficient_credits","message":"Organization has no credits available"}}`,
		},
		{
			name:       "organization has invalid credits string",
			authHeader: "Bearer sk_valid",
			validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
				return &workos.APIKeyInfo{Owner: &workos.APIKeyOwner{Type: "organization", ID: "org_123"}}, nil
			},
			getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
				return &workos.OrganizationResponse{
					ID:       "org_123",
					Name:     "Test Org",
					Metadata: map[string]string{"credits": "abc"},
				}, nil
			},
			expectedStatus: http.StatusPaymentRequired,
			expectedBody:   `{"success":false,"error":{"code":"insufficient_credits","message":"Organization has no credits available"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockWorkOSClient{
				validateAPIKeyFn:  tt.validateAPIKeyFn,
				getOrganizationFn: tt.getOrganizationFn,
			}

			middleware := ApiKeyMiddleware(mockClient)(nextHandler)

			req, err := http.NewRequest(http.MethodGet, "/api/v1/filings", nil)
			require.NoError(t, err)

			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			if tt.xApiKeyHeader != "" {
				req.Header.Set("X-API-Key", tt.xApiKeyHeader)
			}

			rr := httptest.NewRecorder()
			middleware.ServeHTTP(rr, req)

			assert.Equal(t, tt.expectedStatus, rr.Code)

			if tt.expectedBody != "" {
				assert.Equal(t, tt.expectedBody, rr.Body.String())
				assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			}
		})
	}
}

func TestApiKeyMiddleware_UserOwnedKeyCarriesUserID(t *testing.T) {
	var gotIdentity *Identity
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIdentity = identityFromContext(r)
		w.WriteHeader(http.StatusOK)
	})

	mockClient := &mockWorkOSClient{
		validateAPIKeyFn: func(ctx context.Context, key string) (*workos.APIKeyInfo, error) {
			return &workos.APIKeyInfo{
				ID: "key_1",
				Owner: &workos.APIKeyOwner{
					Type:           "user",
					ID:             "user_1",
					OrganizationID: "org_123",
				},
			}, nil
		},
		getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
			return &workos.OrganizationResponse{ID: "org_123", Metadata: map[string]string{"credits": "10"}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/filings", nil)
	req.Header.Set("Authorization", "Bearer sk_user_key")
	rr := httptest.NewRecorder()

	ApiKeyMiddleware(mockClient)(nextHandler).ServeHTTP(rr, req)

	require.NotNil(t, gotIdentity)
	assert.Equal(t, "user_1", gotIdentity.UserID)
	assert.Equal(t, "org_123", gotIdentity.OrgID)
	assert.Equal(t, "api_key", gotIdentity.Kind)
}
