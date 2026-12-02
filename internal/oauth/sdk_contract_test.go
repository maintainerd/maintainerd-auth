package oauth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ECO-027: the SDKs (maintainerd-sdk auth/discovery.go + auth/verifier.go and
// the JS verifier) read discovery, fetch the JWKS it names, and verify access
// tokens with it. This pins that shape against what this server really serves
// and mints, so a change here that would break them fails in this repo:
//   - discovery carries issuer and the endpoints the SDKs call;
//   - the JWKS has kid/kty/use/n/e, and the token's kid resolves in it;
//   - an access token is typ at+jwt, signed RS256/PS256/ES256, verifies with the
//     JWKS key, and carries iss (= discovery issuer), aud, exp, iat, sub,
//     token_type "access_token" and a space-separated scope string.
func TestSDKContract_DiscoveryJWKSAndAccessToken(t *testing.T) {
	orig := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.example.com"
	t.Cleanup(func() { config.AppPublicHostname = orig })
	initTestJWTKeysService(t)

	h := NewOAuthDiscoveryHandler(nil)

	// Discovery.
	w := httptest.NewRecorder()
	h.Discovery(w, httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var disc map[string]any
	require.NoError(t, json.NewDecoder(w.Body).Decode(&disc))
	for _, field := range []string{
		"issuer", "authorization_endpoint", "token_endpoint", "jwks_uri", "userinfo_endpoint",
		"end_session_endpoint", "introspection_endpoint", "revocation_endpoint",
	} {
		v, _ := disc[field].(string)
		assert.True(t, strings.HasPrefix(v, "https://"), "discovery %s = %q", field, v)
	}
	issuer, _ := disc["issuer"].(string)

	// JWKS.
	w = httptest.NewRecorder()
	h.JWKS(w, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var set struct {
		Keys []map[string]string `json:"keys"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&set))
	require.NotEmpty(t, set.Keys)
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		require.NotEmpty(t, k["kid"])
		assert.Equal(t, "RSA", k["kty"])
		assert.Equal(t, "sig", k["use"])
		n, err := base64.RawURLEncoding.DecodeString(k["n"])
		require.NoError(t, err)
		e, err := base64.RawURLEncoding.DecodeString(k["e"])
		require.NoError(t, err)
		keys[k["kid"]] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}

	// An access token minted by the real client_credentials grant.
	db, mock := newMockDB(t)
	expectClientLookup(mock, sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "name", "client_type", "domain", "identifier", "secret_hash", "status",
		"token_endpoint_auth_method", "grant_types", "response_types", "allowed_scopes",
	}).AddRow(10, uuid.New(), 1, "m2m-client", "m2m", "https://auth.example.com", "m2m-client", testM2MSecretHash(t), "active",
		"client_secret_basic", `{client_credentials}`, `{}`, `{api:read,api:write}`))
	svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{}, &mockUserRepo{},
		&mockUserIdentityRepo{}, &mockAuthEventService{})
	res, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{GrantType: "client_credentials"},
		OAuthClientCredentials{ClientID: "m2m-client", ClientSecret: testM2MSecret})
	require.Nil(t, oerr)

	claims := jwtlib.MapClaims{}
	tok, err := jwtlib.ParseWithClaims(res.AccessToken, claims, func(tk *jwtlib.Token) (any, error) {
		typ, _ := tk.Header["typ"].(string)
		assert.True(t, strings.EqualFold(typ, "at+jwt"), "access token typ = %q", typ)
		kid, _ := tk.Header["kid"].(string)
		key, ok := keys[kid]
		require.True(t, ok, "token kid %q is not in the JWKS", kid)
		return key, nil
	}, jwtlib.WithValidMethods([]string{"RS256", "PS256", "ES256"}), jwtlib.WithIssuer(issuer),
		jwtlib.WithExpirationRequired(), jwtlib.WithIssuedAt())
	require.NoError(t, err)
	require.True(t, tok.Valid)

	assert.Equal(t, "access_token", claims["token_type"])
	sub, _ := claims["sub"].(string)
	assert.NotEmpty(t, sub)
	aud, err := claims.GetAudience()
	require.NoError(t, err)
	assert.NotEmpty(t, aud)
	scope, _ := claims["scope"].(string)
	assert.Equal(t, []string{"api:read", "api:write"}, strings.Fields(scope))
	if perms, ok := claims["permissions"]; ok {
		_, isList := perms.([]any)
		assert.True(t, isList, "permissions must be a JSON array of strings")
	}
	if tenant, ok := claims["tenant_id"]; ok {
		_, err := uuid.Parse(tenant.(string))
		assert.NoError(t, err, "tenant_id must be the tenant UUID")
	}
}
