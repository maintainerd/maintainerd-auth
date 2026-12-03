//go:build e2e

package e2e_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

func sessionToken(b *agent) string { return b.cookies["__Host-access_token"].Value }

func sidOf(t *testing.T, token string) string {
	t.Helper()
	s, _ := accessClaims(t, token)["sid"].(string)
	require.NotEmpty(t, s)
	return s
}

// live reports whether browser b's session still authenticates.
func live(b *agent) int {
	return b.do(http.MethodGet, pub("/api/v1/account/sessions"), "", nil).status
}

// TestSession_FixationAndConcurrentLimit (TST-017 cases 1 and 9).
func TestSession_FixationAndConcurrentLimit(t *testing.T) {
	_, op := admin(t)
	identity := identityClientID(t)

	t.Run("case 1: a planted session cookie is replaced at login, never upgraded", func(t *testing.T) {
		attacker, attackerPass := newUser(t, op)
		victim, victimPass := newUser(t, op)
		planted := sessionToken(browserLogin(t, identity, attacker, attackerPass))

		// The victim's browser carries the attacker's cookie when she signs in.
		b := newAgent(t)
		b.cookies["__Host-access_token"] = &http.Cookie{Name: "__Host-access_token", Value: planted}
		res := b.do(http.MethodPost, pub("/api/v1/login?client_id="+url.QueryEscape(identity)), "",
			map[string]string{"username": victim, "password": victimPass}, "X-Token-Delivery", "cookie")
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		issued := sessionToken(b)
		require.NotEqual(t, planted, issued, "login must issue a new session credential")
		assert.NotEqual(t, sidOf(t, planted), sidOf(t, issued), "the victim's session is a new one")

		// The planted credential still belongs to the attacker only.
		c := accessClaims(t, planted)
		var attackerUUID string
		require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE username = ?`, attacker).Scan(&attackerUUID).Error)
		assert.Equal(t, attackerUUID, c["sub"])
		res = newAgent(t).do(http.MethodGet, pub("/api/v1/account/"), planted, nil)
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.NotContains(t, string(res.body), victim, "the attacker's credential never sees the victim's account")
	})

	t.Run("case 9: the sixth sign-in evicts the oldest session (max 5)", func(t *testing.T) {
		user, pass := newUser(t, op)
		var browsers []*agent
		for i := 0; i < 6; i++ {
			browsers = append(browsers, browserLogin(t, identity, user, pass))
		}
		assert.Equal(t, http.StatusUnauthorized, live(browsers[0]), "the oldest session is evicted")
		for i, b := range browsers[1:] {
			assert.Equal(t, http.StatusOK, live(b), "session %d stays", i+1)
		}
		var active int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM user_sessions s JOIN users u ON u.user_id = s.user_id
			WHERE u.username = ? AND s.revoked_at IS NULL AND s.expires_at > now()`, user).Scan(&active).Error)
		assert.Equal(t, int64(5), active)
	})
}

// TestSession_PasswordChangeAndTimeouts (TST-017 cases 5 and 8).
func TestSession_PasswordChangeAndTimeouts(t *testing.T) {
	_, op := admin(t)
	identity := identityClientID(t)

	t.Run("case 5: changing the password ends the other sessions", func(t *testing.T) {
		user, pass := newUser(t, op)
		laptop, phone := browserLogin(t, identity, user, pass), browserLogin(t, identity, user, pass)
		tok, err := harness.StepUp(sessionToken(laptop))
		require.NoError(t, err)
		res := newAgent(t).do(http.MethodPut, pub("/api/v1/account/password"), tok,
			map[string]string{"current_password": pass, "new_password": "Changed-Passw0rd!-e2e-7"})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.Equal(t, http.StatusUnauthorized, live(phone), "revoke_sessions_on_password_change is on by default")
		assert.Equal(t, http.StatusOK, live(laptop), "the session that changed the password stays")
		assert.NotEqual(t, http.StatusOK, passwordLogin(t, user, pass).status, "the old password is dead")
	})

	t.Run("case 5: an administrator's password reset ends every session", func(t *testing.T) {
		_, op := admin(t)
		user, pass := newUser(t, op)
		b := browserLogin(t, identity, user, pass)
		var uuid string
		require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE username = ?`, user).Scan(&uuid).Error)
		res := newAgent(t).do(http.MethodPut, internal("/api/v1/users/"+uuid+"/password"), op,
			map[string]any{"password": "Admin-Reset-Passw0rd!-9"})
		require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.status, string(res.body))
		assert.Equal(t, http.StatusUnauthorized, live(b))
	})

	t.Run("case 8: idle and absolute timeouts", func(t *testing.T) {
		user, pass := newUser(t, op)
		idle, absolute, active := browserLogin(t, identity, user, pass), browserLogin(t, identity, user, pass), browserLogin(t, identity, user, pass)
		age := func(b *agent, set string) {
			require.NoError(t, env.DB.Exec(`UPDATE user_sessions SET `+set+` WHERE user_session_uuid = ?`, sidOf(t, sessionToken(b))).Error)
		}
		age(idle, `last_active_at = now() - make_interval(secs => idle_timeout_seconds + 1)`)
		assert.Equal(t, http.StatusUnauthorized, live(idle), "idle past the timeout")

		age(absolute, `expires_at = now() - interval '1 second', last_active_at = now()`)
		assert.Equal(t, http.StatusUnauthorized, live(absolute), "past the absolute lifetime, however active")

		// Activity moves last_active_at (touches are throttled, so start well
		// in the past) and never extends expires_at.
		age(active, `last_active_at = now() - interval '10 minutes'`)
		var before struct {
			LastActiveAt time.Time
			ExpiresAt    time.Time
		}
		read := func(out any) {
			require.NoError(t, env.DB.Raw(`SELECT last_active_at, expires_at FROM user_sessions WHERE user_session_uuid = ?`,
				sidOf(t, sessionToken(active))).Scan(out).Error)
		}
		read(&before)
		require.Equal(t, http.StatusOK, live(active))
		var after struct {
			LastActiveAt time.Time
			ExpiresAt    time.Time
		}
		read(&after)
		assert.True(t, after.LastActiveAt.After(before.LastActiveAt), "activity extends the idle window")
		assert.True(t, after.ExpiresAt.Equal(before.ExpiresAt), "activity never extends the absolute lifetime")
	})
}

// TestBackchannelLogout_DeliveryAndInboundReplay (TST-017 cases 10 and 11).
func TestBackchannelLogout_DeliveryAndInboundReplay(t *testing.T) {
	adm, op := admin(t)

	t.Run("case 10: logout notifies the RP the session signed in to", func(t *testing.T) {
		got := make(chan string, 4)
		rp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			got <- r.PostFormValue("logout_token")
		}))
		defer rp.Close()
		spa := publicSPA(t, "bcl-rp")
		require.NoError(t, env.DB.Exec(`UPDATE clients SET backchannel_logout_uri = ? WHERE identifier = ?`,
			rp.URL+"/backchannel-logout", spa.ClientID).Error)

		user, pass := newUser(t, op)
		b := browserLogin(t, identityClientID(t), user, pass)
		codeTokens(t, b, spa.ClientID, "openid offline_access")
		sid := sidOf(t, sessionToken(b))

		res := b.do(http.MethodPost, pub("/api/v1/logout"), "", map[string]any{})
		require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.status, string(res.body))

		var token string
		select {
		case token = <-got:
		case <-time.After(10 * time.Second):
			t.Fatal("the relying party was never notified")
		}
		parts := strings.Split(token, ".")
		require.Len(t, parts, 3)
		hdr, err := base64.RawURLEncoding.DecodeString(parts[0])
		require.NoError(t, err)
		var h map[string]any
		require.NoError(t, json.Unmarshal(hdr, &h))
		assert.Equal(t, "logout+jwt", h["typ"])

		c, err := jwt.ValidateTokenWithContext(t.Context(), token)
		require.NoError(t, err, "the logout token verifies under the published key")
		assert.Equal(t, config.AppPublicHostname, c["iss"])
		assert.Equal(t, sid, c["sid"])
		assert.NotEmpty(t, c["sub"])
		assert.Contains(t, []any{spa.ClientID, []any{spa.ClientID}}, c["aud"])
		events, _ := c["events"].(map[string]any)
		assert.Contains(t, events, jwt.BackchannelLogoutEventURI)
		assert.NotContains(t, c, "nonce", "a logout token is not an ID token")
		_, err = jwt.ValidateAccessToken(token)
		assert.Error(t, err, "and never an access token")
	})

	t.Run("case 11: an inbound logout token is accepted once", func(t *testing.T) {
		identity := identityClientID(t)
		logout, err := jwt.GenerateLogoutToken(config.AppPublicHostname, identity, "unknown-sub", "")
		require.NoError(t, err)
		post := func() response {
			return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/logout/backchannel?client_id="+url.QueryEscape(identity)), "",
				url.Values{"logout_token": {logout}})
		}
		first := post()
		require.Equal(t, http.StatusOK, first.status, string(first.body))
		second := post()
		assert.Equal(t, http.StatusBadRequest, second.status, "a replayed jti is refused: %s", second.body)
		_ = adm
	})
}
