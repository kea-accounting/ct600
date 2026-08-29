package workos

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// SessionClaims are the AuthKit access-token claims this service relies on.
type SessionClaims struct {
	UserID    string
	SessionID string
	OrgID     string
	Email     string
	// FeatureFlags are the WorkOS feature-flag slugs granted to the
	// signed-in user/organization; WorkOS embeds them in the access token.
	FeatureFlags []string
}

// SessionValidator validates web-session tokens and exposes the claims the
// app relies on. The production implementation checks AuthKit JWTs against
// the WorkOS JWKS; mock mode substitutes a self-contained dev validator.
type SessionValidator interface {
	Validate(tokenString string) (*SessionClaims, error)
}

// jwksSessionValidator validates AuthKit JWTs locally against the WorkOS
// JWKS. Keys are cached and refreshed on demand.
type jwksSessionValidator struct {
	clientID string
	apiURL   string
	keyfunc  jwt.Keyfunc

	mu        sync.Mutex
	keys      map[string]interface{}
	fetchedAt time.Time
}

// NewSessionValidator builds a validator for the given WorkOS application.
func NewSessionValidator(clientID, apiURL string) SessionValidator {
	if apiURL == "" {
		apiURL = "https://api.workos.com"
	}
	v := &jwksSessionValidator{clientID: clientID, apiURL: apiURL}
	v.keyfunc = func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		kid, _ := token.Header["kid"].(string)
		return v.lookupKey(kid)
	}
	return v
}

func (v *jwksSessionValidator) lookupKey(kid string) (interface{}, error) {
	v.mu.Lock()
	key, ok := v.keys[kid]
	stale := time.Since(v.fetchedAt) > time.Hour
	v.mu.Unlock()

	if !ok || stale {
		if err := v.refreshKeys(); err != nil {
			if ok {
				return key, nil // serve stale on refresh failure
			}
			return nil, err
		}
		v.mu.Lock()
		key, ok = v.keys[kid]
		v.mu.Unlock()
		if !ok {
			return nil, fmt.Errorf("no JWKS key matches kid %q", kid)
		}
	}
	return key, nil
}

func (v *jwksSessionValidator) refreshKeys() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var set jwkSet
	if err := fetchJSON(ctx, v.apiURL+"/sso/jwks/"+v.clientID, &set); err != nil {
		return err
	}

	keys := make(map[string]interface{}, len(set.Keys))
	for _, k := range set.Keys {
		pk, err := k.rsaPublicKey()
		if err != nil {
			continue
		}
		keys[k.Kid] = pk
	}
	if len(keys) == 0 {
		return fmt.Errorf("workos JWKS returned no usable RSA keys")
	}

	v.mu.Lock()
	v.keys = keys
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}

// ExtractSessionID pulls the "sid" claim out of an AuthKit access token
// without verifying its signature or expiry. It exists solely so callers can
// resolve the upstream WorkOS session to end at logout time even once the
// short-lived access token itself has expired; it must never be used to
// authorize a request.
func ExtractSessionID(tokenString string) string {
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(tokenString, claims); err != nil {
		return ""
	}
	sid, _ := claims["sid"].(string)
	return sid
}

// Validate parses and validates an AuthKit access token, returning its claims.
func (v *jwksSessionValidator) Validate(tokenString string) (*SessionClaims, error) {
	token, err := jwt.Parse(tokenString, v.keyfunc,
		jwt.WithExpirationRequired(),
	)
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
	// Current AuthKit tokens are issued as <apiURL>/user_management/<clientID>;
	// older ones carry the bare API origin.
	iss, _ := claims["iss"].(string)
	if iss != v.apiURL+"/user_management/"+v.clientID && iss != v.apiURL {
		return nil, fmt.Errorf("unexpected token issuer %q", iss)
	}
	sc := &SessionClaims{}
	sc.UserID, _ = claims["sub"].(string)
	sc.SessionID, _ = claims["sid"].(string)
	sc.OrgID, _ = claims["org_id"].(string)
	sc.Email, _ = claims["email"].(string)
	sc.FeatureFlags = stringSliceClaim(claims["feature_flags"])
	if sc.UserID == "" {
		return nil, fmt.Errorf("session token missing subject")
	}
	return sc, nil
}

// stringSliceClaim decodes a JWT claim holding an array of strings; anything
// else (missing, wrong type, non-string entries) yields nil.
func stringSliceClaim(v interface{}) []string {
	arr, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
