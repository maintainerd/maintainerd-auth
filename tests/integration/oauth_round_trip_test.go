//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestExternalClientRoundTrip drives the full relying-party journey against the
// real routers, Postgres and Redis (TST-011, TST-028 case 6 at the integration
// tier):
//
//  1. an operator registers a public SPA client on the control plane
//     (POST /api/v1/clients + /uris);
//  2. a signed-in user authorizes it with PKCE (GET /api/v1/oauth/authorize,
//     approving consent when asked);
//  3. the SPA redeems the code (POST /api/v1/oauth/token);
//  4. the access token it receives is accepted by GET /api/v1/oauth/userinfo,
//     and the refresh token rotates into another accepted access token;
//  5. replaying the code is refused and revokes the first access token.
func TestExternalClientRoundTrip(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)

	const redirectURI = "https://app.external.test/callback"

	// 1. Register the SPA on the control plane, as an operator does in the
	// console: create the client, then add its redirect URI.
	operator, err := harness.StepUp(session)
	require.NoError(t, err)
	reg := registerSPA(t, operator, admin, redirectURI)

	// 2. Authorize with PKCE, on the user's hosted-login session.
	verifier := "integration-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {reg.ClientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {"openid profile email offline_access"},
		"state":                 {"st-1"},
		"nonce":                 {"n-1"},
		"code_challenge":        {crypto.GeneratePKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), session, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var authz struct {
		RedirectURI      string `json:"redirect_uri"`
		ConsentChallenge string `json:"consent_challenge"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	if authz.ConsentChallenge != "" {
		status, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", session,
			map[string]any{"challenge_id": authz.ConsentChallenge, "approved": true})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
		require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	}
	back, err := url.Parse(authz.RedirectURI)
	require.NoError(t, err)
	assert.Equal(t, "app.external.test", back.Host)
	assert.Equal(t, "st-1", back.Query().Get("state"))
	code := back.Query().Get("code")
	require.NotEmpty(t, code, authz.RedirectURI)

	// 3. Redeem the code.
	tokens := tokenRequest(t, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {reg.ClientID},
		"code_verifier": {verifier},
	})
	claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), tokens.AccessToken)
	require.NoError(t, err, "a resource server must accept the minted credential")
	assert.Equal(t, env.Public.URL, claims["iss"])
	assert.Equal(t, reg.ClientID, claims["client_id"])

	// 4. The credential works at the resource endpoint.
	sub := userinfoSub(t, tokens.AccessToken)
	assert.Equal(t, claims["sub"], sub)

	// D8 (ECO-028): the ID token and userinfo release the same OIDC Core §5.1
	// profile claims for the same scopes, and none of the legacy names.
	idClaims, err := jwt.ValidateTokenWithContext(context.Background(), tokens.IDToken)
	require.NoError(t, err)
	status, body, err = harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/userinfo", tokens.AccessToken, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var userinfo map[string]any
	require.NoError(t, json.Unmarshal(body, &userinfo))
	assert.Contains(t, userinfo, "email_verified")
	assert.IsType(t, float64(0), userinfo["updated_at"], "updated_at is a number of seconds")
	for _, legacy := range []string{"first_name", "last_name", "suffix", "phone", "phone_verified"} {
		assert.NotContains(t, idClaims, legacy)
		assert.NotContains(t, userinfo, legacy)
	}
	for name := range userinfo {
		assert.Contains(t, idClaims, name, "userinfo claim missing from the ID token")
	}

	require.NotEmpty(t, tokens.RefreshToken, "offline_access was granted")
	refreshed := tokenRequest(t, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokens.RefreshToken},
		"client_id":     {reg.ClientID},
	})
	assert.NotEqual(t, tokens.RefreshToken, refreshed.RefreshToken, "refresh rotates")
	assert.Equal(t, sub, userinfoSub(t, refreshed.AccessToken))

	// 5. Replaying the code is refused (single use on the real table), and per
	// RFC 6749 §4.1.2 the access token first issued from it stops working.
	status, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"client_id": {reg.ClientID}, "code_verifier": {verifier},
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, status, string(body))
	assert.Contains(t, string(body), "invalid_grant")

	status, _, err = harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/userinfo", tokens.AccessToken, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status, "access token issued from a replayed code must be revoked")
}

type registeredClient struct{ ClientID string }

func registerSPA(t *testing.T, session string, admin *harness.Admin, redirectURI string) registeredClient {
	t.Helper()
	// One client per redirect host, so several tests can register their own.
	u, err := url.Parse(redirectURI)
	require.NoError(t, err)
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients", session, map[string]any{
		// Client names are lowercase letters, digits, hyphens and underscores (TEN-027).
		"name":         "spa-" + strings.ReplaceAll(u.Hostname(), ".", "-"),
		"display_name": "External SPA",
		"client_type":  "spa",
		"domain":       u.Hostname(),
		"status":       "active",
		"config": map[string]any{
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": "none",
			"allowed_scopes":             []string{"openid", "profile", "email", "offline_access"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status, string(body))
	var out struct {
		Client struct {
			UUID       string `json:"client_id"`
			Identifier string `json:"identifier"`
		} `json:"client"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &out))
	created := out.Client
	require.NotEmpty(t, created.Identifier, string(body))

	status, body, err = harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients/"+created.UUID+"/uris", session,
		map[string]string{"uri": redirectURI, "type": "redirect_uri"})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
	return registeredClient{ClientID: created.Identifier}
}

// TestDynamicClientRegistration_PersistsOnPostgres: RFC 7591 registration on
// the control plane must create a client. On a real database it does not: the
// oauth package's Client model has no default for require_pkce and no
// client_uuid hook, so the INSERT writes NULL into a NOT NULL column (23502)
// and the endpoint answers 500. Found by this harness; reported, not fixed here
// (tests-only pass). Remove the Skip once the model is fixed.
func TestDynamicClientRegistration_PersistsOnPostgres(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	for i := 0; i < 2; i++ { // twice: a nil client_uuid would collide on the second
		status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/oauth/register", session, map[string]any{
			"client_name":                "DCR SPA",
			"redirect_uris":              []string{"https://dcr.external.test/cb"},
			"grant_types":                []string{"authorization_code"},
			"response_types":             []string{"code"},
			"token_endpoint_auth_method": "none",
			"logo_uri":                   "https://dcr.external.test/logo.png",
			"policy_uri":                 "https://dcr.external.test/privacy",
			"tos_uri":                    "https://dcr.external.test/terms",
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, status, string(body))

		// TEN-013: usable by the hosted login — a domain, the built-in identity
		// provider connected, consent on.
		var reg struct {
			ClientID string `json:"client_id"`
		}
		require.NoError(t, json.Unmarshal(unwrap(body), &reg))
		var row struct {
			Domain         string
			RequireConsent bool
			Connections    int
		}
		require.NoError(t, env.DB.Raw(`SELECT c.domain, c.require_consent,
			(SELECT count(*) FROM client_identity_providers cip
			  JOIN identity_providers ip ON ip.identity_provider_id = cip.identity_provider_id
			 WHERE cip.client_id = c.client_id AND ip.is_system AND cip.is_default AND cip.enabled) AS connections
			FROM clients c WHERE c.identifier = ?`, reg.ClientID).Scan(&row).Error)
		assert.Equal(t, "dcr.external.test", row.Domain)
		assert.True(t, row.RequireConsent)
		assert.Equal(t, 1, row.Connections)

		// UIX-109: the RFC 7591 display links are stored and read back.
		status, body, err = harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/oauth/register/"+reg.ClientID, session, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(body))
		var read struct {
			LogoURI   string `json:"logo_uri"`
			PolicyURI string `json:"policy_uri"`
			TOSURI    string `json:"tos_uri"`
		}
		require.NoError(t, json.Unmarshal(unwrap(body), &read))
		assert.Equal(t, "https://dcr.external.test/logo.png", read.LogoURI)
		assert.Equal(t, "https://dcr.external.test/privacy", read.PolicyURI)
		assert.Equal(t, "https://dcr.external.test/terms", read.TOSURI)
	}

	// An app that signs in as itself has no browser to send back (RFC 7591 §2):
	// no redirect URI is asked for and it is registered as machine-to-machine.
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/oauth/register", session, map[string]any{
		"client_name": "DCR job", "grant_types": []string{"client_credentials"}, "scope": "orders:read",
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status, string(body))
	assert.EqualValues(t, 1, scalarInt(t, `SELECT count(*) FROM clients WHERE client_type = 'm2m' AND display_name = 'DCR job'`))

	// A display link with credentials is refused before anything is written.
	status, body, err = harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/oauth/register", session, map[string]any{
		"client_name":                "DCR bad logo",
		"redirect_uris":              []string{"https://dcr.external.test/cb"},
		"token_endpoint_auth_method": "none",
		"logo_uri":                   "https://user:pw@dcr.external.test/logo.png",
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, status, string(body))
}

type tokenSet struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
}

func tokenRequest(t *testing.T, form url.Values) tokenSet {
	t.Helper()
	env.ClearIPRateLimits()
	status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", form)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var ts tokenSet
	require.NoError(t, json.Unmarshal(body, &ts))
	require.NotEmpty(t, ts.AccessToken, string(body))
	return ts
}

func userinfoSub(t *testing.T, accessToken string) string {
	t.Helper()
	status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/userinfo", accessToken, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var ui struct {
		Sub string `json:"sub"`
	}
	require.NoError(t, json.Unmarshal(body, &ui))
	require.NotEmpty(t, ui.Sub, string(body))
	return ui.Sub
}

// unwrap returns the envelope's data, or the body itself for RFC-shaped
// responses that are not enveloped.
func unwrap(body []byte) []byte {
	var e harness.Envelope
	if json.Unmarshal(body, &e) == nil && len(e.Data) > 0 {
		return e.Data
	}
	return body
}
