package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

func foreignToken(t *testing.T, iss string) string {
	t.Helper()
	raw, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, jwtlib.MapClaims{"iss": iss, "sub": "x"}).SignedString([]byte("k"))
	require.NoError(t, err)
	return raw
}

func serveMultiIssuer(t *testing.T, mw func(http.Handler) http.Handler, token string) int {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })).ServeHTTP(w, r)
	return w.Code
}

// TOK-005: an unknown issuer is looked up once per TTL, not on every request,
// and a resolver that returns no principal is a 401, not a panic.
func TestMultiIssuerAuthMiddleware_NegativeCacheAndNilPrincipal(t *testing.T) {
	t.Run("unknown issuer is cached", func(t *testing.T) {
		lookups := 0
		mw := MultiIssuerAuthMiddleware(
			func(string) (*FederatedIDPRecord, error) { lookups++; return nil, nil },
			nil, nil, nil,
		)
		tok := foreignToken(t, "https://unknown.example.com")
		for i := 0; i < 5; i++ {
			assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, mw, tok))
		}
		assert.Equal(t, 1, lookups)
	})

	t.Run("first-party ID token is not a bearer", func(t *testing.T) {
		initTestJWTKeys(t)
		idTok, err := jwt.GenerateIDTokenWithContext(context.Background(), "user-1", config.AppPublicHostname, "my-client", "p", &jwt.UserProfile{}, "", nil)
		require.NoError(t, err)
		mw := MultiIssuerAuthMiddleware(nil, nil, nil, nil)
		assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, mw, idTok))
	})

	t.Run("nil principal is refused", func(t *testing.T) {
		mw := MultiIssuerAuthMiddleware(
			func(string) (*FederatedIDPRecord, error) {
				return &FederatedIDPRecord{IdentityProviderID: 1, Status: "active", AllowTokenFederation: true}, nil
			},
			func(int64) ([]FederatedAudienceRecord, error) { return nil, nil },
			func(context.Context, string, int64, func(string) bool) (*FederatedPrincipal, error) { return nil, nil },
			func(context.Context, int64, int64) (*authctx.AuthContext, error) { return &authctx.AuthContext{}, nil },
		)
		assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, mw, foreignToken(t, "https://idp.example.com")))
	})
}
