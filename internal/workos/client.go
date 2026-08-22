package workos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// WorkOSClient defines the interface for interacting with the WorkOS API.
type WorkOSClient interface {
	ValidateAPIKey(ctx context.Context, key string) (string, error)
	GetOrganization(ctx context.Context, orgID string) (*OrganizationResponse, error)
}

// Client implements the WorkOSClient interface using net/http.
type Client struct {
	apiKey     string
	apiURL     string
	httpClient *http.Client
}

// NewClient creates a new WorkOS client.
func NewClient(apiKey string, apiURL string) *Client {
	if apiURL == "" {
		apiURL = "https://api.workos.com"
	}
	return &Client{
		apiKey: apiKey,
		apiURL: apiURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// APIKeyInfo represents the nested structure inside the key validation response.
type APIKeyInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	OrganizationID string `json:"organization_id"`
}

// APIKeyValidationResponse represents the response from POST /api_keys/validations.
type APIKeyValidationResponse struct {
	APIKey *APIKeyInfo `json:"api_key"`
}

// OrganizationResponse represents the response from GET /organizations/{id}.
type OrganizationResponse struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Metadata map[string]string `json:"metadata"`
}

// ValidateAPIKey calls WorkOS to check if the user-provided API key is valid.
func (c *Client) ValidateAPIKey(ctx context.Context, key string) (string, error) {
	reqBody, err := json.Marshal(map[string]string{"value": key})
	if err != nil {
		return "", fmt.Errorf("failed to marshal request body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/api_keys/validations", c.apiURL), bytes.NewBuffer(reqBody))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return "", fmt.Errorf("unauthorized calling workos validation API")
	} else if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("workos validation api returned status: %d", resp.StatusCode)
	}

	var valResp APIKeyValidationResponse
	if err := json.NewDecoder(resp.Body).Decode(&valResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	if valResp.APIKey == nil {
		return "", fmt.Errorf("invalid api key")
	}

	if valResp.APIKey.OrganizationID == "" {
		return "", fmt.Errorf("api key is not associated with an organization")
	}

	return valResp.APIKey.OrganizationID, nil
}

// GetOrganization retrieves the organization metadata from WorkOS.
func (c *Client) GetOrganization(ctx context.Context, orgID string) (*OrganizationResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/organizations/%s", c.apiURL, orgID), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("organization not found: %s", orgID)
	} else if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("workos organization api returned status: %d", resp.StatusCode)
	}

	var orgResp OrganizationResponse
	if err := json.NewDecoder(resp.Body).Decode(&orgResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &orgResp, nil
}
