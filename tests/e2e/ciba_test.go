//go:build e2e

package e2e_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCIBA_SingleIssuance (TST-014 case 13, TST-012 sequential half): a
// confidential client starts a backchannel authentication for a user by
// login_hint; polling is pending until the user approves on their own
// session; the approved request is redeemed exactly once, a denied one never,
// and only by the client that started it.
func TestCIBA_SingleIssuance(t *testing.T) {
	adm, op := admin(t)
	spec := clientSpec{
		name: "e2e-ciba", clientType: "traditional", authMethod: "client_secret_post",
		grants: []string{"urn:openid:params:grant-type:ciba"}, scopes: []string{"openid"},
		redirectURIs: []string{spaRedirect}, domain: "app.rp-example.test",
	}
	rp, other := registerClient(t, op, adm, spec), registerClient(t, op, adm, spec)
	require.NotEmpty(t, rp.Secret)
	user, pass := newUser(t, op)
	a := newAgent(t)

	start := func() string {
		res := a.do(http.MethodPost, pub("/api/v1/oauth/ciba"), "", url.Values{
			"scope": {"openid"}, "login_hint": {user + "@e2e.test"}, "client_id": {rp.ClientID}, "client_secret": {rp.Secret},
		})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var out struct {
			AuthReqID string `json:"auth_req_id"`
		}
		res.decode(t, &out)
		require.NotEmpty(t, out.AuthReqID)
		return out.AuthReqID
	}
	poll := func(c registered, id string) response {
		require.NoError(t, env.DB.Exec(`UPDATE oauth_ciba_requests SET last_poll_at = now() - interval '1 hour'`).Error)
		return a.do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
			"grant_type": {"urn:openid:params:grant-type:ciba"}, "auth_req_id": {id},
			"client_id": {c.ClientID}, "client_secret": {c.Secret},
		})
	}
	b := browserLogin(t, identityClientID(t), user, pass)

	t.Run("approved: pending, then redeemed once by its own client", func(t *testing.T) {
		id := start()
		res := poll(rp, id)
		assert.Equal(t, http.StatusBadRequest, res.status)
		assert.Contains(t, string(res.body), "authorization_pending")

		res = b.do(http.MethodPost, pub("/api/v1/oauth/ciba/approve"), "", url.Values{"auth_req_id": {id}})
		require.Equal(t, http.StatusOK, res.status, string(res.body))

		res = poll(other, id)
		assert.Equal(t, http.StatusBadRequest, res.status, "another client cannot redeem it: %s", res.body)
		assert.NotContains(t, string(res.body), "access_token")

		res = poll(rp, id)
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.Contains(t, string(res.body), "access_token")
		res = poll(rp, id)
		assert.Equal(t, http.StatusBadRequest, res.status, "redeemed once: %s", res.body)
		assert.NotContains(t, string(res.body), "access_token")
	})

	// TST-012 case 5: many polls of one approved request at once (real router
	// and database) issue tokens exactly once.
	t.Run("approved: concurrent polls are redeemed once", func(t *testing.T) {
		id := start()
		res := b.do(http.MethodPost, pub("/api/v1/oauth/ciba/approve"), "", url.Values{"auth_req_id": {id}})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		require.NoError(t, env.DB.Exec(`UPDATE oauth_ciba_requests SET last_poll_at = now() - interval '1 hour'`).Error)

		rs := raceN(10, func() response {
			return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
				"grant_type": {"urn:openid:params:grant-type:ciba"}, "auth_req_id": {id},
				"client_id": {rp.ClientID}, "client_secret": {rp.Secret},
			})
		})
		assert.Equal(t, 1, successes(rs), "an approved CIBA request is issued once")
		issued := 0
		for _, r := range rs {
			if strings.Contains(string(r.body), "access_token") {
				issued++
			} else {
				assert.Less(t, r.status, http.StatusInternalServerError, "a losing poll is a client error, not a crash: %s", r.body)
			}
		}
		assert.Equal(t, 1, issued, "exactly one response carries tokens")
	})

	t.Run("denied: never issued, and cannot be approved afterwards", func(t *testing.T) {
		id := start()
		res := b.do(http.MethodPost, pub("/api/v1/oauth/ciba/deny"), "", url.Values{"auth_req_id": {id}})
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		res = b.do(http.MethodPost, pub("/api/v1/oauth/ciba/approve"), "", url.Values{"auth_req_id": {id}})
		assert.NotEqual(t, http.StatusOK, res.status, "a denied request stays denied: %s", res.body)
		res = poll(rp, id)
		assert.Equal(t, http.StatusBadRequest, res.status, "CIBA Core §11: a token-endpoint error is 400")
		assert.Contains(t, string(res.body), "access_denied")
		assert.NotContains(t, string(res.body), "access_token")
	})

	t.Run("another user cannot approve it", func(t *testing.T) {
		id := start()
		stranger, spass := newUser(t, op)
		res := browserLogin(t, identityClientID(t), stranger, spass).do(http.MethodPost, pub("/api/v1/oauth/ciba/approve"), "", url.Values{"auth_req_id": {id}})
		assert.NotEqual(t, http.StatusOK, res.status, string(res.body))
		res = poll(rp, id)
		assert.Contains(t, string(res.body), "authorization_pending")
	})
}
