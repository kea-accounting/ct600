package api

import (
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kea-api/internal/workos"
)

// setSessionCookies stores the AuthKit tokens as httpOnly cookies. The
// session cookie holds the short-lived access token JWT; the refresh cookie
// holds the rotating refresh token used by POST /auth/refresh.
func (api *API) setSessionCookies(w http.ResponseWriter, auth *workos.AuthResponse) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    auth.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   !api.InsecureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(24 * time.Hour),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    auth.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   !api.InsecureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
	})
	// The access token's own "sid" claim is unreadable once it expires (JWT
	// validation rejects expired tokens outright), which left logout unable to
	// resolve an upstream WorkOS session to end whenever the access token had
	// already timed out. Mirror the session ID into its own long-lived cookie
	// so logout can always end the upstream session and force a full
	// re-authentication on the next sign-in.
	if sid := workos.ExtractSessionID(auth.AccessToken); sid != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     SessionIDCookieName,
			Value:    sid,
			Path:     "/",
			HttpOnly: true,
			Secure:   !api.InsecureCookies,
			SameSite: http.SameSiteLaxMode,
			Expires:  time.Now().Add(30 * 24 * time.Hour),
		})
	}
}

func (api *API) clearSessionCookies(w http.ResponseWriter) {
	for _, name := range []string{SessionCookieName, RefreshCookieName, SessionIDCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			MaxAge:   -1,
		})
	}
}

// HandleLogin redirects the browser to the hosted WorkOS AuthKit screen.
// screen_hint=sign-up shows the registration screen; anything else signs in.
func (api *API) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if api.AuthKit == nil {
		http.Error(w, "sign-in is not configured", http.StatusServiceUnavailable)
		return
	}
	hint := "sign-in"
	if r.URL.Query().Get("screen_hint") == "sign-up" {
		hint = "sign-up"
	}
	// Bind the redirect to this callback with a random, single-use state nonce
	// stored in an httpOnly cookie (login CSRF protection).
	state := randomHex(32)
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		Secure:   !api.InsecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600, // 10 minutes, enough for the hosted sign-in round trip
	})
	http.Redirect(w, r, api.AuthKit.AuthorizationURL(hint, state), http.StatusFound)
}

// HandleMockLogin serves the dummy sign-in page used under MOCK_MODE. It
// stands in for the hosted AuthKit screen: "signing in" just completes the
// OAuth round trip by hitting the real callback with a mock code and the
// state nonce issued at /auth/login, so the production flow is exercised
// unchanged. No credential is checked.
func (api *API) HandleMockLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := api.AuthKit.(*workos.MockClient); !ok {
		http.NotFound(w, r)
		return
	}
	state := url.QueryEscape(r.URL.Query().Get("state"))
	screen := "Sign in"
	if r.URL.Query().Get("screen_hint") == "sign-up" {
		screen = "Sign up"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html>
<head>
  <meta charset="utf-8">
  <title>Kea — %s (mock)</title>
  <style>
    body { font-family: system-ui, sans-serif; display: flex; justify-content: center;
           padding-top: 15vh; background: #f6f7f9; margin: 0; }
    .card { background: #fff; border: 1px solid #ddd; border-radius: 12px;
            padding: 2rem 3rem; text-align: center; max-width: 26rem; }
    a { text-decoration: none; }
    button { margin-top: 1rem; padding: 0.6rem 1.5rem; font-size: 1rem;
             cursor: pointer; border-radius: 8px; border: none; background: #ce2b2b; color: #fff; }
  </style>
</head>
<body>
  <div class="card">
    <h1>%s to Kea</h1>
    <p>MOCK_MODE is enabled &mdash; no real authentication is performed.</p>
    <p>You will be signed in as <strong>dev@kea.local</strong> (organization
       <strong>Mock Organization</strong>, seeded with dummy companies and filings).</p>
    <a href="/auth/callback?code=mock-code&amp;state=%s"><button>Continue</button></a>
  </div>
</body>
</html>`, screen, screen, state)
}

// HandleAuthCallback exchanges the authorization code for a session,
// provisioning an organization on first sign-in, then lands the browser on
// the app root.
func (api *API) HandleAuthCallback(w http.ResponseWriter, r *http.Request) {
	fail := func() {
		http.Redirect(w, r, "/login?error=auth_failed", http.StatusFound)
	}

	if api.AuthKit == nil {
		fail()
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		fail()
		return
	}

	// Validate the OAuth state nonce against the cookie set at /auth/login.
	// Without this, an attacker could start a sign-in and force a victim's
	// browser to complete the code exchange (login CSRF).
	state := r.URL.Query().Get("state")
	stateCookie, stateErr := r.Cookie(OAuthStateCookieName)
	if state == "" || stateErr != nil || stateCookie.Value == "" ||
		subtle.ConstantTimeCompare([]byte(state), []byte(stateCookie.Value)) != 1 {
		log.Printf("auth callback: OAuth state validation failed")
		fail()
		return
	}

	// The nonce is single-use: consume it before exchanging the code.
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   !api.InsecureCookies,
		MaxAge:   -1,
	})

	auth, err := api.AuthKit.AuthenticateWithCode(r.Context(), code)
	if err != nil || auth.AccessToken == "" {
		log.Printf("auth callback: code exchange failed: %v", err)
		fail()
		return
	}
	orgID := auth.OrganizationID
	if orgID == "" {
		// The user has no org claim in their token: either first sign-in or an
		// earlier provisioning attempt created the org but failed to attach
		// them. Reuse an existing membership before provisioning another org,
		// otherwise every failed attempt leaks a new organization.
		if memberships, err := api.AuthKit.ListUserMemberships(r.Context(), auth.User.ID); err != nil {
			log.Printf("auth callback: listing memberships for %s failed: %v", auth.User.ID, err)
		} else if len(memberships) > 0 {
			orgID = memberships[0].OrganizationID
		}
	}
	orgName := strings.TrimSpace(auth.User.FirstName + " " + auth.User.LastName)
	if orgName == "" {
		orgName = auth.User.Email
	}
	if orgID == "" {
		// First sign-in: provision a dedicated organization named after the
		// user, with starter credits so API-key usage gating has something to
		// check.
		org, err := api.AuthKit.CreateOrganization(r.Context(), orgName, map[string]string{"credits": "100"})
		if err != nil {
			log.Printf("auth callback: creating organization failed: %v", err)
			fail()
			return
		}
		if err := api.AuthKit.CreateOrganizationMembership(r.Context(), auth.User.ID, org.ID); err != nil {
			log.Printf("auth callback: attaching user %s to %s failed: %v", auth.User.ID, org.ID, err)
			fail()
			return
		}
		orgID = org.ID
	} else if api.WorkOSClient != nil {
		// Heal organizations provisioned before names were known (placeholder
		// "Org for <email>" or bare email). Cosmetic; never block sign-in.
		if org, err := api.WorkOSClient.GetOrganization(r.Context(), orgID); err == nil &&
			(strings.HasPrefix(org.Name, "Org for ") || org.Name == auth.User.Email) {
			if _, err := api.WorkOSClient.UpdateOrganization(r.Context(), orgID, orgName); err != nil {
				log.Printf("auth callback: renaming organization %s failed: %v", orgID, err)
			}
		}
	}

	api.setSessionCookies(w, auth)
	http.Redirect(w, r, "/", http.StatusFound)
	_ = orgID // org travels inside the JWT org_id claim
}

// HandleAuthRefresh exchanges the rotating refresh-token cookie for fresh
// session cookies.
func (api *API) HandleAuthRefresh(w http.ResponseWriter, r *http.Request) {
	fail := func() {
		api.clearSessionCookies(w)
		writeJSON(w, http.StatusUnauthorized, apiErr("unauthenticated", "Sign-in required"))
	}

	if api.AuthKit == nil {
		fail()
		return
	}
	cookie, err := r.Cookie(RefreshCookieName)
	if err != nil || cookie.Value == "" {
		fail()
		return
	}
	auth, err := api.AuthKit.AuthenticateWithRefreshToken(r.Context(), cookie.Value)
	if err != nil || auth.AccessToken == "" {
		fail()
		return
	}
	api.setSessionCookies(w, auth)
	writeJSON(w, http.StatusOK, okResponse(map[string]bool{"refreshed": true}))
}

// HandleAuthMe returns the signed-in user and organization.
func (api *API) HandleAuthMe(w http.ResponseWriter, r *http.Request) {
	id := identityFromContext(r)
	if id == nil || id.Kind != "session" {
		writeJSON(w, http.StatusUnauthorized, apiErr("unauthenticated", "Sign-in required"))
		return
	}

	firstName, lastName := "", ""
	if api.AuthKit != nil && id.UserID != "" {
		if user, err := api.AuthKit.GetUser(r.Context(), id.UserID); err == nil {
			firstName, lastName = user.FirstName, user.LastName
		}
	}
	flags := id.FeatureFlags
	if flags == nil {
		flags = []string{}
	}
	writeJSON(w, http.StatusOK, okResponse(map[string]interface{}{
		"user": map[string]string{
			"id":         id.UserID,
			"email":      id.Email,
			"first_name": firstName,
			"last_name":  lastName,
		},
		"organization": map[string]string{
			"id": id.OrgID,
		},
		// WorkOS feature-flag slugs enabled for this session; the web app
		// uses them to gate optional capabilities (e.g. sandbox filing).
		"feature_flags": flags,
	}))
}

// HandleLogout clears the session and returns the WorkOS logout URL so the
// frontend can end the upstream session too.
func (api *API) HandleLogout(w http.ResponseWriter, r *http.Request) {
	data := map[string]string{}
	if api.AuthKit != nil {
		// Read the session ID from its own cookie rather than re-validating the
		// access token: the access token is short-lived and routinely expired
		// by the time a user logs out, which would otherwise silently skip
		// ending the upstream WorkOS session and leave it re-usable for a
		// silent, credential-free sign-in.
		if cookie, err := r.Cookie(SessionIDCookieName); err == nil && cookie.Value != "" {
			data["logout_url"] = api.AuthKit.LogoutURL(cookie.Value, "")
		}
	}
	api.clearSessionCookies(w)
	writeJSON(w, http.StatusOK, okResponse(data))
}
