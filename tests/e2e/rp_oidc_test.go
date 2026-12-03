//go:build e2e

package e2e_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

const spaRedirect = "https://app.rp-example.test/callback"

// authorizeInBrowser plays the hosted login: the RP sent the browser to the
// discovery authorization_endpoint (the identity app), which forwards the same
// query to GET /api/v1/oauth/authorize on the user's cookie session and
// approves consent when asked. It returns the redirect back to the RP.
func authorizeInBrowser(t *testing.T, b *agent, authURL string) *url.URL {
	t.Helper()
	u, err := url.Parse(authURL)
	require.NoError(t, err)
	res := b.do(http.MethodGet, pub("/api/v1/oauth/authorize?"+u.RawQuery), "", nil)
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var out struct {
		RedirectURI      string `json:"redirect_uri"`
		ConsentChallenge string `json:"consent_challenge"`
	}
	res.decode(t, &out)
	if out.ConsentChallenge != "" {
		res = b.do(http.MethodPost, pub("/api/v1/oauth/consent"), "",
			map[string]any{"challenge_id": out.ConsentChallenge, "approved": true})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		res.decode(t, &out)
	}
	back, err := url.Parse(out.RedirectURI)
	require.NoError(t, err, out.RedirectURI)
	return back
}

// TestRP_GoOIDC_AuthorizationCodePKCE (TST-014 case 3): a relying party built
// on go-oidc and x/oauth2, configured from discovery alone, signs a user in
// with authorization code + PKCE (S256), state and nonce. The id_token
// verifies against the published JWKS, iss is discovery's issuer, aud is the
// client, the nonce and at_hash match, and userinfo names the same subject.
func TestRP_GoOIDC_AuthorizationCodePKCE(t *testing.T) {
	adm, op := admin(t)
	spa := registerClient(t, op, adm, clientSpec{
		name: "rp-go-spa", clientType: "spa", authMethod: "none",
		grants:       []string{"authorization_code", "refresh_token"},
		scopes:       []string{"openid", "profile", "email", "offline_access"},
		redirectURIs: []string{spaRedirect},
		domain:       "app.rp-example.test",
	})
	ctx := context.Background()

	provider, err := oidc.NewProvider(ctx, env.Public.URL)
	require.NoError(t, err, "discovery must load and its issuer must equal the URL it was fetched from")
	ep := provider.Endpoint()
	ep.AuthStyle = oauth2.AuthStyleInParams // public client: client_id in the body, no secret
	rp := oauth2.Config{ClientID: spa.ClientID, Endpoint: ep, RedirectURL: spaRedirect,
		Scopes: []string{oidc.ScopeOpenID, "profile", "email", oidc.ScopeOfflineAccess}}

	verifier := oauth2.GenerateVerifier()
	const state, nonce = "st-go-rp", "nonce-go-rp"
	authURL := rp.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce))
	assert.Contains(t, authURL, "code_challenge_method=S256")

	b := hostedLogin(t, adm)
	back := authorizeInBrowser(t, b, authURL)
	require.Equal(t, "app.rp-example.test", back.Host)
	require.Equal(t, state, back.Query().Get("state"))
	code := back.Query().Get("code")
	require.NotEmpty(t, code, back.String())

	tok, err := rp.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	require.NoError(t, err)
	rawID, _ := tok.Extra("id_token").(string)
	require.NotEmpty(t, rawID, "openid scope must return an id_token")

	idTok, err := provider.Verifier(&oidc.Config{ClientID: spa.ClientID}).Verify(ctx, rawID)
	require.NoError(t, err, "the id_token must verify via discovery + JWKS")
	var disc struct {
		Issuer string `json:"issuer"`
	}
	require.NoError(t, provider.Claims(&disc))
	assert.Equal(t, disc.Issuer, idTok.Issuer)
	assert.Equal(t, []string{spa.ClientID}, idTok.Audience)
	assert.Equal(t, nonce, idTok.Nonce)
	require.NoError(t, idTok.VerifyAccessToken(tok.AccessToken), "at_hash must match the access token")

	ui, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(tok))
	require.NoError(t, err)
	assert.Equal(t, idTok.Subject, ui.Subject)

	t.Run("the code is single use and bound to its verifier", func(t *testing.T) {
		_, err := rp.Exchange(ctx, code, oauth2.VerifierOption(verifier))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid_grant")
	})

	t.Run("a wrong verifier is refused", func(t *testing.T) {
		v2 := oauth2.GenerateVerifier()
		back := authorizeInBrowser(t, b, rp.AuthCodeURL("st-2", oauth2.S256ChallengeOption(v2), oidc.Nonce("n-2")))
		_, err := rp.Exchange(ctx, back.Query().Get("code"), oauth2.VerifierOption(oauth2.GenerateVerifier()))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid_grant")
	})
}

// TestRP_RefreshRotationAndRevocation (TST-014 case 4, TST-015 case 5): each
// refresh returns a new refresh credential; an old one replayed inside the
// reuse grace window is refused, and replayed after it revokes the family, so
// the current one stops working too (TST-002 cases 1-2); and an
// RFC 7009 revocation ends the refresh credential.
func TestRP_RefreshRotationAndRevocation(t *testing.T) {
	adm, op := admin(t)
	spa := registerClient(t, op, adm, clientSpec{
		name: "rp-refresh-spa", clientType: "spa", authMethod: "none",
		grants:       []string{"authorization_code", "refresh_token"},
		scopes:       []string{"openid", "offline_access"},
		redirectURIs: []string{spaRedirect},
		domain:       "app.rp-example.test",
	})
	b := hostedLogin(t, adm)
	first := codeTokens(t, b, spa.ClientID, "openid offline_access")
	require.NotEmpty(t, first.RefreshToken)

	rt := newAgent(t)
	refresh := func(token string) response {
		return rt.do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {spa.ClientID},
		})
	}
	chain := []string{first.RefreshToken}
	for i := 0; i < 3; i++ {
		res := refresh(chain[len(chain)-1])
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var ts tokenSet
		res.decode(t, &ts)
		require.NotEmpty(t, ts.RefreshToken)
		require.NotContains(t, chain, ts.RefreshToken, "each refresh rotates")
		chain = append(chain, ts.RefreshToken)
	}

	t.Run("a replay inside the reuse grace window is refused without revoking the family", func(t *testing.T) {
		// The grace interval absorbs a client's own concurrent refreshes.
		res := refresh(chain[0])
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "already been used")
	})

	t.Run("a replay after the grace window revokes the whole family", func(t *testing.T) {
		// Age the first credential's revocation past any grace interval rather
		// than sleeping through it.
		require.NoError(t, env.DB.Exec(`UPDATE oauth_refresh_tokens SET revoked_at = now() - interval '1 day' WHERE token_hash = ?`,
			crypto.HashRefreshToken(chain[0])).Error)
		res := refresh(chain[0])
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "invalid_grant")
		res = refresh(chain[len(chain)-1])
		assert.Equal(t, http.StatusBadRequest, res.status, "the newest credential of a replayed family must be dead too: %s", res.body)
	})

	t.Run("RFC 7009 revocation ends a fresh refresh credential", func(t *testing.T) {
		ts := codeTokens(t, b, spa.ClientID, "openid offline_access")
		res := rt.do(http.MethodPost, pub("/api/v1/oauth/revoke"), "", url.Values{
			"token": {ts.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {spa.ClientID},
		})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		res = refresh(ts.RefreshToken)
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "invalid_grant")
	})
}

type tokenSet struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
}

// codeTokens runs one authorization code + PKCE round on browser b's session.
func codeTokens(t *testing.T, b *agent, clientID, scope string) tokenSet {
	t.Helper()
	verifier := oauth2.GenerateVerifier()
	q := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {spaRedirect}, "scope": {scope},
		"state": {"s"}, "nonce": {"n"}, "code_challenge": {crypto.GeneratePKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	back := authorizeInBrowser(t, b, "https://identity.example/oauth/authorize?"+q.Encode())
	res := newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
		"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "redirect_uri": {spaRedirect},
		"client_id": {clientID}, "code_verifier": {verifier},
	})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var ts tokenSet
	res.decode(t, &ts)
	require.True(t, strings.EqualFold(ts.TokenType, "bearer"), ts.TokenType)
	return ts
}
