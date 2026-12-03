//go:build e2e

package e2e_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

// authorizeCode runs /authorize on browser b's session for clientID with an
// S256 challenge of verifier and returns the issued code.
func authorizeCode(t *testing.T, b *agent, clientID, scope, verifier string) string {
	t.Helper()
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {spaRedirect},
		"scope": {scope}, "state": {"s"}, "nonce": {"n"},
		"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
	back := authorizeInBrowser(t, b, "https://identity.example/oauth/authorize?"+q.Encode())
	code := back.Query().Get("code")
	require.NotEmpty(t, code, back.String())
	return code
}

func redeem(t *testing.T, clientID, code, verifier string) response {
	t.Helper()
	return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {spaRedirect},
		"client_id": {clientID}, "code_verifier": {verifier},
	})
}

func refreshWith(t *testing.T, clientID, rt string, extra url.Values) response {
	t.Helper()
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}, "client_id": {clientID}}
	for k, v := range extra {
		form[k] = v
	}
	return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", form)
}

func publicSPA(t *testing.T, name string) registered {
	adm, op := admin(t)
	return registerClient(t, op, adm, clientSpec{
		name: name, clientType: "spa", authMethod: "none",
		grants:       []string{"authorization_code", "refresh_token"},
		scopes:       []string{"openid", "profile", "offline_access"},
		redirectURIs: []string{spaRedirect},
		domain:       "app.rp-example.test",
	})
}

// TestAuthorizationCode_Guards (TST-002 cases 9, 10, 13 and 14) on the real
// token endpoint.
func TestAuthorizationCode_Guards(t *testing.T) {
	adm, _ := admin(t)
	a, b := publicSPA(t, "code-guard-a"), publicSPA(t, "code-guard-b")
	browser := hostedLogin(t, adm)
	const scope = "openid offline_access"

	t.Run("case 9: another client cannot redeem the code", func(t *testing.T) {
		v := oauth2.GenerateVerifier()
		code := authorizeCode(t, browser, a.ClientID, scope, v)
		res := redeem(t, b.ClientID, code, v)
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "invalid_grant")
		assert.NotContains(t, string(res.body), "access_token")
		// Decided: the client binding is checked before the code is burnt, so
		// the client it was issued to can still redeem it.
		res = redeem(t, a.ClientID, code, v)
		assert.Equal(t, http.StatusOK, res.status, "the rightful client's code survives a foreign attempt: %s", res.body)
	})

	t.Run("case 10: an expired code is refused, a live one a second before expiry is not", func(t *testing.T) {
		v := oauth2.GenerateVerifier()
		code := authorizeCode(t, browser, a.ClientID, scope, v)
		require.NoError(t, env.DB.Exec(`UPDATE oauth_authorization_codes SET expires_at = now() - interval '1 second' WHERE code_hash = ?`,
			crypto.HashAuthorizationCode(code)).Error)
		res := redeem(t, a.ClientID, code, v)
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "invalid_grant")

		v = oauth2.GenerateVerifier()
		code = authorizeCode(t, browser, a.ClientID, scope, v)
		require.NoError(t, env.DB.Exec(`UPDATE oauth_authorization_codes SET expires_at = now() + interval '2 seconds' WHERE code_hash = ?`,
			crypto.HashAuthorizationCode(code)).Error)
		assert.Equal(t, http.StatusOK, redeem(t, a.ClientID, code, v).status)
	})

	t.Run("case 13: plain PKCE is refused at authorize", func(t *testing.T) {
		v := oauth2.GenerateVerifier()
		q := url.Values{"response_type": {"code"}, "client_id": {a.ClientID}, "redirect_uri": {spaRedirect},
			"scope": {scope}, "state": {"s"}, "code_challenge": {v}, "code_challenge_method": {"plain"}}
		res := browser.do(http.MethodGet, pub("/api/v1/oauth/authorize?"+q.Encode()), "", nil)
		assert.NotContains(t, string(res.body), "code=", "no code may be issued for a plain challenge: %s", res.body)
		assert.Contains(t, string(res.body), "invalid_request")
	})

	t.Run("case 14: verifier length boundaries (RFC 7636 §4.1)", func(t *testing.T) {
		for _, tc := range []struct {
			verifier string
			ok       bool
		}{
			{strings.Repeat("a", 42), false},
			{strings.Repeat("a", 43), true},
			{strings.Repeat("a", 128), true},
			{strings.Repeat("a", 129), false},
			{strings.Repeat("a", 42) + "!", false}, // 43 chars, one outside the unreserved set
		} {
			code := authorizeCode(t, browser, a.ClientID, scope, tc.verifier)
			res := redeem(t, a.ClientID, code, tc.verifier)
			if tc.ok {
				assert.Equal(t, http.StatusOK, res.status, "len %d: %s", len(tc.verifier), res.body)
			} else {
				assert.Equal(t, http.StatusBadRequest, res.status, "len %d: %s", len(tc.verifier), res.body)
				assert.NotContains(t, string(res.body), "access_token")
			}
		}
	})
}

// TestRefreshToken_Guards (TST-002 cases 4, 11 and 12) on the real token
// endpoint.
func TestRefreshToken_Guards(t *testing.T) {
	adm, _ := admin(t)
	const scope = "openid offline_access"

	t.Run("case 12: a widened scope is invalid_scope and does not burn the credential", func(t *testing.T) {
		spa := publicSPA(t, "refresh-scope")
		ts := codeTokens(t, hostedLogin(t, adm), spa.ClientID, scope)
		res := refreshWith(t, spa.ClientID, ts.RefreshToken, url.Values{"scope": {"openid offline_access profile"}})
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "invalid_scope")
		res = refreshWith(t, spa.ClientID, ts.RefreshToken, nil)
		assert.Equal(t, http.StatusOK, res.status, "the failed widening must not revoke the stored credential: %s", res.body)
	})

	t.Run("case 11: a disabled client's refresh credential is refused", func(t *testing.T) {
		spa := publicSPA(t, "refresh-client-off")
		ts := codeTokens(t, hostedLogin(t, adm), spa.ClientID, scope)
		require.NoError(t, env.DB.Exec(`UPDATE clients SET status = 'inactive' WHERE identifier = ?`, spa.ClientID).Error)
		res := refreshWith(t, spa.ClientID, ts.RefreshToken, nil)
		assert.Contains(t, []int{http.StatusBadRequest, http.StatusUnauthorized}, res.status, string(res.body))
		assert.NotContains(t, string(res.body), "access_token")
	})

	t.Run("case 11: an inactive user's refresh credential is refused", func(t *testing.T) {
		spa := publicSPA(t, "refresh-user-off")
		_, op := admin(t) // a fresh operator session: each hosted login above opened another
		user, pass := newUser(t, op)
		ts := codeTokens(t, browserLogin(t, identityClientID(t), user, pass), spa.ClientID, scope)
		require.NoError(t, env.DB.Exec(`UPDATE users SET status = 'suspended' WHERE username = ?`, user).Error)
		res := refreshWith(t, spa.ClientID, ts.RefreshToken, nil)
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
		assert.Contains(t, string(res.body), "invalid_grant")
	})

	t.Run("case 4: with rotation off the credential is kept and only the access token is re-minted", func(t *testing.T) {
		var tenantID int64
		require.NoError(t, env.DB.Raw(`SELECT tenant_id FROM tenants WHERE is_system`).Scan(&tenantID).Error)
		var before string
		require.NoError(t, env.DB.Raw(`SELECT session_config::text FROM security_settings WHERE tenant_id = ?`, tenantID).Scan(&before).Error)
		require.NoError(t, env.DB.Exec(`UPDATE security_settings SET session_config = session_config || '{"rotate_refresh_tokens": false}' WHERE tenant_id = ?`, tenantID).Error)
		t.Cleanup(func() {
			_ = env.DB.Exec(`UPDATE security_settings SET session_config = ?::jsonb WHERE tenant_id = ?`, before, tenantID).Error
			flushSettingsCache(t)
		})
		flushSettingsCache(t)

		spa := publicSPA(t, "refresh-no-rotate")
		ts := codeTokens(t, hostedLogin(t, adm), spa.ClientID, scope)
		for i := 0; i < 2; i++ {
			res := refreshWith(t, spa.ClientID, ts.RefreshToken, nil)
			require.Equal(t, http.StatusOK, res.status, string(res.body))
			var next tokenSet
			res.decode(t, &next)
			assert.NotEmpty(t, next.AccessToken)
			assert.NotEqual(t, ts.AccessToken, next.AccessToken, "a new access token is minted")
			assert.True(t, next.RefreshToken == "" || next.RefreshToken == ts.RefreshToken,
				"no new refresh credential is issued without rotation, got a different one")
		}
		var revoked bool
		require.NoError(t, env.DB.Raw(`SELECT is_revoked FROM oauth_refresh_tokens WHERE token_hash = ?`,
			crypto.HashRefreshToken(ts.RefreshToken)).Scan(&revoked).Error)
		assert.False(t, revoked, "the original credential stays valid")
	})
}

// flushSettingsCache drops cached security settings so a direct DB edit is
// read on the next request.
func flushSettingsCache(t *testing.T) {
	t.Helper()
	ctx := context.Background() // also runs from t.Cleanup, after t.Context is cancelled
	keys, err := env.Redis.Keys(ctx, "*security*").Result()
	require.NoError(t, err)
	if len(keys) > 0 {
		require.NoError(t, env.Redis.Del(ctx, keys...).Err())
	}
}
