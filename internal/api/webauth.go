package api

import (
	"crypto/subtle"
	"log"
	"net/http"
	"strings"
	"time"

	"kea-api/internal/workos"
)

// setSessionCookies stores the AuthKit tokens as httpOnly cookies. The
// session cookie holds the short-lived access token JWT; the refresh cookie
// holds the rotating refresh token used by POST /auth/refresh.
func setSessionCookies(w http.ResponseWriter, auth *workos.AuthResponse) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    auth.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(24 * time.Hour),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    auth.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
	})
}

func clearSessionCookies(w http.ResponseWriter) {
	for _, name := range []string{SessionCookieName, RefreshCookieName} {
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
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600, // 10 minutes, enough for the hosted sign-in round trip
	})
	http.Redirect(w, r, api.AuthKit.AuthorizationURL(hint, state), http.StatusFound)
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
		Secure:   true,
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

	setSessionCookies(w, auth)
	http.Redirect(w, r, "/", http.StatusFound)
	_ = orgID // org travels inside the JWT org_id claim
}

// HandleAuthRefresh exchanges the rotating refresh-token cookie for fresh
// session cookies.
func (api *API) HandleAuthRefresh(w http.ResponseWriter, r *http.Request) {
	fail := func() {
		clearSessionCookies(w)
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
	setSessionCookies(w, auth)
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
	}))
}

// HandleLogout clears the session and returns the WorkOS logout URL so the
// frontend can end the upstream session too.
func (api *API) HandleLogout(w http.ResponseWriter, r *http.Request) {
	data := map[string]string{}
	if api.AuthKit != nil {
		if cookie, err := r.Cookie(SessionCookieName); err == nil && api.Sessions != nil {
			if claims, err := api.Sessions.Validate(cookie.Value); err == nil && claims.SessionID != "" {
				data["logout_url"] = api.AuthKit.LogoutURL(claims.SessionID, "")
			}
		}
	}
	clearSessionCookies(w)
	writeJSON(w, http.StatusOK, okResponse(data))
}
