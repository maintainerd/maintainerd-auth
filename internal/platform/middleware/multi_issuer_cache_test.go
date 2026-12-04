package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

func foreignToken(t *testing.T, iss string, aud ...string) string {
	t.Helper()
	claims := jwtlib.MapClaims{"iss": iss, "sub": "x"}
	if len(aud) > 0 {
		claims["aud"] = aud
	}
	raw, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims).SignedString([]byte("k"))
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
			func(context.Context, string, []string) ([]FederatedIDPRecord, error) { lookups++; return nil, nil },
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
			func(context.Context, string, []string) ([]FederatedIDPRecord, error) {
				return []FederatedIDPRecord{{IdentityProviderID: 1, Status: "active", AllowTokenFederation: true}}, nil
			},
			func(context.Context, int64) ([]FederatedAudienceRecord, error) { return nil, nil },
			func(context.Context, string, int64, func(string) bool) (*FederatedPrincipal, error) { return nil, nil },
			func(context.Context, int64, int64) (*authctx.AuthContext, error) { return &authctx.AuthContext{}, nil },
		)
		assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, mw, foreignToken(t, "https://idp.example.com", "app")))
	})
}

// MTN-014: two tenants federate the same issuer with their own audiences. The
// IdP is chosen by (issuer, audience), each token resolves in its own tenant,
// and a pair two tenants both allow is refused rather than resolved
// arbitrarily.
func TestMultiIssuerAuthMiddleware_SharedIssuerResolvesByAudience(t *testing.T) {
	const iss = "https://accounts.google.example"
	idps := map[string][]FederatedIDPRecord{
		"app-a":  {{IdentityProviderID: 1, TenantID: 10, Status: "active", AllowTokenFederation: true}},
		"app-b":  {{IdentityProviderID: 2, TenantID: 20, Status: "active", AllowTokenFederation: true}},
		"shared": {{IdentityProviderID: 1, TenantID: 10, Status: "active", AllowTokenFederation: true}, {IdentityProviderID: 2, TenantID: 20, Status: "active", AllowTokenFederation: true}},
	}
	var gotTenant int64
	mw := MultiIssuerAuthMiddleware(
		func(_ context.Context, issuer string, auds []string) ([]FederatedIDPRecord, error) {
			require.Equal(t, iss, issuer)
			require.Len(t, auds, 1)
			return idps[auds[0]], nil
		},
		func(context.Context, int64) ([]FederatedAudienceRecord, error) { return nil, nil },
		func(_ context.Context, _ string, idpID int64, _ func(string) bool) (*FederatedPrincipal, error) {
			return &FederatedPrincipal{UserID: idpID, TenantID: idpID * 10}, nil
		},
		func(_ context.Context, _ int64, tenantID int64) (*authctx.AuthContext, error) {
			gotTenant = tenantID
			return &authctx.AuthContext{}, nil
		},
	)

	for aud, tenant := range map[string]int64{"app-a": 10, "app-b": 20} {
		gotTenant = 0
		assert.Equal(t, http.StatusOK, serveMultiIssuer(t, mw, foreignToken(t, iss, aud)), aud)
		assert.Equal(t, tenant, gotTenant, aud)
	}
	gotTenant = 0
	assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, mw, foreignToken(t, iss, "shared")))
	assert.Zero(t, gotTenant, "an ambiguous (issuer, audience) must not resolve any tenant")
}
