package workos

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// jwksStub serves a JWKS document for the given key under the standard path.
func jwksStub(t *testing.T, clientID string, kid string, key *rsa.PublicKey) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/sso/jwks/"+clientID, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(jwkSet{
			Keys: []jwkKey{{
				Kty: "RSA",
				Use: "sig",
				Kid: kid,
				N:   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				E:   base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1}), // 65537
				Alg: "RS256",
			}},
		}))
	}))
	t.Cleanup(server.Close)
	return server
}

func signToken(t *testing.T, kid string, key *rsa.PrivateKey, issuer string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":    issuer,
		"sub":    "user_1",
		"sid":    "session_1",
		"org_id": "org_1",
		"email":  "gary@example.com",
		"iat":    time.Now().Unix(),
		"exp":    time.Now().Add(time.Hour).Unix(),
	})
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	require.NoError(t, err)
	return signed
}

// signTokenWithClaims mints a test token whose standard claims are merged
// with caller-supplied extras (e.g. feature_flags).
func signTokenWithClaims(t *testing.T, kid string, key *rsa.PrivateKey, issuer string, extra jwt.MapClaims) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss":    issuer,
		"sub":    "user_1",
		"sid":    "session_1",
		"org_id": "org_1",
		"email":  "gary@example.com",
		"iat":    time.Now().Unix(),
		"exp":    time.Now().Add(time.Hour).Unix(),
	}
	for k, v := range extra {
		claims[k] = v
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	signed, err := token.SignedString(key)
	require.NoError(t, err)
	return signed
}

func TestSessionValidator_FeatureFlagsClaim(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const kid = "sso_oidc_key_pair_test"
	const clientID = "client_123"

	server := jwksStub(t, clientID, kid, &key.PublicKey)
	v := NewSessionValidator(clientID, server.URL)
	issuer := server.URL + "/user_management/" + clientID

	t.Run("extracts feature_flags claim", func(t *testing.T) {
		token := signTokenWithClaims(t, kid, key, issuer, jwt.MapClaims{
			"feature_flags": []interface{}{"sandbox-submissions", "beta-x"},
		})
		claims, err := v.Validate(token)
		require.NoError(t, err)
		assert.Equal(t, []string{"sandbox-submissions", "beta-x"}, claims.FeatureFlags)
	})

	t.Run("missing claim yields nil", func(t *testing.T) {
		token := signToken(t, kid, key, issuer)
		claims, err := v.Validate(token)
		require.NoError(t, err)
		assert.Nil(t, claims.FeatureFlags)
	})
}

func TestSessionValidator_Validate(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const kid = "sso_oidc_key_pair_test"
	const clientID = "client_123"

	server := jwksStub(t, clientID, kid, &key.PublicKey)
	v := NewSessionValidator(clientID, server.URL)

	t.Run("accepts current client-scoped issuer", func(t *testing.T) {
		token := signToken(t, kid, key, server.URL+"/user_management/"+clientID)
		claims, err := v.Validate(token)
		require.NoError(t, err)
		assert.Equal(t, "user_1", claims.UserID)
		assert.Equal(t, "session_1", claims.SessionID)
		assert.Equal(t, "org_1", claims.OrgID)
		assert.Equal(t, "gary@example.com", claims.Email)
	})

	t.Run("accepts legacy bare-origin issuer", func(t *testing.T) {
		token := signToken(t, kid, key, server.URL)
		_, err := v.Validate(token)
		require.NoError(t, err)
	})

	t.Run("rejects foreign issuer", func(t *testing.T) {
		token := signToken(t, kid, key, "https://evil.example.com/user_management/"+clientID)
		_, err := v.Validate(token)
		require.ErrorContains(t, err, "unexpected token issuer")
	})

	t.Run("rejects expired token", func(t *testing.T) {
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": server.URL + "/user_management/" + clientID,
			"sub": "user_1",
			"exp": time.Now().Add(-time.Minute).Unix(),
		})
		token.Header["kid"] = kid
		signed, err := token.SignedString(key)
		require.NoError(t, err)

		_, err = v.Validate(signed)
		require.Error(t, err)
	})

	t.Run("rejects unknown kid", func(t *testing.T) {
		token := signToken(t, "some_other_kid", key, server.URL+"/user_management/"+clientID)
		_, err := v.Validate(token)
		require.Error(t, err)
	})
}
