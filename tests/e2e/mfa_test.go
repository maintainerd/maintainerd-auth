//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// authenticator is the user's TOTP app. Codes are generated for consecutive
// time steps around t0, so each use is a fresh step (the server refuses a
// step it has already accepted) and all of them stay inside the ±1 step skew.
type authenticator struct {
	secret string
	digits otp.Digits
	t0     time.Time
	next   int // step offset of the next fresh code, starting at -1
	backup []string
}

func (a *authenticator) code(t *testing.T, offset int) string {
	t.Helper()
	c, err := totp.GenerateCodeCustom(a.secret, a.t0.Add(time.Duration(offset)*30*time.Second),
		totp.ValidateOpts{Period: 30, Digits: a.digits, Algorithm: otp.AlgorithmSHA1})
	require.NoError(t, err)
	return c
}

func (a *authenticator) fresh(t *testing.T) string {
	t.Helper()
	require.LessOrEqual(t, a.next, 1, "only three fresh steps fit in the skew window")
	c := a.code(t, a.next)
	a.next++
	return c
}

func passwordLogin(t *testing.T, user, pass string) response {
	t.Helper()
	return newAgent(t).do(http.MethodPost, pub("/api/v1/login?client_id="+url.QueryEscape(identityClientID(t))), "",
		map[string]string{"username": user, "password": pass})
}

func accessClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	c, err := jwt.ValidateAccessToken(token)
	require.NoError(t, err)
	return c
}

// enrolTOTP enrols and activates TOTP for the bearer of token.
func enrolTOTP(t *testing.T, token string) *authenticator {
	t.Helper()
	a := newAgent(t)
	res := a.do(http.MethodPost, pub("/api/v1/mfa/totp/enroll"), token, map[string]any{})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var enrol struct {
		Secret string `json:"secret"`
		Digits int    `json:"digits"`
	}
	res.decode(t, &enrol)
	require.NotEmpty(t, enrol.Secret)
	auth := &authenticator{secret: enrol.Secret, digits: otp.DigitsSix, t0: time.Now(), next: -1}
	if enrol.Digits == 8 {
		auth.digits = otp.DigitsEight
	}
	res = a.do(http.MethodPost, pub("/api/v1/mfa/totp/verify"), token, map[string]string{"code": auth.fresh(t)})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var codes struct {
		Codes []string `json:"codes"`
	}
	res.decode(t, &codes)
	auth.backup = codes.Codes
	return auth
}

// TestMFA_TOTPLoginAndStepUp (TST-014 case 10, TST-009 cases 4, 5, 9 and 12,
// TST-017 case 2) on the real routers: enrol TOTP, sign in with the second
// factor to acr=2, step up an acr=1 session, and reset MFA only with a fresh
// step-up.
func TestMFA_TOTPLoginAndStepUp(t *testing.T) {
	_, op := admin(t)
	user, pass := newUser(t, op)

	res := passwordLogin(t, user, pass)
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var first struct {
		AccessToken string `json:"access_token"`
	}
	res.decode(t, &first)
	auth := enrolTOTP(t, first.AccessToken)

	// The password alone now yields a challenge, not a session.
	res = passwordLogin(t, user, pass)
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var challenge struct {
		AccessToken       string   `json:"access_token"`
		MFARequired       bool     `json:"mfa_required"`
		MFAChallengeToken string   `json:"mfa_challenge_token"`
		MFAAllowedMethods []string `json:"mfa_allowed_methods"`
	}
	res.decode(t, &challenge)
	require.True(t, challenge.MFARequired, string(res.body))
	require.Empty(t, challenge.AccessToken, "no session before the second factor")
	require.Contains(t, challenge.MFAAllowedMethods, "totp")

	verify := func(method, code string) response {
		return newAgent(t).do(http.MethodPost, pub("/api/v1/login/mfa/verify?client_id="+url.QueryEscape(identityClientID(t))), "", map[string]string{
			"mfa_challenge_token": challenge.MFAChallengeToken, "method": method, "code": code})
	}

	t.Run("a wrong code and a disallowed method are refused", func(t *testing.T) {
		res := verify("totp", "000000")
		assert.NotEqual(t, http.StatusOK, res.status, string(res.body))
		assert.NotContains(t, string(res.body), "client_id", "refused for the code, not the request shape")
		assert.NotContains(t, string(res.body), "access_token")
		// TST-009 case 12: sms is not an allowed method (allow_sms=false), so
		// it is refused whatever code is sent.
		res = verify("sms", auth.code(t, 0))
		assert.NotEqual(t, http.StatusOK, res.status, string(res.body))
		assert.NotContains(t, string(res.body), "access_token")
	})

	code := auth.fresh(t)
	res = verify("totp", code)
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	var mfaLogin struct {
		AccessToken string `json:"access_token"`
	}
	res.decode(t, &mfaLogin)
	c := accessClaims(t, mfaLogin.AccessToken)
	assert.Equal(t, "2", c["acr"], "TST-014 case 10: the TOTP login is acr=2")
	assert.Contains(t, c["amr"], "otp")

	t.Run("TST-009 case 9: the same TOTP code is single use", func(t *testing.T) {
		res := passwordLogin(t, user, pass)
		var again struct {
			MFAChallengeToken string `json:"mfa_challenge_token"`
		}
		res.decode(t, &again)
		res = newAgent(t).do(http.MethodPost, pub("/api/v1/login/mfa/verify?client_id="+url.QueryEscape(identityClientID(t))), "", map[string]string{
			"mfa_challenge_token": again.MFAChallengeToken, "method": "totp", "code": code})
		assert.NotEqual(t, http.StatusOK, res.status, "a replayed TOTP step must be refused: %s", res.body)
		assert.NotContains(t, string(res.body), "access_token")
	})

	t.Run("TST-017 case 2: step-up mints a new acr=2 token; the old one is not upgraded", func(t *testing.T) {
		// An acr=1 token of the same session, as a password-only page holds it.
		s := func(k string) string { v, _ := c[k].(string); return v }
		acr1, err := jwt.GenerateAccessTokenWithOptions(s("sub"), s("scope"), config.AppPublicHostname, s("aud"),
			s("client_id"), s("provider_id"), &jwt.AccessTokenOptions{ACR: jwt.ACRLevel1, AMR: []string{"pwd"},
				AuthTime: time.Now().Add(-time.Hour), SessionID: s("sid")})
		require.NoError(t, err)

		a := newAgent(t)
		res := a.do(http.MethodPost, pub("/api/v1/mfa/step-up/challenge"), acr1, map[string]any{})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var ch struct {
			ChallengeToken string `json:"challenge_token"`
		}
		res.decode(t, &ch)
		require.NotEmpty(t, ch.ChallengeToken)

		res = a.do(http.MethodPost, pub("/api/v1/mfa/step-up/verify"), acr1,
			map[string]string{"challenge_token": ch.ChallengeToken, "method": "totp", "code": auth.fresh(t)})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var up struct {
			AccessToken string `json:"access_token"`
		}
		res.decode(t, &up)
		upc := accessClaims(t, up.AccessToken)
		assert.Equal(t, "2", upc["acr"])
		assert.NotEqual(t, acr1, up.AccessToken)
		assert.Equal(t, "1", accessClaims(t, acr1)["acr"], "the presented token is never elevated in place")
		authTime, _ := upc["auth_time"].(float64)
		assert.WithinDuration(t, time.Now(), time.Unix(int64(authTime), 0), time.Minute, "step-up refreshes auth_time")

		res = a.do(http.MethodPost, pub("/api/v1/mfa/step-up/verify"), acr1,
			map[string]string{"challenge_token": ch.ChallengeToken, "method": "totp", "code": auth.code(t, 1)})
		assert.NotEqual(t, http.StatusOK, res.status, "the challenge and the code are single use: %s", res.body)
	})

	t.Run("TST-009 cases 4-5: MFA self-reset needs a fresh step-up", func(t *testing.T) {
		s := func(k string) string { v, _ := c[k].(string); return v }
		mint := func(authTime time.Time) string {
			tok, err := jwt.GenerateAccessTokenWithOptions(s("sub"), s("scope"), config.AppPublicHostname, s("aud"),
				s("client_id"), s("provider_id"), &jwt.AccessTokenOptions{ACR: jwt.ACRLevel2, AMR: []string{"pwd", "otp"},
					AuthTime: authTime, SessionID: s("sid")})
			require.NoError(t, err)
			return tok
		}
		status := func() bool {
			res := newAgent(t).do(http.MethodGet, pub("/api/v1/mfa/status"), mint(time.Now()), nil)
			require.Equal(t, http.StatusOK, res.status, string(res.body))
			var st struct {
				IsTOTPEnabled bool `json:"is_totp_enabled"`
			}
			res.decode(t, &st)
			return st.IsTOTPEnabled
		}

		res := newAgent(t).do(http.MethodPost, pub("/api/v1/mfa/reset"), mint(time.Now().Add(-time.Hour)), map[string]any{})
		assert.Equal(t, http.StatusForbidden, res.status, string(res.body))
		assert.Contains(t, string(res.body), "step_up")
		require.True(t, status(), "a stale step-up removes nothing")

		res = newAgent(t).do(http.MethodPost, pub("/api/v1/mfa/reset"), mint(time.Now()), map[string]any{})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.False(t, status(), "a fresh step-up resets every factor")
		res = passwordLogin(t, user, pass)
		assert.NotContains(t, string(res.body), `"mfa_required":true`, "with no factor left the password signs in again")
	})
}

// TestMFA_GuardsAroundFactors (TST-009 cases 3 and 7).
func TestMFA_GuardsAroundFactors(t *testing.T) {
	adm, op := admin(t)

	t.Run("case 7: repeated wrong codes lock the factor, and then the right code is refused too", func(t *testing.T) {
		user, pass := newUser(t, op)
		res := passwordLogin(t, user, pass)
		var first struct {
			AccessToken string `json:"access_token"`
		}
		res.decode(t, &first)
		auth := enrolTOTP(t, first.AccessToken)
		res = passwordLogin(t, user, pass)
		var ch struct {
			MFAChallengeToken string `json:"mfa_challenge_token"`
		}
		res.decode(t, &ch)
		verify := func(code string) response {
			return newAgent(t).do(http.MethodPost, pub("/api/v1/login/mfa/verify?client_id="+url.QueryEscape(identityClientID(t))), "",
				map[string]string{"mfa_challenge_token": ch.MFAChallengeToken, "method": "totp", "code": code})
		}
		// The per-user TOTP limiter allows 5 failures (security.MaxLoginAttempts);
		// the login step reports a locked factor as "invalid TOTP code" too, so
		// the lock is observed by the right code being refused.
		for i := 0; i < 6; i++ {
			res := verify(fmt.Sprintf("%06d", 100000+i))
			require.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
		}
		res = verify(auth.fresh(t))
		assert.NotEqual(t, http.StatusOK, res.status, "a correct code after the lock is refused: %s", res.body)
		assert.NotContains(t, string(res.body), "access_token")
	})

	t.Run("case 3: an admin resetting their own MFA needs a fresh step-up (decided)", func(t *testing.T) {
		var adminUUID string
		require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE username = ? AND tenant_id = ?`, adm.Username, adm.TenantID).Scan(&adminUUID).Error)
		c := accessClaims(t, op)
		s := func(k string) string { v, _ := c[k].(string); return v }
		stale, err := jwt.GenerateAccessTokenWithOptions(s("sub"), s("scope"), config.AppPublicHostname, s("aud"),
			s("client_id"), s("provider_id"), &jwt.AccessTokenOptions{ACR: jwt.ACRLevel2, AMR: []string{"pwd", "otp"},
				AuthTime: time.Now().Add(-time.Hour), SessionID: s("sid")})
		require.NoError(t, err)
		path := internal("/api/v1/mfa/admin/users/" + adminUUID + "/reset")
		res := newAgent(t).do(http.MethodPost, path, stale, map[string]any{})
		assert.Equal(t, http.StatusForbidden, res.status, string(res.body))
		res = newAgent(t).do(http.MethodPost, path, op, map[string]any{})
		assert.Equal(t, http.StatusOK, res.status, string(res.body))
	})

	t.Run("case 15: a backup code is single use, hashed at rest, and a refusal tells no count", func(t *testing.T) {
		user, pass := newUser(t, op)
		res := passwordLogin(t, user, pass)
		var first struct {
			AccessToken string `json:"access_token"`
		}
		res.decode(t, &first)
		auth := enrolTOTP(t, first.AccessToken)
		require.NotEmpty(t, auth.backup)

		var stored []string
		require.NoError(t, env.DB.Raw(`SELECT b.code_hash FROM user_mfa_backup_codes b JOIN users u ON u.user_id = b.user_id WHERE u.username = ?`, user).Scan(&stored).Error)
		require.Len(t, stored, len(auth.backup))
		for _, h := range stored {
			assert.NotContains(t, auth.backup, h, "only a hash is stored")
		}

		login := func(code string) response {
			res := passwordLogin(t, user, pass)
			var ch struct {
				MFAChallengeToken string `json:"mfa_challenge_token"`
			}
			res.decode(t, &ch)
			return newAgent(t).do(http.MethodPost, pub("/api/v1/login/mfa/verify?client_id="+url.QueryEscape(identityClientID(t))), "",
				map[string]string{"mfa_challenge_token": ch.MFAChallengeToken, "method": "backup_code", "code": code})
		}
		wrong := login("not-a-backup-code")
		assert.Equal(t, http.StatusUnauthorized, wrong.status, string(wrong.body))
		assert.NotRegexp(t, `\d+ (backup|recovery) codes? (left|remaining)|remaining`, string(wrong.body))

		ok := login(auth.backup[0])
		require.Equal(t, http.StatusOK, ok.status, string(ok.body))
		var tok struct {
			AccessToken string `json:"access_token"`
		}
		ok.decode(t, &tok)
		assert.Equal(t, "2", accessClaims(t, tok.AccessToken)["acr"])
		again := login(auth.backup[0])
		assert.Equal(t, http.StatusUnauthorized, again.status, "a used backup code is spent: %s", again.body)
	})

	// Decided by the login service: with mode "enforced" the policy is applied
	// at sign-in, not by refusing to remove a factor. Removing the last one
	// (fresh step-up required) leaves a factorless account, which signs in at
	// acr=1 only inside the enrolment grace window from account creation and
	// is refused after it.
	t.Run("case 13: enforced MFA is applied at sign-in after the last factor is removed", func(t *testing.T) {
		const sys = `(SELECT tenant_id FROM tenants WHERE is_system)`
		var before string
		require.NoError(t, env.DB.Raw(`SELECT mfa_config::text FROM security_settings WHERE tenant_id = `+sys).Scan(&before).Error)
		user, pass := newUser(t, op)
		res := passwordLogin(t, user, pass)
		var first struct {
			AccessToken string `json:"access_token"`
		}
		res.decode(t, &first)
		enrolTOTP(t, first.AccessToken)

		require.NoError(t, env.DB.Exec(`UPDATE security_settings SET mfa_config = mfa_config || '{"mode": "enforced", "grace_period_days": 30}' WHERE tenant_id = `+sys).Error)
		t.Cleanup(func() {
			_ = env.DB.Exec(`UPDATE security_settings SET mfa_config = ?::jsonb WHERE tenant_id = `+sys, before).Error
			flushSettingsCache(t)
		})
		flushSettingsCache(t)

		res = newAgent(t).do(http.MethodDelete, pub("/api/v1/mfa/totp"), first.AccessToken, nil)
		assert.Equal(t, http.StatusForbidden, res.status, "removing a factor needs a fresh step-up: %s", res.body)
		tok, err := harness.StepUp(first.AccessToken)
		require.NoError(t, err)
		res = newAgent(t).do(http.MethodDelete, pub("/api/v1/mfa/totp"), tok, nil)
		require.Equal(t, http.StatusOK, res.status, string(res.body))

		res = passwordLogin(t, user, pass)
		require.Equal(t, http.StatusOK, res.status, "inside the grace window: %s", res.body)
		var in struct {
			AccessToken string `json:"access_token"`
		}
		res.decode(t, &in)
		assert.Equal(t, "1", accessClaims(t, in.AccessToken)["acr"])

		require.NoError(t, env.DB.Exec(`UPDATE users SET created_at = now() - interval '31 days' WHERE username = ?`, user).Error)
		res = passwordLogin(t, user, pass)
		assert.NotContains(t, string(res.body), "access_token", "after the grace window a factorless account gets no session")
	})
}
