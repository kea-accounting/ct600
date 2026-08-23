package workos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_ValidateAPIKey(t *testing.T) {
	newServer := func(t *testing.T, handler http.HandlerFunc) *httptest.Server {
		t.Helper()
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		return server
	}

	t.Run("successful validation with legacy top-level organization_id", func(t *testing.T) {
		server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api_keys/validations", r.URL.Path)
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "Bearer my-secret-key", r.Header.Get("Authorization"))

			var body map[string]string
			err := json.NewDecoder(r.Body).Decode(&body)
			require.NoError(t, err)
			assert.Equal(t, "user-key-123", body["value"])

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"api_key": {
					"id": "key_1",
					"name": "Production Key",
					"organization_id": "org_abc"
				}
			}`))
		})

		client := NewClient("my-secret-key", "", server.URL, "")
		info, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.NoError(t, err)
		assert.Equal(t, "org_abc", info.OrganizationID())
	})

	t.Run("successful validation with owner nesting", func(t *testing.T) {
		server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"api_key": {
					"id": "key_1",
					"name": "Production Key",
					"owner": {"type": "organization", "id": "org_owner"}
				}
			}`))
		})

		client := NewClient("my-secret-key", "", server.URL, "")
		info, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.NoError(t, err)
		assert.Equal(t, "org_owner", info.OrganizationID())
		assert.Equal(t, "organization", info.Owner.Type)
	})

	t.Run("user-owned key resolves organization_id from owner", func(t *testing.T) {
		server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"api_key": {
					"id": "key_1",
					"owner": {"type": "user", "id": "user_1", "organization_id": "org_user"}
				}
			}`))
		})

		client := NewClient("my-secret-key", "", server.URL, "")
		info, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.NoError(t, err)
		assert.Equal(t, "org_user", info.OrganizationID())
		assert.Equal(t, "user", info.Owner.Type)
		assert.Equal(t, "user_1", info.Owner.ID)
	})

	t.Run("non-200 status", func(t *testing.T) {
		server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		})

		client := NewClient("my-secret-key", "", server.URL, "")
		_, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unauthorized calling workos validation API")
		assert.Contains(t, err.Error(), "status: 400")
	})

	t.Run("invalid key (api_key null)", func(t *testing.T) {
		server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"api_key": null}`))
		})

		client := NewClient("my-secret-key", "", server.URL, "")
		_, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid api key")
	})

	t.Run("api key missing organization association", func(t *testing.T) {
		server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"api_key": {
					"id": "key_1",
					"name": "Production Key",
					"owner": {"type": "organization", "id": ""}
				}
			}`))
		})

		client := NewClient("my-secret-key", "", server.URL, "")
		_, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "api key is not associated with an organization")
	})
}

func TestClient_GetOrganization(t *testing.T) {
	t.Run("successful retrieval", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/organizations/org_abc", r.URL.Path)
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "Bearer my-secret-key", r.Header.Get("Authorization"))

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "org_abc",
				"name": "Test Org",
				"metadata": {"credits": "50"}
			}`))
		}))
		defer server.Close()

		client := NewClient("my-secret-key", "", server.URL, "")
		org, err := client.GetOrganization(context.Background(), "org_abc")
		require.NoError(t, err)
		assert.Equal(t, "org_abc", org.ID)
		assert.Equal(t, "Test Org", org.Name)
		assert.Equal(t, "50", org.Metadata["credits"])
	})

	t.Run("not found status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		client := NewClient("my-secret-key", "", server.URL, "")
		_, err := client.GetOrganization(context.Background(), "org_abc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "organization not found: org_abc")
	})
}

func TestClient_CreateOrganization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/organizations", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)

		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "Gary Ltd", body["name"])
		metadata := body["metadata"].(map[string]interface{})
		assert.Equal(t, "5", metadata["credits"])

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id": "org_new", "name": "Gary Ltd", "metadata": {"credits": "5"}}`))
	}))
	defer server.Close()

	client := NewClient("my-secret-key", "", server.URL, "")
	org, err := client.CreateOrganization(context.Background(), "Gary Ltd", map[string]string{"credits": "5"})
	require.NoError(t, err)
	assert.Equal(t, "org_new", org.ID)
}

func TestClient_APIKeyManagement(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /organizations/org_abc/api_keys", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "Production Key", body["name"])
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id": "key_1", "name": "Production Key", "value": "sk_live_secret", "created_at": "2026-01-01T00:00:00Z"}`))
	})
	mux.HandleFunc("GET /organizations/org_abc/api_keys", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data": [{"id": "key_1", "name": "Production Key", "obfuscated_value": "sk_...cret", "created_at": "2026-01-01T00:00:00Z"}]}`))
	})
	mux.HandleFunc("DELETE /api_keys/key_1", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient("my-secret-key", "", server.URL, "")

	created, err := client.CreateAPIKey(context.Background(), "org_abc", "Production Key")
	require.NoError(t, err)
	assert.Equal(t, "sk_live_secret", created.Value)

	keys, err := client.ListAPIKeys(context.Background(), "org_abc")
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "sk_...cret", keys[0].ObfuscatedValue)

	require.NoError(t, client.DeleteAPIKey(context.Background(), "key_1"))
}

func TestClient_AuthorizationURL(t *testing.T) {
	client := NewClient("secret", "client_123", "", "https://app.example.com/auth/callback")
	u := client.AuthorizationURL("sign-up", "state_abc")
	assert.Contains(t, u, "https://api.workos.com/user_management/authorize?")
	assert.Contains(t, u, "client_id=client_123")
	assert.Contains(t, u, "provider=authkit")
	assert.Contains(t, u, "screen_hint=sign-up")
	assert.Contains(t, u, "state=state_abc")
	assert.Contains(t, u, "redirect_uri=https%3A%2F%2Fapp.example.com%2Fauth%2Fcallback")
}

func TestClient_AuthenticateWithCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/user_management/authenticate", r.URL.Path)
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "authorization_code", body["grant_type"])
		assert.Equal(t, "code_123", body["code"])
		assert.Equal(t, "client_123", body["client_id"])

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"user": {"id": "user_1", "email": "gary@example.com", "first_name": "Gary", "last_name": "T"},
			"organization_id": "org_abc",
			"access_token": "jwt-token",
			"refresh_token": "refresh-1"
		}`))
	}))
	defer server.Close()

	client := NewClient("my-secret-key", "client_123", server.URL, "")
	auth, err := client.AuthenticateWithCode(context.Background(), "code_123")
	require.NoError(t, err)
	assert.Equal(t, "user_1", auth.User.ID)
	assert.Equal(t, "org_abc", auth.OrganizationID)
	assert.Equal(t, "jwt-token", auth.AccessToken)
	assert.Equal(t, "refresh-1", auth.RefreshToken)
}

func TestClient_CreateOrganizationMembership(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/user_management/organization_memberships", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "user_1", body["user_id"])
		assert.Equal(t, "org_new", body["organization_id"])
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewClient("my-secret-key", "client_123", server.URL, "")
	require.NoError(t, client.CreateOrganizationMembership(context.Background(), "user_1", "org_new"))
}

func TestClient_ListUserMemberships(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/user_management/organization_memberships", r.URL.Path)
		assert.Equal(t, "user_1", r.URL.Query().Get("user_id"))
		_, _ = w.Write([]byte(`{
			"object": "list",
			"data": [
				{"id": "om_1", "organization_id": "org_existing", "user_id": "user_1", "status": "active"}
			]
		}`))
	}))
	defer server.Close()

	client := NewClient("my-secret-key", "client_123", server.URL, "")
	memberships, err := client.ListUserMemberships(context.Background(), "user_1")
	require.NoError(t, err)
	require.Len(t, memberships, 1)
	assert.Equal(t, "org_existing", memberships[0].OrganizationID)
}

func TestClient_UpdateOrganization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/organizations/org_1", r.URL.Path)
		assert.Equal(t, http.MethodPatch, r.Method)
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "Gary T", body["name"])
		_, _ = w.Write([]byte(`{"id": "org_1", "name": "Gary T", "metadata": {"credits": "100"}}`))
	}))
	defer server.Close()

	client := NewClient("my-secret-key", "", server.URL, "")
	org, err := client.UpdateOrganization(context.Background(), "org_1", "Gary T")
	require.NoError(t, err)
	assert.Equal(t, "Gary T", org.Name)
	assert.Equal(t, map[string]string{"credits": "100"}, org.Metadata)
}

func TestAPIKeyInfo_OrganizationID(t *testing.T) {
	t.Run("org owner wins over legacy field", func(t *testing.T) {
		k := &APIKeyInfo{Owner: &APIKeyOwner{Type: "organization", ID: "org_owner"}, LegacyOrgID: "org_legacy"}
		assert.Equal(t, "org_owner", k.OrganizationID())
	})

	t.Run("falls back to legacy field", func(t *testing.T) {
		k := &APIKeyInfo{LegacyOrgID: "org_legacy"}
		assert.Equal(t, "org_legacy", k.OrganizationID())
	})
}
