package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TOK-018: every 401 from the guard carries an RFC 6750 challenge, and the body
// never echoes the validator's internal error (kid, issuer, store errors).
func TestJWTAuthMiddleware_ChallengeAndGenericBody(t *testing.T) {
	initTestJWTKeys(t)

	serve := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		JWTAuthMiddleware(okHandler()).ServeHTTP(w, r)
		return w
	}

	t.Run("no token", func(t *testing.T) {
		w := serve(httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Header().Get("WWW-Authenticate"), "Bearer realm=")
		assert.NotContains(t, w.Header().Get("WWW-Authenticate"), "error=")
	})

	t.Run("unknown kid", func(t *testing.T) {
		other, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, jwtlib.MapClaims{
			"sub": "u", "iss": "https://auth.example.com", "aud": "a", "exp": time.Now().Add(time.Hour).Unix(),
		})
		tok.Header["kid"] = "secret-kid-name"
		raw, err := tok.SignedString(other)
		require.NoError(t, err)

		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+raw)
		w := serve(r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Header().Get("WWW-Authenticate"), `error="invalid_token"`)
		assert.NotContains(t, w.Body.String(), "secret-kid-name")
		assert.NotContains(t, w.Body.String(), "parsing")
		assert.Contains(t, w.Body.String(), `"code":"invalid_token"`)
	})

	t.Run("DPoP scheme gets a DPoP challenge", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "DPoP not.a.token")
		w := serve(r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Header().Get("WWW-Authenticate"), `DPoP realm=`)
	})
}
