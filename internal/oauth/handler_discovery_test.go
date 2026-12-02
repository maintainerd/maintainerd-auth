package oauth

import (
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOAuthDiscoveryHandler_AuthorizationServerMetadata(t *testing.T) {
	origHost := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.example.com"
	defer func() { config.AppPublicHostname = origHost }()

	h := NewOAuthDiscoveryHandler(nil)
	r := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil)
	w := httptest.NewRecorder()

	h.AuthorizationServerMetadata(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=3600", w.Header().Get("Cache-Control"))

	var doc OAuthAuthorizationServerMetadataDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))

	assert.Equal(t, "https://auth.example.com", doc.Issuer)
	assert.NotEmpty(t, doc.AuthorizationEndpoint)
	assert.NotEmpty(t, doc.TokenEndpoint)
	assert.NotEmpty(t, doc.JwksURI)
	assert.Contains(t, doc.GrantTypesSupported, "authorization_code")
	assert.Contains(t, doc.ResponseTypesSupported, "code")
}

func TestOAuthDiscoveryHandler_Discovery(t *testing.T) {
	origHost := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.example.com"
	defer func() { config.AppPublicHostname = origHost }()

	w := httptest.NewRecorder()
	NewOAuthDiscoveryHandler(nil).Discovery(w, httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=3600", w.Header().Get("Cache-Control"))
	var doc OAuthDiscoveryResponseDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))
	assert.Equal(t, "https://auth.example.com", doc.Issuer)
	assert.Contains(t, doc.ScopesSupported, "openid")
}

func TestOAuthDiscoveryHandler_JWKS_EmptyKeys(t *testing.T) {
	jwt.ResetJWTKeys()

	w := httptest.NewRecorder()
	NewOAuthDiscoveryHandler(nil).JWKS(w, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	var body map[string]string
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Equal(t, "keys not initialised", body["error"])
}

func TestOAuthDiscoveryHandler_JWKS(t *testing.T) {
	initTestJWTKeysService(t)

	w := httptest.NewRecorder()
	NewOAuthDiscoveryHandler(nil).JWKS(w, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	var body JWKSResponseDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.NotEmpty(t, body.Keys)
	assert.Equal(t, "RSA", body.Keys[0].Kty)
	assert.NotEmpty(t, body.Keys[0].N)
	assert.NotEmpty(t, body.Keys[0].E)
}

func TestBase64URLEncodeUint(t *testing.T) {
	assert.Equal(t, base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1}), base64URLEncodeUint(big.NewInt(65537)))
}

// OAU-002: the browser-facing endpoints (authorization, end-session) must point
// at the hosted login SPA, which a top-level navigation can use. The API routes
// under the issuer answer with JSON (authorize) or demand a bearer (end_session).
func TestOAuthDiscoveryHandler_BrowserEndpointsPointAtHostedLogin(t *testing.T) {
	origHost, origIdentity := config.AppPublicHostname, config.AppFrontendIdentityHostname
	config.AppPublicHostname = "https://identity-api.example.com"
	config.AppFrontendIdentityHostname = "https://identity.example.com"
	defer func() { config.AppPublicHostname, config.AppFrontendIdentityHostname = origHost, origIdentity }()

	h := NewOAuthDiscoveryHandler(nil)

	w := httptest.NewRecorder()
	h.Discovery(w, httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil))
	var oidc OAuthDiscoveryResponseDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&oidc))
	assert.Equal(t, "https://identity-api.example.com", oidc.Issuer)
	assert.Equal(t, "https://identity.example.com/oauth/authorize", oidc.AuthorizationEndpoint)
	assert.Equal(t, "https://identity.example.com/oauth/end_session", oidc.EndSessionEndpoint)
	assert.Equal(t, "https://identity-api.example.com/api/v1/oauth/token", oidc.TokenEndpoint)

	w = httptest.NewRecorder()
	h.AuthorizationServerMetadata(w, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var as OAuthAuthorizationServerMetadataDTO
	require.NoError(t, json.NewDecoder(w.Body).Decode(&as))
	assert.Equal(t, "https://identity.example.com/oauth/authorize", as.AuthorizationEndpoint)
	assert.Equal(t, "https://identity.example.com/oauth/end_session", as.EndSessionEndpoint)
}
