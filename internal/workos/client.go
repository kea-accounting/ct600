package workos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// WorkOSClient defines the interface for interacting with the WorkOS API.
type WorkOSClient interface {
	ValidateAPIKey(ctx context.Context, key string) (*APIKeyInfo, error)
	GetOrganization(ctx context.Context, orgID string) (*OrganizationResponse, error)
	CreateOrganization(ctx context.Context, name string, metadata map[string]string) (*OrganizationResponse, error)
	UpdateOrganization(ctx context.Context, orgID, name string) (*OrganizationResponse, error)
	CreateOrganizationMembership(ctx context.Context, userID, orgID string) error
	ListUserMemberships(ctx context.Context, userID string) ([]OrganizationMembership, error)
	CreateAPIKey(ctx context.Context, orgID, name string) (*APIKeyCreateResponse, error)
	ListAPIKeys(ctx context.Context, orgID string) ([]APIKey, error)
	DeleteAPIKey(ctx context.Context, keyID string) error
	CreateVaultKV(ctx context.Context, params *VaultCreateKvParams) (*VaultObject, error)
	ReadVaultKVByName(ctx context.Context, name string) (*VaultObject, error)
	UpdateVaultKV(ctx context.Context, id, value, versionID string) (*VaultObject, error)
	DeleteVaultKV(ctx context.Context, id string) error
}

// AuthKit is the subset of the WorkOS API the web sign-in flow needs. The
// concrete *Client implements it; tests substitute a fake.
type AuthKit interface {
	AuthorizationURL(screenHint, state string) string
	LogoutURL(sessionID, returnTo string) string
	AuthenticateWithCode(ctx context.Context, code string) (*AuthResponse, error)
	AuthenticateWithRefreshToken(ctx context.Context, refreshToken string) (*AuthResponse, error)
	CreateOrganization(ctx context.Context, name string, metadata map[string]string) (*OrganizationResponse, error)
	CreateOrganizationMembership(ctx context.Context, userID, orgID string) error
	ListUserMemberships(ctx context.Context, userID string) ([]OrganizationMembership, error)
	GetUser(ctx context.Context, userID string) (*UserInfo, error)
}

// UserInfo is the subset of the WorkOS user object the app displays.
type UserInfo struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// Client implements the WorkOSClient interface using net/http.
type Client struct {
	apiKey      string
	clientID    string
	apiURL      string
	redirectURI string
	httpClient  *http.Client
}

// NewClient creates a new WorkOS client. clientID and redirectURI are used
// for AuthKit hosted sign-in; pass empty strings when only API-key validation
// is required.
func NewClient(apiKey, clientID, apiURL, redirectURI string) *Client {
	if apiURL == "" {
		apiURL = "https://api.workos.com"
	}
	return &Client{
		apiKey:      apiKey,
		clientID:    clientID,
		apiURL:      apiURL,
		redirectURI: redirectURI,
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

// ClientID returns the WorkOS application client ID.
func (c *Client) ClientID() string { return c.clientID }

// APIURL returns the base API URL.
func (c *Client) APIURL() string { return c.apiURL }

// RedirectURI returns the configured AuthKit redirect URI.
func (c *Client) RedirectURI() string { return c.redirectURI }

// APIKeyOwner identifies who owns an API key. WorkOS nests ownership under
// the owner field: org-owned keys carry owner.type == "organization" and the
// org ID in owner.id; user-owned keys carry owner.type == "user".
type APIKeyOwner struct {
	Type           string `json:"type"`
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id,omitempty"`
}

// APIKeyInfo represents the nested structure inside the key validation response.
type APIKeyInfo struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Owner           *APIKeyOwner `json:"owner,omitempty"`
	LegacyOrgID     string       `json:"organization_id,omitempty"` // legacy top-level shape
	ObfuscatedValue string       `json:"obfuscated_value,omitempty"`
	Permissions     []string     `json:"permissions,omitempty"`
	ExpiresAt       string       `json:"expires_at,omitempty"`
	LastUsedAt      string       `json:"last_used_at,omitempty"`
	CreatedAt       string       `json:"created_at,omitempty"`
	UpdatedAt       string       `json:"updated_at,omitempty"`
}

// OrganizationID resolves the owning organization regardless of response
// shape, preferring the current owner nesting and falling back to the legacy
// top-level field.
func (k *APIKeyInfo) OrganizationID() string {
	if k.Owner != nil {
		if k.Owner.Type == "organization" {
			return k.Owner.ID
		}
		if k.Owner.OrganizationID != "" {
			return k.Owner.OrganizationID
		}
	}
	return k.LegacyOrgID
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

// AuthResponse is returned by the token endpoint after a code or refresh-token
// exchange.
type AuthResponse struct {
	User struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"user"`
	OrganizationID string `json:"organization_id"`
	AccessToken    string `json:"access_token"`
	RefreshToken   string `json:"refresh_token"`
}

// APIKey is a WorkOS API key as returned by the list endpoint. The raw value
// is never returned by list; only the obfuscated form.
type APIKey struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	ObfuscatedValue string `json:"obfuscated_value"`
	CreatedAt       string `json:"created_at"`
	ExpiresAt       string `json:"expires_at,omitempty"`
	LastUsedAt      string `json:"last_used_at,omitempty"`
}

// APIKeyCreateResponse is returned once on creation and carries the raw value.
type APIKeyCreateResponse struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Value           string `json:"value"`
	ObfuscatedValue string `json:"obfuscated_value,omitempty"`
	CreatedAt       string `json:"created_at"`
}

type apiKeyListResponse struct {
	Data []APIKey `json:"data"`
}

// do issues an authenticated request and decodes the JSON body into out.
func (c *Client) do(ctx context.Context, method, path string, body interface{}, out interface{}) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.apiURL+path, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("workos api %s %s returned status: %d: %s", method, path, resp.StatusCode, string(raw))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("failed to decode workos response: %w", err)
		}
	}
	return nil
}

// ValidateAPIKey calls WorkOS to check if the user-provided API key is valid
// and returns the validated key record, which carries its owner (an
// organization or a user) and organization association.
func (c *Client) ValidateAPIKey(ctx context.Context, key string) (*APIKeyInfo, error) {
	var valResp APIKeyValidationResponse
	err := c.do(ctx, http.MethodPost, "/api_keys/validations", map[string]string{"value": key}, &valResp)
	if err != nil {
		return nil, fmt.Errorf("unauthorized calling workos validation API: %w", err)
	}

	if valResp.APIKey == nil {
		return nil, fmt.Errorf("invalid api key")
	}

	if valResp.APIKey.OrganizationID() == "" {
		return nil, fmt.Errorf("api key is not associated with an organization")
	}
	return valResp.APIKey, nil
}

// GetOrganization retrieves the organization metadata from WorkOS.
func (c *Client) GetOrganization(ctx context.Context, orgID string) (*OrganizationResponse, error) {
	var org OrganizationResponse
	err := c.do(ctx, http.MethodGet, "/organizations/"+orgID, nil, &org)
	if err != nil {
		return nil, fmt.Errorf("organization not found: %s", orgID)
	}
	return &org, nil
}

// CreateOrganization provisions a new organization with optional metadata.
func (c *Client) CreateOrganization(ctx context.Context, name string, metadata map[string]string) (*OrganizationResponse, error) {
	body := map[string]interface{}{"name": name}
	if len(metadata) > 0 {
		body["metadata"] = metadata
	}
	var org OrganizationResponse
	if err := c.do(ctx, http.MethodPost, "/organizations", body, &org); err != nil {
		return nil, err
	}
	return &org, nil
}

// UpdateOrganization changes mutable organization fields; currently only the
// display name.
func (c *Client) UpdateOrganization(ctx context.Context, orgID, name string) (*OrganizationResponse, error) {
	var org OrganizationResponse
	if err := c.do(ctx, http.MethodPatch, "/organizations/"+orgID, map[string]string{"name": name}, &org); err != nil {
		return nil, err
	}
	return &org, nil
}

// CreateOrganizationMembership attaches a user to an organization.
func (c *Client) CreateOrganizationMembership(ctx context.Context, userID, orgID string) error {
	body := map[string]string{"user_id": userID, "organization_id": orgID}
	return c.do(ctx, http.MethodPost, "/user_management/organization_memberships", body, nil)
}

// OrganizationMembership is the subset of a WorkOS membership the app needs.
type OrganizationMembership struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	UserID         string `json:"user_id"`
	Status         string `json:"status"`
}

type organizationMembershipListResponse struct {
	Data []OrganizationMembership `json:"data"`
}

// ListUserMemberships returns the user's existing organization memberships,
// used to reuse an already-provisioned org instead of creating another one.
func (c *Client) ListUserMemberships(ctx context.Context, userID string) ([]OrganizationMembership, error) {
	var list organizationMembershipListResponse
	if err := c.do(ctx, http.MethodGet, "/user_management/organization_memberships?user_id="+url.QueryEscape(userID), nil, &list); err != nil {
		return nil, err
	}
	return list.Data, nil
}

// CreateAPIKey creates an organization-owned API key. The returned value is
// shown exactly once and cannot be retrieved again.
func (c *Client) CreateAPIKey(ctx context.Context, orgID, name string) (*APIKeyCreateResponse, error) {
	body := map[string]string{"name": name}
	var key APIKeyCreateResponse
	if err := c.do(ctx, http.MethodPost, "/organizations/"+orgID+"/api_keys", body, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// ListAPIKeys lists an organization's API keys (obfuscated values only).
func (c *Client) ListAPIKeys(ctx context.Context, orgID string) ([]APIKey, error) {
	var list apiKeyListResponse
	if err := c.do(ctx, http.MethodGet, "/organizations/"+orgID+"/api_keys", nil, &list); err != nil {
		return nil, err
	}
	return list.Data, nil
}

// DeleteAPIKey revokes an API key permanently.
func (c *Client) DeleteAPIKey(ctx context.Context, keyID string) error {
	return c.do(ctx, http.MethodDelete, "/api_keys/"+keyID, nil, nil)
}

// AuthorizationURL builds the hosted AuthKit sign-in/sign-up URL. screenHint
// is "sign-in" or "sign-up".
func (c *Client) AuthorizationURL(screenHint, state string) string {
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", c.clientID)
	q.Set("redirect_uri", c.redirectURI)
	q.Set("provider", "authkit")
	if screenHint != "" {
		q.Set("screen_hint", screenHint)
	}
	if state != "" {
		q.Set("state", state)
	}
	return c.apiURL + "/user_management/authorize?" + q.Encode()
}

// LogoutURL builds the WorkOS session logout URL.
func (c *Client) LogoutURL(sessionID, returnTo string) string {
	q := url.Values{}
	q.Set("session_id", sessionID)
	if returnTo != "" {
		q.Set("return_to", returnTo)
	}
	return c.apiURL + "/user_management/sessions/logout?" + q.Encode()
}

// AuthenticateWithCode exchanges an authorization code for a session.
func (c *Client) AuthenticateWithCode(ctx context.Context, code string) (*AuthResponse, error) {
	body := map[string]string{
		"client_id":     c.clientID,
		"client_secret": c.apiKey,
		"grant_type":    "authorization_code",
		"code":          code,
	}
	var auth AuthResponse
	if err := c.do(ctx, http.MethodPost, "/user_management/authenticate", body, &auth); err != nil {
		return nil, err
	}
	return &auth, nil
}

// AuthenticateWithRefreshToken exchanges a refresh token for new tokens. The
// returned refresh token rotates and must replace the stored one.
func (c *Client) AuthenticateWithRefreshToken(ctx context.Context, refreshToken string) (*AuthResponse, error) {
	body := map[string]string{
		"client_id":     c.clientID,
		"client_secret": c.apiKey,
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
	}
	var auth AuthResponse
	if err := c.do(ctx, http.MethodPost, "/user_management/authenticate", body, &auth); err != nil {
		return nil, err
	}
	return &auth, nil
}

// GetUser fetches a WorkOS user by ID.
func (c *Client) GetUser(ctx context.Context, userID string) (*UserInfo, error) {
	var user UserInfo
	if err := c.do(ctx, http.MethodGet, "/user_management/users/"+userID, nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}
