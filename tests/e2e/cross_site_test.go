//go:build e2e

package e2e_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

const (
	spaOrigin     = "https://app.rp-example.test"
	evilOrigin    = "https://evil.rp-example.test"
	spaPostLogout = "https://app.rp-example.test/logged-out"
)

// crossSiteSPA registers a public SPA on its own registrable domain, with its
// origin and post-logout URI, as TST-015's fixture describes.
func crossSiteSPA(t *testing.T) (registered, *agent) {
	adm, op := admin(t)
	spa := registerClient(t, op, adm, clientSpec{
		name: "cross-site-spa", clientType: "spa", authMethod: "none",
		grants:       []string{"authorization_code", "refresh_token"},
		scopes:       []string{"openid", "profile", "offline_access"},
		redirectURIs: []string{spaRedirect}, corsOrigins: []string{spaOrigin}, logoutURIs: []string{spaPostLogout},
		domain: "app.rp-example.test",
	})
	return spa, hostedLogin(t, adm)
}

// TestCrossSiteSPA_CORS (TST-015 cases 2-4, HTTP level): the SPA's registered
// origin gets a CORS answer on the token, userinfo and revoke endpoints, never
// with credentials; an unregistered sibling origin gets none.
func TestCrossSiteSPA_CORS(t *testing.T) {
	spa, b := crossSiteSPA(t)
	a := newAgent(t)

	preflight := func(origin, path, method string) response {
		return a.do(http.MethodOptions, pub(path), "", nil,
			"Origin", origin, "Access-Control-Request-Method", method,
			"Access-Control-Request-Headers", "authorization, content-type")
	}

	for _, ep := range []struct{ path, method string }{
		{"/api/v1/oauth/token", http.MethodPost},
		{"/api/v1/oauth/userinfo", http.MethodGet},
		{"/api/v1/oauth/revoke", http.MethodPost},
	} {
		t.Run("registered origin preflight "+ep.path, func(t *testing.T) {
			res := preflight(spaOrigin, ep.path, ep.method)
			assert.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.status, string(res.body))
			assert.Equal(t, spaOrigin, res.header.Get("Access-Control-Allow-Origin"))
			assert.Contains(t, strings.Join(res.header.Values("Vary"), ","), "Origin")
			assert.Empty(t, res.header.Get("Access-Control-Allow-Credentials"), "a registered origin never receives credentials")
		})
		t.Run("unregistered origin preflight "+ep.path, func(t *testing.T) {
			res := preflight(evilOrigin, ep.path, ep.method)
			assert.Empty(t, res.header.Get("Access-Control-Allow-Origin"))
			assert.Empty(t, res.header.Get("Access-Control-Allow-Credentials"))
		})
	}

	t.Run("the actual token, userinfo and revoke calls carry the origin", func(t *testing.T) {
		verifier := oauth2.GenerateVerifier()
		q := url.Values{"response_type": {"code"}, "client_id": {spa.ClientID}, "redirect_uri": {spaRedirect},
			"scope": {"openid profile offline_access"}, "state": {"s"}, "nonce": {"n"},
			"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
		back := authorizeInBrowser(t, b, "https://identity.example/oauth/authorize?"+q.Encode())
		res := a.do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
			"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "redirect_uri": {spaRedirect},
			"client_id": {spa.ClientID}, "code_verifier": {verifier},
		}, "Origin", spaOrigin)
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.Equal(t, spaOrigin, res.header.Get("Access-Control-Allow-Origin"))
		assert.Empty(t, res.header.Values("Set-Cookie"), "a cross-site token response sets no cookies")
		var ts tokenSet
		res.decode(t, &ts)

		res = a.do(http.MethodGet, pub("/api/v1/oauth/userinfo"), ts.AccessToken, nil, "Origin", spaOrigin)
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.Equal(t, spaOrigin, res.header.Get("Access-Control-Allow-Origin"))
		assert.NotContains(t, string(res.body), `"email"`, "userinfo is filtered to the granted scopes (no email scope)")

		res = a.do(http.MethodPost, pub("/api/v1/oauth/revoke"), "", url.Values{
			"token": {ts.RefreshToken}, "client_id": {spa.ClientID},
		}, "Origin", spaOrigin)
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.Equal(t, spaOrigin, res.header.Get("Access-Control-Allow-Origin"))
	})
}

// TestCrossSiteSPA_RedirectURIVariantsNeverRedirect (TST-015 case 11): a
// redirect_uri that only resembles the registered one (suffix, prefix,
// encoded, fragment, userinfo, other scheme) is refused on the authorize
// response itself, never sent back to the presented URI (RFC 6749 §4.1.2.1).
func TestCrossSiteSPA_RedirectURIVariantsNeverRedirect(t *testing.T) {
	spa, b := crossSiteSPA(t)
	for _, variant := range []string{
		spaRedirect + "/../evil",
		spaRedirect + "x",
		spaRedirect + "?next=https://evil.example",
		spaRedirect + "#frag",
		"https://app.rp-example.test.evil.example/callback",
		"https://evil.example@app.rp-example.test/callback",
		"https://app.rp-example.test%2F@evil.example/callback",
		"http://app.rp-example.test/callback",
		"https://APP.rp-example.test/callback",
		"https://app.rp-example.test/Callback",
	} {
		t.Run(variant, func(t *testing.T) {
			q := url.Values{"response_type": {"code"}, "client_id": {spa.ClientID}, "redirect_uri": {variant},
				"scope": {"openid"}, "state": {"s"}, "code_challenge": {crypto.GeneratePKCEChallenge(oauth2.GenerateVerifier())},
				"code_challenge_method": {"S256"}}
			res := b.do(http.MethodGet, pub("/api/v1/oauth/authorize?"+q.Encode()), "", nil)
			assert.NotEqual(t, http.StatusOK, res.status, string(res.body))
			assert.Empty(t, res.header.Get("Location"), "never redirected")
			assert.NotContains(t, string(res.body), `"redirect_uri":"`+variant, "the unregistered URI is never handed back")
			assert.NotContains(t, string(res.body), "code=", "no code is issued")
		})
	}
}

// TestCrossSiteSPA_OriginRegistration (TST-015 case 12): a plain-http SPA
// origin is refused at registration; loopback is the development exception.
func TestCrossSiteSPA_OriginRegistration(t *testing.T) {
	spa, _ := crossSiteSPA(t)
	_, op := admin(t)
	a := newAgent(t)
	for origin, ok := range map[string]bool{
		"http://app.rp-example.test":       false,
		"https://app.rp-example.test/path": false,
		"https://*.rp-example.test":        false,
		"http://127.0.0.1:5173":            true,
		"https://other.rp-example.test":    true,
	} {
		t.Run(origin, func(t *testing.T) {
			res := a.do(http.MethodPost, internal("/api/v1/clients/"+spa.UUID+"/uris"), op,
				map[string]string{"uri": origin, "type": "cors_origin_uri"})
			if ok {
				assert.Contains(t, []int{http.StatusOK, http.StatusCreated}, res.status, string(res.body))
			} else {
				assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
			}
		})
	}
}

// TestCrossSiteSPA_RPInitiatedLogout (TST-015 case 10, TST-017 case 7): an
// end_session request with the id_token_hint and the registered
// post_logout_redirect_uri redirects back with state and clears the hosted
// session cookies; an unregistered post_logout_redirect_uri is never followed.
func TestCrossSiteSPA_RPInitiatedLogout(t *testing.T) {
	spa, b := crossSiteSPA(t)
	adm, _ := admin(t)

	t.Run("unregistered post_logout_redirect_uri is not followed", func(t *testing.T) {
		ts := codeTokens(t, b, spa.ClientID, "openid profile offline_access")
		require.NotEmpty(t, ts.IDToken)
		q := url.Values{"id_token_hint": {ts.IDToken}, "post_logout_redirect_uri": {"https://evil.example/bye"}, "state": {"x"}}
		res := b.do(http.MethodGet, pub("/api/v1/oauth/end_session?"+q.Encode()), "", nil)
		assert.NotContains(t, res.header.Get("Location"), "evil.example")
	})

	t.Run("registered post_logout_redirect_uri gets state back and the session ends", func(t *testing.T) {
		b := hostedLogin(t, adm)
		ts := codeTokens(t, b, spa.ClientID, "openid profile offline_access")
		q := url.Values{"id_token_hint": {ts.IDToken}, "client_id": {spa.ClientID}, "post_logout_redirect_uri": {spaPostLogout}, "state": {"bye-1"}}
		res := b.do(http.MethodGet, pub("/api/v1/oauth/end_session?"+q.Encode()), "", nil)
		require.Equal(t, http.StatusFound, res.status, string(res.body))
		loc, err := url.Parse(res.header.Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "app.rp-example.test", loc.Host)
		assert.Equal(t, "/logged-out", loc.Path)
		assert.Equal(t, "bye-1", loc.Query().Get("state"))
		assert.NotContains(t, b.cookies, "__Host-access_token", "the hosted-login session cookie is cleared")

		// The refresh credential issued in that session no longer works.
		res = newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {ts.RefreshToken}, "client_id": {spa.ClientID},
		})
		assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
	})

	// BUG (found by this suite, not fixed: tests-only pass): OIDC RP-Initiated
	// Logout 1.0 §2 makes client_id OPTIONAL when id_token_hint is present; the
	// OP identifies the RP from the hint's aud. validateClientPostLogoutRedirect
	// only looks at the client_id parameter, so a standard RP that sends
	// id_token_hint + post_logout_redirect_uri (as the conformance suite does)
	// is logged out but never sent back. Fix: when client_id is empty, take it
	// from the verified id_token_hint's aud (and when both are present, require
	// they agree).
	t.Run("post_logout_redirect_uri is honoured with id_token_hint alone", func(t *testing.T) {
		b := hostedLogin(t, adm)
		ts := codeTokens(t, b, spa.ClientID, "openid profile offline_access")
		q := url.Values{"id_token_hint": {ts.IDToken}, "post_logout_redirect_uri": {spaPostLogout}, "state": {"bye-2"}}
		res := b.do(http.MethodGet, pub("/api/v1/oauth/end_session?"+q.Encode()), "", nil)
		require.Equal(t, http.StatusFound, res.status, string(res.body))
		assert.Contains(t, res.header.Get("Location"), "state=bye-2")
	})
}

// TestDeviceFlow_SingleIssuance (TST-014 case 13): RFC 8628 end to end. The
// device polls (authorization_pending), the signed-in user approves the
// user_code on the hosted login, the device receives tokens exactly once.
func TestDeviceFlow_SingleIssuance(t *testing.T) {
	adm, op := admin(t)
	dev := registerClient(t, op, adm, clientSpec{
		name: "e2e-tv", clientType: "spa", authMethod: "none",
		grants: []string{"urn:ietf:params:oauth:grant-type:device_code"}, scopes: []string{"openid"},
		redirectURIs: []string{spaRedirect}, domain: "app.rp-example.test",
	})
	tv := newAgent(t)
	res := tv.do(http.MethodPost, pub("/api/v1/oauth/device_authorization"), "", url.Values{"client_id": {dev.ClientID}, "scope": {"openid"}})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var da struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
	}
	res.decode(t, &da)
	require.NotEmpty(t, da.DeviceCode)

	poll := func() response {
		return tv.do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {da.DeviceCode}, "client_id": {dev.ClientID},
		})
	}
	res = poll()
	assert.Equal(t, http.StatusBadRequest, res.status)
	assert.Contains(t, string(res.body), "authorization_pending")

	b := hostedLogin(t, adm)
	res = b.do(http.MethodPost, pub("/api/v1/oauth/device"), "", url.Values{"user_code": {da.UserCode}})
	require.Equal(t, http.StatusOK, res.status, string(res.body))

	// The device waits its polling interval; age the last poll instead of
	// sleeping through it (a fast poll is answered slow_down, RFC 8628 §3.5).
	waitInterval := func() {
		require.NoError(t, env.DB.Exec(`UPDATE oauth_device_codes SET last_poll_at = now() - interval '1 hour' WHERE user_code = ?`, da.UserCode).Error)
	}
	waitInterval()
	got := poll()
	require.Equal(t, http.StatusOK, got.status, string(got.body))
	var ts tokenSet
	got.decode(t, &ts)
	assert.NotEmpty(t, ts.AccessToken)

	waitInterval()
	res = poll()
	assert.Equal(t, http.StatusBadRequest, res.status, "a device code is redeemed once: %s", res.body)
	assert.NotContains(t, string(res.body), "slow_down")
}

// TestCrossSiteSPA_HostedSignIn (OAU-047): signing in on the hosted login for an
// app on another registrable domain leaves the hosted login's own session in the
// browser: it reads the account, which the login page does before it returns to
// the app, and it answers the app's authorize request. Tokens returned in the
// body stay the app's and cannot read the account.
func TestCrossSiteSPA_HostedSignIn(t *testing.T) {
	spa, _ := crossSiteSPA(t)
	_, op := admin(t)
	user, pass := newUser(t, op)

	b := browserLogin(t, spa.ClientID, user, pass)
	res := b.do(http.MethodGet, pub("/api/v1/account/"), "", nil)
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	ts := codeTokens(t, b, spa.ClientID, "openid profile offline_access")
	require.NotEmpty(t, ts.IDToken)

	res = newAgent(t).do(http.MethodPost, pub("/api/v1/login?client_id="+url.QueryEscape(spa.ClientID)), "",
		map[string]string{"username": user, "password": pass})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var direct tokenSet
	res.decode(t, &direct)
	res = newAgent(t).do(http.MethodGet, pub("/api/v1/account/"), direct.AccessToken, nil)
	assert.Equal(t, http.StatusForbidden, res.status, string(res.body))
}
