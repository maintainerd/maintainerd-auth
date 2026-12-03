//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestSecurityHeaders_AllHosts (TST-014 case 7): both routers answer with the
// hardening headers, including frame-ancestors 'none' so neither host can be
// framed. HSTS is sent only when APP_ENV=production, which the harness is not
// (plain-HTTP test servers); its production gate has a unit test.
func TestSecurityHeaders_AllHosts(t *testing.T) {
	a := newAgent(t)
	for name, u := range map[string]string{
		"public discovery": pub("/.well-known/openid-configuration"),
		"public API error": pub("/api/v1/oauth/userinfo"),
		"internal API":     internal("/api/v1/clients"),
	} {
		t.Run(name, func(t *testing.T) {
			h := a.do(http.MethodGet, u, "", nil).header
			assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"))
			assert.Equal(t, "DENY", h.Get("X-Frame-Options"))
			assert.Contains(t, h.Get("Content-Security-Policy"), "frame-ancestors 'none'")
			assert.Equal(t, "strict-origin-when-cross-origin", h.Get("Referrer-Policy"))
			assert.NotEmpty(t, h.Get("X-Request-ID"))
		})
	}
}

// TestHostedLogin_CookiesCSRFAndLogout (TST-014 case 8, TST-017 case 7): the
// hosted login's session cookies are __Host-/__Secure-, HttpOnly and SameSite;
// cookie-authenticated writes need the double-submit CSRF header; and logout
// clears the cookies and kills the session token even when replayed by value.
func TestHostedLogin_CookiesCSRFAndLogout(t *testing.T) {
	adm, _ := admin(t)
	b := hostedLogin(t, adm)

	access := b.lastSetCookie("__Host-access_token")
	require.NotNil(t, access, "login with X-Token-Delivery: cookie sets the access cookie")
	assert.True(t, access.Secure)
	assert.True(t, access.HttpOnly)
	assert.Equal(t, "/", access.Path)
	assert.Empty(t, access.Domain, "__Host- cookies are host-only")
	assert.Contains(t, []http.SameSite{http.SameSiteStrictMode, http.SameSiteLaxMode}, access.SameSite)

	refresh := b.lastSetCookie("__Secure-refresh_token")
	require.NotNil(t, refresh)
	assert.True(t, refresh.Secure)
	assert.True(t, refresh.HttpOnly)
	assert.NotEqual(t, "/", refresh.Path, "the refresh cookie is scoped to the refresh endpoint")

	csrf := b.lastSetCookie("__Host-csrf")
	require.NotNil(t, csrf)
	assert.True(t, csrf.Secure)
	assert.False(t, csrf.HttpOnly, "the SPA must read it to echo it")
	assert.Equal(t, http.SameSiteStrictMode, csrf.SameSite)

	sessionValue := b.cookies["__Host-access_token"].Value
	write := func(headers ...string) response {
		return b.do(http.MethodPost, pub("/api/v1/user-settings"), "", map[string]any{"timezone": "UTC"}, headers...)
	}
	t.Run("a cookie-authenticated write without the CSRF header is 403", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, write("X-CSRF-Token", "").status)
	})
	t.Run("a mismatched CSRF header is 403", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, write("X-CSRF-Token", "not-the-cookie").status)
	})
	t.Run("the echoed CSRF header passes the CSRF gate", func(t *testing.T) {
		assert.NotEqual(t, http.StatusForbidden, write().status)
	})

	t.Run("logout clears the cookies and ends the session", func(t *testing.T) {
		res := b.do(http.MethodPost, pub("/api/v1/logout"), "", map[string]any{})
		require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.status, string(res.body))
		cleared := b.lastSetCookie("__Host-access_token")
		require.NotNil(t, cleared)
		assert.True(t, cleared.MaxAge < 0 || cleared.Value == "", "the access cookie is expired on logout")
		assert.Equal(t, "/", cleared.Path)

		// A copy of the cookie taken before logout (another tab, an attacker)
		// no longer authenticates: the session is revoked server-side.
		res = newAgent(t).do(http.MethodGet, pub("/api/v1/oauth/userinfo"), sessionValue, nil)
		assert.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
	})
}

// newUser creates an active user in the system tenant through the management
// API and returns its username and password.
func newUser(t *testing.T, op string) (string, string) {
	t.Helper()
	n := agentSeq.Add(1)
	username, password := fmt.Sprintf("e2e-user-%d", n), "E2e-Strong-Passw0rd!-x9"
	res := newAgent(t).do(http.MethodPost, internal("/api/v1/users"), op, map[string]any{
		"username": username, "email": username + "@e2e.test", "password": password, "status": "active",
	})
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, res.status, string(res.body))
	// The account surface requires a verified email and an admin-created user
	// must first change its password; both are their own flows, not
	// preconditions of every test.
	require.NoError(t, env.DB.Exec(`UPDATE users SET is_email_verified = true, email_verified_at = now(), force_password_change = false WHERE username = ?`, username).Error)
	return username, password
}

// TestLoginAbuse_LockoutAndIPLimit (TST-014 case 9, TST-001 cases 2 and 4):
// repeated wrong passwords lock the account (a correct password is then
// refused too), and one IP over the credential budget gets 429 + Retry-After
// while another IP is unaffected.
func TestLoginAbuse_LockoutAndIPLimit(t *testing.T) {
	adm, op := admin(t)
	identity := identityClientID(t)
	login := func(a *agent, user, pass string) response {
		return a.do(http.MethodPost, pub("/api/v1/login?client_id="+url.QueryEscape(identity)), "",
			map[string]string{"username": user, "password": pass})
	}

	t.Run("wrong passwords lock the account", func(t *testing.T) {
		user, pass := newUser(t, op)
		var last response
		for i := 0; i < 8; i++ {
			last = login(newAgent(t), user, "wrong-password-"+fmt.Sprint(i))
			require.NotEqual(t, http.StatusOK, last.status)
			if strings.Contains(strings.ToLower(string(last.body)), "locked") {
				break
			}
		}
		assert.Contains(t, strings.ToLower(string(last.body)), "locked", "no lockout after repeated failures: %s", last.body)
		res := login(newAgent(t), user, pass)
		assert.NotEqual(t, http.StatusOK, res.status, "a locked account refuses even the right password")
		assert.Contains(t, strings.ToLower(string(res.body)), "locked")
	})

	t.Run("one IP over the credential budget gets 429 with Retry-After", func(t *testing.T) {
		a := newAgent(t)
		var res response
		for i := 0; i < 12 && res.status != http.StatusTooManyRequests; i++ {
			res = login(a, fmt.Sprintf("nobody-%d", i), "x")
		}
		require.Equal(t, http.StatusTooManyRequests, res.status, string(res.body))
		assert.NotEmpty(t, res.header.Get("Retry-After"))
		ok := login(newAgent(t), adm.Username, adm.Password)
		assert.Equal(t, http.StatusOK, ok.status, "another IP keeps its own budget: %s", ok.body)
	})
}

// TestAccountSessions_RevocationStopsLiveTokens (TST-017 cases 3-4): revoking
// one session, or "sign out my other devices", makes that session's live access
// token fail on its very next request, and spares the caller's own.
func TestAccountSessions_RevocationStopsLiveTokens(t *testing.T) {
	_, op := admin(t)
	user, pass := newUser(t, op)
	identity := identityClientID(t)
	alive := func(b *agent) int {
		res := b.do(http.MethodGet, pub("/api/v1/account/sessions"), "", nil)
		return res.status
	}
	stepUp := func(b *agent) string {
		tok, err := harness.StepUp(b.cookies["__Host-access_token"].Value)
		require.NoError(t, err)
		return tok
	}
	sid := func(b *agent) string {
		c, err := jwt.ValidateAccessToken(b.cookies["__Host-access_token"].Value)
		require.NoError(t, err)
		s, _ := c["sid"].(string)
		require.NotEmpty(t, s)
		return s
	}

	t.Run("revoke one session", func(t *testing.T) {
		laptop, phone := browserLogin(t, identity, user, pass), browserLogin(t, identity, user, pass)
		require.Equal(t, http.StatusOK, alive(laptop))
		require.Equal(t, http.StatusOK, alive(phone))
		res := newAgent(t).do(http.MethodDelete, pub("/api/v1/account/sessions/"+sid(phone)), stepUp(laptop), nil)
		require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.status, string(res.body))
		assert.Equal(t, http.StatusUnauthorized, alive(phone), "the revoked session's live token must stop working")
		assert.Equal(t, http.StatusOK, alive(laptop), "other sessions are unaffected")
	})

	t.Run("sign out other devices", func(t *testing.T) {
		laptop, phone, tablet := browserLogin(t, identity, user, pass), browserLogin(t, identity, user, pass), browserLogin(t, identity, user, pass)
		res := newAgent(t).do(http.MethodDelete, pub("/api/v1/account/sessions/others"), stepUp(laptop), nil)
		require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.status, string(res.body))
		assert.Equal(t, http.StatusUnauthorized, alive(phone))
		assert.Equal(t, http.StatusUnauthorized, alive(tablet))
		assert.Equal(t, http.StatusOK, alive(laptop), "the caller's own session is spared")
	})
}
