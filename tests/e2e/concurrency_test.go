//go:build e2e

package e2e_test

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// raceN runs fn n times at once (released by one barrier) and returns the
// responses.
func raceN(n int, fn func() response) []response {
	start := make(chan struct{})
	out := make([]response, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			out[i] = fn()
		}(i)
	}
	close(start)
	wg.Wait()
	return out
}

func successes(rs []response) int {
	n := 0
	for _, r := range rs {
		if r.status == http.StatusOK {
			n++
		}
	}
	return n
}

// TestConcurrency_SingleUseUnderRace (TST-012 cases 1-4, 8 and 10): the same
// one-time credential presented by many requests at once succeeds exactly
// once, on the real routers and database.
func TestConcurrency_SingleUseUnderRace(t *testing.T) {
	adm, op := admin(t)
	const n = 12

	t.Run("case 1: one authorization code, many redemptions", func(t *testing.T) {
		spa := publicSPA(t, "race-code")
		v := oauth2.GenerateVerifier()
		code := authorizeCode(t, hostedLogin(t, adm), spa.ClientID, "openid offline_access", v)
		rs := raceN(n, func() response { return redeem(t, spa.ClientID, code, v) })
		assert.Equal(t, 1, successes(rs))
		for _, r := range rs {
			if r.status != http.StatusOK {
				assert.Contains(t, string(r.body), "invalid_grant")
			}
		}
	})

	t.Run("cases 2-3: one refresh credential, many refreshes", func(t *testing.T) {
		spa := publicSPA(t, "race-refresh")
		ts := codeTokens(t, hostedLogin(t, adm), spa.ClientID, "openid offline_access")
		rs := raceN(n, func() response { return refreshWith(t, spa.ClientID, ts.RefreshToken, nil) })
		require.Equal(t, 1, successes(rs), "exactly one rotation wins")
		var winner tokenSet
		for _, r := range rs {
			if r.status == http.StatusOK {
				r.decode(t, &winner)
			} else {
				assert.Contains(t, string(r.body), "invalid_grant")
			}
		}
		// Inside the reuse grace window the losers did not revoke the family.
		assert.Equal(t, http.StatusOK, refreshWith(t, spa.ClientID, winner.RefreshToken, nil).status)
	})

	t.Run("case 4: one approved device code, many polls", func(t *testing.T) {
		dev := registerClient(t, op, adm, clientSpec{
			name: "race-tv", clientType: "spa", authMethod: "none",
			grants: []string{"urn:ietf:params:oauth:grant-type:device_code"}, scopes: []string{"openid"},
			redirectURIs: []string{spaRedirect}, domain: "app.rp-example.test",
		})
		res := newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/device_authorization"), "", url.Values{"client_id": {dev.ClientID}, "scope": {"openid"}})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var da struct {
			DeviceCode string `json:"device_code"`
			UserCode   string `json:"user_code"`
		}
		res.decode(t, &da)
		res = hostedLogin(t, adm).do(http.MethodPost, pub("/api/v1/oauth/device"), "", url.Values{"user_code": {da.UserCode}})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		require.NoError(t, env.DB.Exec(`UPDATE oauth_device_codes SET last_poll_at = now() - interval '1 hour' WHERE user_code = ?`, da.UserCode).Error)
		rs := raceN(n, func() response {
			return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
				"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {da.DeviceCode}, "client_id": {dev.ClientID}})
		})
		assert.Equal(t, 1, successes(rs), "a device code is issued once")
	})

	t.Run("case 8: one TOTP step verified by many requests", func(t *testing.T) {
		_, op := admin(t) // the hosted logins above evicted the first operator session (max 5)
		user, pass := newUser(t, op)
		res := passwordLogin(t, user, pass)
		var first struct {
			AccessToken string `json:"access_token"`
		}
		res.decode(t, &first)
		auth := enrolTOTP(t, first.AccessToken)
		const m = 6 // each challenge is a full password login
		challenges := make(chan string, m)
		for i := 0; i < m; i++ {
			res := passwordLogin(t, user, pass)
			var ch struct {
				MFAChallengeToken string `json:"mfa_challenge_token"`
			}
			res.decode(t, &ch)
			challenges <- ch.MFAChallengeToken
		}
		// The current step, generated now: the logins above take a while, and
		// the step enrolment used is older, so this one is fresh.
		auth.t0 = time.Now()
		code := auth.code(t, 0)
		verifyURL := pub("/api/v1/login/mfa/verify?client_id=" + url.QueryEscape(identityClientID(t)))
		rs := raceN(m, func() response {
			return newAgent(t).do(http.MethodPost, verifyURL, "",
				map[string]string{"mfa_challenge_token": <-challenges, "method": "totp", "code": code})
		})
		assert.Equal(t, 1, successes(rs), "a TOTP step is accepted once")
	})

	t.Run("case 10: one magic link and one reset link, many redemptions", func(t *testing.T) {
		identity := identityClientID(t)
		_, op := admin(t)
		user, _ := newUser(t, op)
		magic := plantToken(t, user, shared.TokenTypeMagicLink, time.Now().Add(10*time.Minute))
		assert.Equal(t, 1, successes(raceN(n, func() response { return magicWith(t, identity, magic) })), "magic link")

		reset := plantToken(t, user, shared.TokenTypePasswordReset, time.Now().Add(10*time.Minute))
		assert.Equal(t, 1, successes(raceN(n, func() response { return resetWith(t, identity, reset) })), "reset link")

		require.NoError(t, env.DB.Exec(`UPDATE users SET is_email_verified = false WHERE username = ?`, user).Error)
		otp := plantOTP(t, user, shared.TokenTypeEmailVerification, time.Now().Add(10*time.Minute))
		rs := raceN(n, func() response {
			return newAgent(t).do(http.MethodPost, pub("/api/v1/email-verification/verify?client_id="+url.QueryEscape(identity)), "",
				map[string]string{"email": user + "@e2e.test", "otp": otp})
		})
		var spent bool
		require.NoError(t, env.DB.Raw(`SELECT is_revoked FROM user_tokens WHERE token = ?`, crypto.HashAuthorizationCode(otp)).Scan(&spent).Error)
		assert.True(t, spent, "the verification code is spent")
		assert.GreaterOrEqual(t, successes(rs), 1)
		for _, r := range rs {
			assert.False(t, strings.Contains(string(r.body), "panic"), string(r.body))
		}
	})
}
