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
	t.Run("successful validation", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
		orgID, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.NoError(t, err)
		assert.Equal(t, "org_abc", orgID)
	})

	t.Run("unauthorized status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
		_, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unauthorized calling workos validation API")
	})

	t.Run("non-200 status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
		_, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "workos validation api returned status: 400")
	})

	t.Run("invalid key (api_key null)", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"api_key": null
			}`))
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
		_, err := client.ValidateAPIKey(context.Background(), "user-key-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid api key")
	})

	t.Run("api key missing organization association", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"api_key": {
					"id": "key_1",
					"name": "Production Key",
					"organization_id": ""
				}
			}`))
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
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
				"metadata": {
					"credits": "50"
				}
			}`))
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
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

		client := NewClient("my-secret-key", server.URL)
		_, err := client.GetOrganization(context.Background(), "org_abc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "organization not found: org_abc")
	})

	t.Run("non-200 status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()

		client := NewClient("my-secret-key", server.URL)
		_, err := client.GetOrganization(context.Background(), "org_abc")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "workos organization api returned status: 500")
	})
}
