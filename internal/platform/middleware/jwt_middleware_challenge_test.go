package middleware

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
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

	// PLT-054: the token is refused, but not as an invalid one.
	t.Run("revocation cannot be read", func(t *testing.T) {
		tok, err := jwt.GenerateAccessTokenWithOptions("user-1", "openid", "https://auth.example.com", "my-client", "my-client", "provider-1", &jwt.AccessTokenOptions{})
		require.NoError(t, err)
		jwt.SetJTIChecker(func(context.Context, string) (bool, error) { return false, errors.New("db-host refused") })
		t.Cleanup(jwt.ResetJTIChecker)
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := serve(r)
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Empty(t, w.Header().Get("WWW-Authenticate"))
		assert.NotContains(t, w.Body.String(), "db-host")
		jwt.ResetJTIChecker()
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
