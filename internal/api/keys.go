package api

import (
	"encoding/json"
	"log"
	"net/http"

	"kea-api/internal/workos"
)

// HandleListKeys lists the caller organization's WorkOS API keys. Raw values
// are never returned; only obfuscated forms.
func (api *API) HandleListKeys(w http.ResponseWriter, r *http.Request) {
	if api.WorkOSClient == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("workos_unconfigured", "WorkOS is not configured"))
		return
	}
	id := identityFromContext(r)

	keys, err := api.WorkOSClient.ListAPIKeys(r.Context(), id.OrgID)
	if err != nil {
		log.Printf("keys list: %v", err)
		writeJSON(w, http.StatusBadGateway, apiErr("workos_error", "Failed to retrieve API keys"))
		return
	}
	if keys == nil {
		keys = []workos.APIKey{}
	}
	writeJSON(w, http.StatusOK, okResponse(map[string]interface{}{"keys": keys}))
}

// CreateKeyRequest names a new API key.
type CreateKeyRequest struct {
	Name string `json:"name"`
}

// HandleCreateKey creates an organization-owned WorkOS API key. The raw
// value is returned exactly once and cannot be retrieved again.
func (api *API) HandleCreateKey(w http.ResponseWriter, r *http.Request) {
	if api.WorkOSClient == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("workos_unconfigured", "WorkOS is not configured"))
		return
	}
	id := identityFromContext(r)

	var payload CreateKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", err.Error()))
		return
	}
	if payload.Name == "" {
		writeJSON(w, http.StatusBadRequest, apiErr("invalid_request", "name is required"))
		return
	}

	key, err := api.WorkOSClient.CreateAPIKey(r.Context(), id.OrgID, payload.Name)
	if err != nil {
		log.Printf("keys create: %v", err)
		writeJSON(w, http.StatusBadGateway, apiErr("workos_error", "Failed to create API key"))
		return
	}
	writeJSON(w, http.StatusCreated, okResponse(key))
}

// HandleDeleteKey revokes one of the caller organization's API keys. The key
// must belong to the caller's organization.
func (api *API) HandleDeleteKey(w http.ResponseWriter, r *http.Request) {
	if api.WorkOSClient == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiErr("workos_unconfigured", "WorkOS is not configured"))
		return
	}
	id := identityFromContext(r)
	keyID := r.PathValue("key_id")

	// Confirm ownership before deleting: WorkOS key IDs are global.
	owned := false
	if keys, err := api.WorkOSClient.ListAPIKeys(r.Context(), id.OrgID); err == nil {
		for _, k := range keys {
			if k.ID == keyID {
				owned = true
				break
			}
		}
	}
	if !owned {
		writeJSON(w, http.StatusNotFound, apiErr("not_found", "API key not found"))
		return
	}

	if err := api.WorkOSClient.DeleteAPIKey(r.Context(), keyID); err != nil {
		log.Printf("keys delete: %v", err)
		writeJSON(w, http.StatusBadGateway, apiErr("workos_error", "Failed to delete API key"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
