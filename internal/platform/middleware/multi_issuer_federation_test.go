package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// TestMultiIssuerAuthMiddleware_FederationGates (TST-004 cases 11-12): a
// foreign token is refused before principal resolution when its IdP does not
// allow token federation or is not active, and the audience allow-list handed
// to the resolver admits exactly the IdP's configured audiences.
func TestMultiIssuerAuthMiddleware_FederationGates(t *testing.T) {
	tok := foreignToken(t, "https://idp.example.com", "https://api")
	type calls struct{ audience, resolve, load int }
	build := func(rec FederatedIDPRecord, c *calls, resolve FederatedPrincipalResolver) func(http.Handler) http.Handler {
		return MultiIssuerAuthMiddleware(
			func(context.Context, string, []string) ([]FederatedIDPRecord, error) {
				return []FederatedIDPRecord{rec}, nil
			},
			func(context.Context, int64) ([]FederatedAudienceRecord, error) {
				c.audience++
				return []FederatedAudienceRecord{{Audience: "https://api"}}, nil
			},
			func(ctx context.Context, raw string, id int64, audAllowed func(string) bool) (*FederatedPrincipal, error) {
				c.resolve++
				return resolve(ctx, raw, id, audAllowed)
			},
			func(context.Context, int64, int64) (*authctx.AuthContext, error) {
				c.load++
				return &authctx.AuthContext{}, nil
			},
		)
	}
	ok := func(context.Context, string, int64, func(string) bool) (*FederatedPrincipal, error) {
		return &FederatedPrincipal{UserID: 7, TenantID: 1}, nil
	}

	for name, rec := range map[string]FederatedIDPRecord{
		"federation not allowed": {IdentityProviderID: 1, TenantID: 1, Status: "active", AllowTokenFederation: false},
		"provider inactive":      {IdentityProviderID: 1, TenantID: 1, Status: "inactive", AllowTokenFederation: true},
	} {
		t.Run("case 11: "+name, func(t *testing.T) {
			var c calls
			assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, build(rec, &c, ok), tok))
			assert.Equal(t, calls{}, c, "refused before audience lookup and principal resolution")
		})
	}

	active := FederatedIDPRecord{IdentityProviderID: 1, TenantID: 1, Status: "active", AllowTokenFederation: true}
	t.Run("case 12: the allow-list admits only configured audiences", func(t *testing.T) {
		var c calls
		var allowed, foreign, empty bool
		mw := build(active, &c, func(_ context.Context, _ string, _ int64, audAllowed func(string) bool) (*FederatedPrincipal, error) {
			allowed, foreign, empty = audAllowed("https://api"), audAllowed("https://other"), audAllowed("")
			return &FederatedPrincipal{UserID: 7, TenantID: 1}, nil
		})
		assert.Equal(t, http.StatusOK, serveMultiIssuer(t, mw, tok))
		assert.True(t, allowed)
		assert.False(t, foreign)
		assert.False(t, empty)
		assert.Equal(t, calls{audience: 1, resolve: 1, load: 1}, c)
	})
	t.Run("case 12: an audience the resolver refuses is a 401 with no user context", func(t *testing.T) {
		var c calls
		mw := build(active, &c, func(context.Context, string, int64, func(string) bool) (*FederatedPrincipal, error) {
			return nil, errors.New("invalid token audience")
		})
		assert.Equal(t, http.StatusUnauthorized, serveMultiIssuer(t, mw, tok))
		assert.Zero(t, c.load)
	})
}

// TestMultiIssuerAuthMiddleware_DPoPBoundFirstPartyToken (TST-004 case 15): a
// DPoP-bound first-party access token through this middleware alone (no
// JWTAuthMiddleware behind it) is refused as a plain Bearer and without a
// proof; the handler never runs.
func TestMultiIssuerAuthMiddleware_DPoPBoundFirstPartyToken(t *testing.T) {
	initTestJWTKeys(t)
	resetDPoPBinding(t)
	ConfigureDPoPBinding(func(context.Context, string, string, string, string, string) error { return nil }, nil)
	bound, err := jwt.GenerateAccessTokenWithOptions("user-1", "openid", "https://auth.example.com",
		"my-client", "my-client", "provider-1", &jwt.AccessTokenOptions{DPoPThumbprint: "thumb-abc"})
	require.NoError(t, err)
	for name, hdr := range map[string][2]string{
		"as Bearer with a proof": {"Bearer " + bound, "proof-1"},
		"as DPoP without proof":  {"DPoP " + bound, ""},
	} {
		t.Run(name, func(t *testing.T) {
			reached := false
			r := httptest.NewRequest(http.MethodGet, "/api/v1/account", nil)
			r.Header.Set("Authorization", hdr[0])
			if hdr[1] != "" {
				r.Header.Set("DPoP", hdr[1])
			}
			w := httptest.NewRecorder()
			MultiIssuerAuthMiddleware(nil, nil, nil, nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(w, r)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Contains(t, w.Header().Get("WWW-Authenticate"), "invalid_token")
			assert.False(t, reached)
		})
	}
}

// TestMultiIssuerTokenCache_Expires (TST-004 case 14): the issuer cache only
// keeps honouring an IdP for its TTL (5 minutes in production); after that the
// next request looks the IdP up again and sees it disabled.
func TestMultiIssuerTokenCache_Expires(t *testing.T) {
	c := newMultiIssuerTokenCache(30 * time.Millisecond)
	idp := &FederatedIDPRecord{IdentityProviderID: 1, Status: "active", AllowTokenFederation: true}
	c.set("iss\naud", idp)
	got, ok := c.get("iss\naud")
	require.True(t, ok)
	assert.Equal(t, idp, got)
	require.Eventually(t, func() bool { _, ok := c.get("iss\naud"); return !ok }, time.Second, 5*time.Millisecond,
		"a cached IdP must expire so a disable takes effect")
}
