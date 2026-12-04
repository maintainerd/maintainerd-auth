//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestPAR_RequestURIIsSingleUse (TST-012 case 6): a pushed request_uri starts
// exactly one authorization. Used twice it is refused; ten concurrent uses let
// exactly one through and refuse the rest as a client error (never a 500);
// past its expiry it is refused.
func TestPAR_RequestURIIsSingleUse(t *testing.T) {
	admin, op := operator(t)
	const redirect = "https://par.external.test/cb"
	reg := registerSPA(t, op, admin, redirect)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)

	push := func() string {
		t.Helper()
		status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/par", "", url.Values{
			"response_type": {"code"}, "client_id": {reg.ClientID}, "redirect_uri": {redirect}, "scope": {"openid"},
			"state": {"s"}, "nonce": {"n"}, "code_challenge_method": {"S256"},
			"code_challenge": {crypto.GeneratePKCEChallenge("par-verifier-0123456789-abcdefghijklmnopqrstuvwxyz")},
		})
		require.NoError(t, err)
		require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
		var out struct {
			RequestURI string `json:"request_uri"`
		}
		require.NoError(t, json.Unmarshal(unwrap(body), &out))
		require.NotEmpty(t, out.RequestURI, string(body))
		return out.RequestURI
	}
	authorize := func(requestURI string) (int, string) {
		q := url.Values{"client_id": {reg.ClientID}, "request_uri": {requestURI}}
		status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), session, nil)
		require.NoError(t, err)
		return status, string(body)
	}
	started := func(status int, body string) bool {
		return status == http.StatusOK && (strings.Contains(body, "code=") || strings.Contains(body, "consent_challenge"))
	}

	t.Run("used twice", func(t *testing.T) {
		uri := push()
		status, body := authorize(uri)
		require.True(t, started(status, body), "first use starts the authorization: %d %s", status, body)
		status, body = authorize(uri)
		assert.False(t, started(status, body), "a replayed request_uri must not: %d %s", status, body)
		assert.Contains(t, body, "invalid_request")
	})

	t.Run("raced", func(t *testing.T) {
		uri := push()
		const n = 10
		var mu sync.Mutex
		var wins int
		var losers []int
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				status, body := authorize(uri)
				mu.Lock()
				defer mu.Unlock()
				if started(status, body) {
					wins++
				} else {
					losers = append(losers, status)
					assert.NotContains(t, body, "server_error", "a lost race is the client's replay, not a server error")
				}
			}()
		}
		close(start)
		wg.Wait()
		assert.Equal(t, 1, wins, "exactly one concurrent use starts an authorization")
		for _, s := range losers {
			assert.Less(t, s, http.StatusInternalServerError, "a lost race is the client's replay, not a server error")
		}
	})

	t.Run("expired", func(t *testing.T) {
		uri := push()
		token := strings.TrimPrefix(uri, "urn:ietf:params:oauth:request-uri:")
		require.NotEqual(t, uri, token)
		res := env.DB.Exec(`UPDATE oauth_par_requests SET expires_at = now() - interval '1 minute' WHERE request_uri_hash = ?`, crypto.HashAuthorizationCode(token))
		require.NoError(t, res.Error)
		require.Equal(t, int64(1), res.RowsAffected)
		status, body := authorize(uri)
		assert.False(t, started(status, body), "an expired request_uri must not start an authorization: %d %s", status, body)
		assert.Contains(t, body, "invalid_request")
	})
}
