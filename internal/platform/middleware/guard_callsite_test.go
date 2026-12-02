package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// M27 (TST-007): the binding check must actually run inside JWTAuthMiddleware.
// enforceDPoPBinding is tested alone in dpop_binding_test.go; this pins the call
// site, so a stolen cnf.jkt-bound token cannot be replayed as a plain Bearer.
func TestJWTAuthMiddleware_EnforcesDPoPBinding(t *testing.T) {
	initTestJWTKeys(t)
	resetDPoPBinding(t)
	ConfigureDPoPBinding(func(context.Context, string, string, string, string, string) error {
		return nil
	}, nil)

	bound, err := jwt.GenerateAccessTokenWithOptions("user-1", "openid", "https://auth.example.com",
		"my-client", "my-client", "provider-1", &jwt.AccessTokenOptions{DPoPThumbprint: "thumb-abc"})
	require.NoError(t, err)

	call := func(authz, proof string) int {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/account", nil)
		r.Header.Set("Authorization", authz)
		if proof != "" {
			r.Header.Set("DPoP", proof)
		}
		w := httptest.NewRecorder()
		JWTAuthMiddleware(okHandler()).ServeHTTP(w, r)
		return w.Code
	}

	assert.Equal(t, http.StatusUnauthorized, call("Bearer "+bound, ""), "a bound token must not work as Bearer")
	assert.Equal(t, http.StatusUnauthorized, call("DPoP "+bound, ""), "a bound token needs a proof")
	assert.Equal(t, http.StatusOK, call("DPoP "+bound, "a-proof"), "with a valid proof it is accepted")
}

// M30 (TST-008): the first-party gate requires aud == client_id. A token the
// first-party client obtained for some API (aud = that API) is that API's
// credential; if the API forwards it, it must not manage the user's account.
func TestRequireFirstPartyClient_RefusesTokenAddressedToAnAPI(t *testing.T) {
	initTestJWTKeys(t)
	const firstParty = "auth-identity-client"
	resolver := &stubFirstPartyResolver{firstParty: map[string]bool{firstParty: true}}
	h := RequireFirstPartyClient(resolver)(okHandler())

	call := func(aud string) int {
		tok, err := jwt.GenerateAccessToken("user-1", "openid", "https://auth.example.com", aud, firstParty, "provider-1")
		require.NoError(t, err)
		r := httptest.NewRequest(http.MethodPut, "/api/v1/account/password", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	assert.Equal(t, http.StatusForbidden, call("https://api.example.com"))
	assert.Equal(t, http.StatusOK, call(firstParty), "control: aud == client_id passes")
}
