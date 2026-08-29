package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kea-api/internal/workos"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockAuthKit records org provisioning while letting tests script the code
// exchange.
type mockAuthKit struct {
	authResponse    *workos.AuthResponse
	memberships     []workos.OrganizationMembership
	createdOrgName  string
	createdOrgMeta  map[string]string
	membershipOrgID string
	getUserFn       func(ctx context.Context, userID string) (*workos.UserInfo, error)
	logoutURLFn     func(sessionID, returnTo string) string
}

func (m *mockAuthKit) AuthorizationURL(screenHint, state string) string { return "" }

func (m *mockAuthKit) LogoutURL(sessionID, returnTo string) string {
	if m.logoutURLFn != nil {
		return m.logoutURLFn(sessionID, returnTo)
	}
	return ""
}

func (m *mockAuthKit) AuthenticateWithCode(ctx context.Context, code string) (*workos.AuthResponse, error) {
	return m.authResponse, nil
}

func (m *mockAuthKit) AuthenticateWithRefreshToken(ctx context.Context, refreshToken string) (*workos.AuthResponse, error) {
	return nil, nil
}

func (m *mockAuthKit) CreateOrganization(ctx context.Context, name string, metadata map[string]string) (*workos.OrganizationResponse, error) {
	m.createdOrgName = name
	m.createdOrgMeta = metadata
	return &workos.OrganizationResponse{ID: "org_new", Name: name, Metadata: metadata}, nil
}

func (m *mockAuthKit) CreateOrganizationMembership(ctx context.Context, userID, orgID string) error {
	m.membershipOrgID = orgID
	return nil
}

func (m *mockAuthKit) ListUserMemberships(ctx context.Context, userID string) ([]workos.OrganizationMembership, error) {
	return m.memberships, nil
}

func (m *mockAuthKit) GetUser(ctx context.Context, userID string) (*workos.UserInfo, error) {
	if m.getUserFn != nil {
		return m.getUserFn(ctx, userID)
	}
	return &workos.UserInfo{ID: userID}, nil
}

func callbackRequest(t *testing.T, api *API) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code=code_123&state=nonce_1", nil)
	req.AddCookie(&http.Cookie{Name: OAuthStateCookieName, Value: "nonce_1"})
	rr := httptest.NewRecorder()
	api.HandleAuthCallback(rr, req)
	return rr
}

func authResponseWithUser(firstName, lastName, orgID string) *workos.AuthResponse {
	auth := &workos.AuthResponse{
		OrganizationID: orgID,
		AccessToken:    "jwt-token",
		RefreshToken:   "refresh-1",
	}
	auth.User.ID = "user_1"
	auth.User.Email = "gary@example.com"
	auth.User.FirstName = firstName
	auth.User.LastName = lastName
	return auth
}

func TestHandleAuthCallback_FirstSignInNamesOrgAfterUser(t *testing.T) {
	kit := &mockAuthKit{authResponse: authResponseWithUser("Gary", "T", "")}
	api := &API{AuthKit: kit}

	rr := callbackRequest(t, api)

	assert.Equal(t, http.StatusFound, rr.Code)
	assert.Equal(t, "/", rr.Header().Get("Location"))
	assert.Equal(t, "Gary T", kit.createdOrgName)
	assert.Equal(t, map[string]string{"credits": "100"}, kit.createdOrgMeta)
	assert.Equal(t, "org_new", kit.membershipOrgID)
}

func TestHandleAuthCallback_FirstSignInWithoutNameFallsBackToEmail(t *testing.T) {
	kit := &mockAuthKit{authResponse: authResponseWithUser("", "", "")}
	api := &API{AuthKit: kit}

	rr := callbackRequest(t, api)

	assert.Equal(t, http.StatusFound, rr.Code)
	assert.Equal(t, "gary@example.com", kit.createdOrgName)
}

func TestHandleAuthCallback_RenamesLegacyPlaceholderOrg(t *testing.T) {
	kit := &mockAuthKit{authResponse: authResponseWithUser("Gary", "T", "org_1")}
	var renamedOrg, renamedTo string
	client := &mockWorkOSClient{
		getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
			return &workos.OrganizationResponse{ID: orgID, Name: "Org for gary@example.com"}, nil
		},
		updateOrganizationFn: func(ctx context.Context, orgID, name string) (*workos.OrganizationResponse, error) {
			renamedOrg, renamedTo = orgID, name
			return &workos.OrganizationResponse{ID: orgID, Name: name}, nil
		},
	}
	api := &API{AuthKit: kit, WorkOSClient: client}

	rr := callbackRequest(t, api)

	assert.Equal(t, http.StatusFound, rr.Code)
	assert.Equal(t, "org_1", renamedOrg)
	assert.Equal(t, "Gary T", renamedTo)
}

func TestHandleAuthCallback_SetsSessionIDCookieFromAccessTokenClaim(t *testing.T) {
	auth := authResponseWithUser("Gary", "T", "org_1")
	auth.AccessToken = workos.SignMockSessionToken("session_xyz")
	kit := &mockAuthKit{authResponse: auth}
	api := &API{AuthKit: kit}

	rr := callbackRequest(t, api)

	require.Equal(t, http.StatusFound, rr.Code)
	var sessionIDCookie *http.Cookie
	for _, c := range rr.Result().Cookies() {
		if c.Name == SessionIDCookieName {
			sessionIDCookie = c
		}
	}
	require.NotNil(t, sessionIDCookie, "expected a kea_session_id cookie to be set")
	assert.Equal(t, "session_xyz", sessionIDCookie.Value)
}

func TestHandleAuthCallback_LeavesCustomOrgNamesAlone(t *testing.T) {
	kit := &mockAuthKit{authResponse: authResponseWithUser("Gary", "T", "org_1")}
	client := &mockWorkOSClient{
		getOrganizationFn: func(ctx context.Context, orgID string) (*workos.OrganizationResponse, error) {
			return &workos.OrganizationResponse{ID: orgID, Name: "Acme Ltd"}, nil
		},
		updateOrganizationFn: func(ctx context.Context, orgID, name string) (*workos.OrganizationResponse, error) {
			t.Errorf("organization must not be renamed, got rename to %q", name)
			return nil, nil
		},
	}
	api := &API{AuthKit: kit, WorkOSClient: client}

	rr := callbackRequest(t, api)

	assert.Equal(t, http.StatusFound, rr.Code)
}

type meResponse struct {
	Success bool `json:"success"`
	Data    struct {
		User struct {
			ID        string `json:"id"`
			Email     string `json:"email"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
		} `json:"user"`
		Organization struct {
			ID string `json:"id"`
		} `json:"organization"`
		FeatureFlags []string `json:"feature_flags"`
	} `json:"data"`
}

func meRequest(t *testing.T, api *API, id *Identity) meResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	if id != nil {
		req = req.WithContext(context.WithValue(req.Context(), IdentityContextKey, id))
	}
	rr := httptest.NewRecorder()
	api.HandleAuthMe(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	var out meResponse
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&out))
	return out
}

func TestHandleAuthMe_ReturnsUserNames(t *testing.T) {
	kit := &mockAuthKit{
		getUserFn: func(ctx context.Context, userID string) (*workos.UserInfo, error) {
			return &workos.UserInfo{ID: userID, Email: "gary@example.com", FirstName: "Gary", LastName: "T"}, nil
		},
	}
	api := &API{AuthKit: kit}

	out := meRequest(t, api, &Identity{Kind: "session", UserID: "user_1", Email: "gary@example.com", OrgID: "org_1"})

	assert.True(t, out.Success)
	assert.Equal(t, "user_1", out.Data.User.ID)
	assert.Equal(t, "gary@example.com", out.Data.User.Email)
	assert.Equal(t, "Gary", out.Data.User.FirstName)
	assert.Equal(t, "T", out.Data.User.LastName)
	assert.Equal(t, "org_1", out.Data.Organization.ID)
}

func TestHandleAuthMe_EmptyNamesWhenWorkOSHasNoProfile(t *testing.T) {
	api := &API{AuthKit: &mockAuthKit{}}

	out := meRequest(t, api, &Identity{Kind: "session", UserID: "user_1", Email: "gary@example.com", OrgID: "org_1"})

	assert.Equal(t, "", out.Data.User.FirstName)
	assert.Equal(t, "", out.Data.User.LastName)
	assert.Equal(t, "gary@example.com", out.Data.User.Email)
}

func TestHandleAuthMe_ContainsFeatureFlags(t *testing.T) {
	api := &API{AuthKit: &mockAuthKit{}}

	out := meRequest(t, api, &Identity{Kind: "session", UserID: "user_1", Email: "gary@example.com", OrgID: "org_1", FeatureFlags: []string{"sandbox-submissions"}})

	assert.Equal(t, []string{"sandbox-submissions"}, out.Data.FeatureFlags)
}

func TestHandleAuthMe_401WithoutSession(t *testing.T) {
	api := &API{}

	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	rr := httptest.NewRecorder()
	api.HandleAuthMe(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

type logoutResponse struct {
	Success bool `json:"success"`
	Data    struct {
		LogoutURL string `json:"logout_url"`
	} `json:"data"`
}

func TestHandleLogout_EndsUpstreamSessionEvenWithExpiredAccessToken(t *testing.T) {
	var loggedOutSessionID string
	kit := &mockAuthKit{
		logoutURLFn: func(sessionID, returnTo string) string {
			loggedOutSessionID = sessionID
			return "https://auth.example.com/logout?session=" + sessionID
		},
	}
	api := &API{AuthKit: kit}

	// The access token itself is long expired (or garbage); logout must still
	// resolve the upstream session from the dedicated session-ID cookie
	// rather than needing to validate it.
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "expired-or-garbage"})
	req.AddCookie(&http.Cookie{Name: SessionIDCookieName, Value: "session_abc"})
	rr := httptest.NewRecorder()
	api.HandleLogout(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	var out logoutResponse
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&out))
	assert.True(t, out.Success)
	assert.Equal(t, "session_abc", loggedOutSessionID)
	assert.Contains(t, out.Data.LogoutURL, "session_abc")

	// Every session cookie, including the new one, must be cleared.
	cleared := map[string]bool{}
	for _, c := range rr.Result().Cookies() {
		if c.MaxAge < 0 {
			cleared[c.Name] = true
		}
	}
	assert.True(t, cleared[SessionCookieName])
	assert.True(t, cleared[RefreshCookieName])
	assert.True(t, cleared[SessionIDCookieName])
}

func TestHandleLogout_NoLogoutURLWithoutSessionIDCookie(t *testing.T) {
	kit := &mockAuthKit{
		logoutURLFn: func(sessionID, returnTo string) string {
			t.Errorf("LogoutURL must not be called without a session-id cookie")
			return ""
		},
	}
	api := &API{AuthKit: kit}

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	rr := httptest.NewRecorder()
	api.HandleLogout(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	var out logoutResponse
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&out))
	assert.Equal(t, "", out.Data.LogoutURL)
}
