package workos

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// MOCK_MODE replacements for the WorkOS API: everything runs in-process, no
// network calls, deterministic dummy data. Enabled only when the server is
// started with MOCK_MODE=true; never select it in production.

const (
	// MockOrgID is the organization every mock identity belongs to.
	MockOrgID = "org_mock"
	// MockUserID is the fixed signed-in user in mock mode.
	MockUserID = "user_mock"

	mockEmail       = "dev@kea.local"
	mockIssuer      = "mock://kea-api"
	mockSigningKey  = "mock-signing-key-do-not-use-outside-mock-mode"
	mockCredits     = "100"
	mockAccessToken = "mock-access-token"
)

// MockClient satisfies both WorkOSClient and AuthKit with in-memory dummy
// data: one organization with starter credits, a fixed user, and an
// in-memory list of API keys.
type MockClient struct {
	mu     sync.Mutex
	keySeq int
	keys   []APIKey

	vault map[string]*VaultObject
}

// NewMockClient builds the mock WorkOS replacement.
func NewMockClient() *MockClient {
	return &MockClient{vault: make(map[string]*VaultObject)}
}

func randomHexMock(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	return hex.EncodeToString(b)
}

func mockUser() struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
} {
	return struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}{ID: MockUserID, Email: mockEmail, FirstName: "Dev", LastName: "User"}
}

// --- WorkOSClient ---

// ValidateAPIKey accepts every non-empty key and attributes it to the mock
// organization.
func (m *MockClient) ValidateAPIKey(_ context.Context, key string) (*APIKeyInfo, error) {
	if key == "" {
		return nil, fmt.Errorf("mock: empty api key")
	}
	return &APIKeyInfo{
		ID:   "akey_mock",
		Name: "Mock API Key",
		Owner: &APIKeyOwner{
			Type: "organization",
			ID:   MockOrgID,
		},
	}, nil
}

// GetOrganization returns the mock organization with starter credits for any
// id, so org-scoped lookups always succeed.
func (m *MockClient) GetOrganization(_ context.Context, orgID string) (*OrganizationResponse, error) {
	if orgID == "" {
		orgID = MockOrgID
	}
	return &OrganizationResponse{
		ID:       orgID,
		Name:     "Mock Organization",
		Metadata: map[string]string{"credits": mockCredits},
	}, nil
}

// CreateOrganization reuses the single mock organization.
func (m *MockClient) CreateOrganization(_ context.Context, name string, metadata map[string]string) (*OrganizationResponse, error) {
	if metadata == nil {
		metadata = map[string]string{}
	}
	if _, ok := metadata["credits"]; !ok {
		metadata["credits"] = mockCredits
	}
	return &OrganizationResponse{ID: MockOrgID, Name: name, Metadata: metadata}, nil
}

// UpdateOrganization accepts renames without storing them.
func (m *MockClient) UpdateOrganization(_ context.Context, orgID, name string) (*OrganizationResponse, error) {
	return &OrganizationResponse{ID: orgID, Name: name, Metadata: map[string]string{"credits": mockCredits}}, nil
}

// CreateOrganizationMembership is a no-op: the fixed user already belongs.
func (m *MockClient) CreateOrganizationMembership(_ context.Context, _, _ string) error { return nil }

// ListUserMemberships always reports the mock membership so first sign-in
// skips provisioning entirely.
func (m *MockClient) ListUserMemberships(_ context.Context, userID string) ([]OrganizationMembership, error) {
	return []OrganizationMembership{{
		ID:             "omemb_mock",
		OrganizationID: MockOrgID,
		UserID:         userID,
		Status:         "active",
	}}, nil
}

// CreateAPIKey records a key in memory and returns its raw value once.
func (m *MockClient) CreateAPIKey(_ context.Context, orgID, name string) (*APIKeyCreateResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keySeq++
	value := "sk_test_mock_" + randomHexMock(12)
	resp := &APIKeyCreateResponse{
		ID:              fmt.Sprintf("akey_mock_%d", m.keySeq),
		Name:            name,
		Value:           value,
		ObfuscatedValue: "sk_test_••••" + value[len(value)-4:],
		CreatedAt:       time.Now().UTC().Format(time.RFC3339),
	}
	m.keys = append(m.keys, APIKey{
		ID:              resp.ID,
		Name:            name,
		ObfuscatedValue: resp.ObfuscatedValue,
		CreatedAt:       resp.CreatedAt,
	})
	return resp, nil
}

// ListAPIKeys returns the in-memory keys (obfuscated values only).
func (m *MockClient) ListAPIKeys(_ context.Context, _ string) ([]APIKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]APIKey, len(m.keys))
	copy(out, m.keys)
	return out, nil
}

// DeleteAPIKey removes the key from the in-memory list.
func (m *MockClient) DeleteAPIKey(_ context.Context, keyID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, k := range m.keys {
		if k.ID == keyID {
			m.keys = append(m.keys[:i], m.keys[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("mock: api key %s not found", keyID)
}

// --- Vault KV (in-memory stand-in for WorkOS Vault) ---

// CreateVaultKV stores the object in memory under its name and id.
func (m *MockClient) CreateVaultKV(_ context.Context, params *VaultCreateKvParams) (*VaultObject, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj := &VaultObject{
		ID:        "vobj_mock_" + randomHexMock(8),
		Name:      params.Name,
		Value:     params.Value,
		VersionID: "v1",
	}
	m.vault[params.Name] = obj
	m.vault[obj.ID] = obj
	return obj, nil
}

// ReadVaultKVByName fetches an object by name; missing names answer 404 so
// IsNotFound keeps working.
func (m *MockClient) ReadVaultKVByName(_ context.Context, name string) (*VaultObject, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if obj, ok := m.vault[name]; ok {
		return obj, nil
	}
	return nil, fmt.Errorf("vault read kv %s: status: 404", name)
}

// UpdateVaultKV replaces the stored value.
func (m *MockClient) UpdateVaultKV(_ context.Context, id, value, versionID string) (*VaultObject, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.vault[id]
	if !ok {
		return nil, fmt.Errorf("vault update kv %s: status: 404", id)
	}
	obj.Value = value
	obj.VersionID = versionID
	return obj, nil
}

// DeleteVaultKV drops both lookup aliases.
func (m *MockClient) DeleteVaultKV(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.vault[id]
	if !ok {
		return nil
	}
	delete(m.vault, obj.Name)
	delete(m.vault, obj.ID)
	return nil
}

// --- AuthKit (dummy hosted sign-in) ---

// AuthorizationURL points at the local dummy sign-in page instead of hosted
// AuthKit, carrying the OAuth state through so the callback validation is
// exercised unchanged.
func (m *MockClient) AuthorizationURL(screenHint, state string) string {
	return "/auth/mock-login?screen_hint=" + screenHint + "&state=" + state
}

// LogoutURL has no upstream session to end; return to the app root.
func (m *MockClient) LogoutURL(_, returnTo string) string { return returnTo }

// AuthenticateWithCode ignores the code and issues a fresh mock session.
func (m *MockClient) AuthenticateWithCode(_ context.Context, _ string) (*AuthResponse, error) {
	return m.newSession(), nil
}

// AuthenticateWithRefreshToken rotates the session exactly like production.
func (m *MockClient) AuthenticateWithRefreshToken(_ context.Context, _ string) (*AuthResponse, error) {
	return m.newSession(), nil
}

// GetUser returns the fixed mock user.
func (m *MockClient) GetUser(_ context.Context, userID string) (*UserInfo, error) {
	return &UserInfo{ID: userID, Email: mockEmail, FirstName: "Dev", LastName: "User"}, nil
}

// newSession mints an access token the mock validator will accept plus a
// rotating refresh token.
func (m *MockClient) newSession() *AuthResponse {
	auth := &AuthResponse{
		RefreshToken: "mock-refresh-" + randomHexMock(16),
	}
	auth.User = mockUser()
	auth.OrganizationID = MockOrgID
	auth.AccessToken = SignMockSessionToken(randomHexMock(16))
	return auth
}

// SignMockSessionToken mints the HS256 access token accepted by
// MockSessionValidator: same claims shape as AuthKit tokens.
func SignMockSessionToken(sessionID string) string {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":    mockIssuer,
		"sub":    MockUserID,
		"sid":    sessionID,
		"org_id": MockOrgID,
		"email":  mockEmail,
		"iat":    now.Unix(),
		"exp":    now.Add(24 * time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte(mockSigningKey))
	if err != nil {
		panic(err) // HS256 with a constant key cannot fail
	}
	return signed
}

// MockSessionValidator validates tokens minted by the mock client without
// touching any network resource.
type MockSessionValidator struct{}

// NewMockSessionValidator builds the mock session validator.
func NewMockSessionValidator() *MockSessionValidator { return &MockSessionValidator{} }

// Validate parses a mock access token, mirroring the claim extraction of the
// JWKS validator.
func (m *MockSessionValidator) Validate(tokenString string) (*SessionClaims, error) {
	token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(mockSigningKey), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, fmt.Errorf("invalid session token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("unexpected claims format")
	}
	if iss, _ := claims["iss"].(string); iss != mockIssuer {
		return nil, fmt.Errorf("unexpected token issuer %q", iss)
	}
	sc := &SessionClaims{}
	sc.UserID, _ = claims["sub"].(string)
	sc.SessionID, _ = claims["sid"].(string)
	sc.OrgID, _ = claims["org_id"].(string)
	sc.Email, _ = claims["email"].(string)
	if sc.UserID == "" {
		return nil, fmt.Errorf("session token missing subject")
	}
	return sc, nil
}
