//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestRefreshGrant_CompletesOnAOneConnectionPool is the OAU-041 regression:
// the refresh grant opened its transaction and then read the user, identity,
// audience, permissions and session through the outer ctx, which asks the pool
// for a second connection while the transaction holds the first. On a pool of
// one that wait never ends; on the production pool of 25, 25 concurrent
// refreshes wedged the server the same way (TST-030). With every read on the
// transaction's handle the grant needs exactly one connection.
func TestRefreshGrant_CompletesOnAOneConnectionPool(t *testing.T) {
	const redirectURI = "https://pool.external.test/callback"
	clientID, refreshToken := refreshableTokens(t, redirectURI)

	sqlDB, err := env.DB.DB()
	require.NoError(t, err)
	stats := sqlDB.Stats()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.SetMaxOpenConns(stats.MaxOpenConnections) })

	env.ClearIPRateLimits()
	type result struct {
		status int
		body   []byte
		err    error
	}
	done := make(chan result, 1)
	go func() {
		status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {refreshToken},
			"client_id":     {clientID},
		})
		done <- result{status, body, err}
	}()
	select {
	case r := <-done:
		require.NoError(t, r.err)
		require.Equal(t, http.StatusOK, r.status, string(r.body))
		var ts tokenSet
		require.NoError(t, json.Unmarshal(r.body, &ts))
		require.NotEmpty(t, ts.AccessToken)
		require.NotEqual(t, refreshToken, ts.RefreshToken, "refresh rotates")
	case <-time.After(15 * time.Second):
		// Free the pool so the wedged request and the rest of the suite can finish.
		sqlDB.SetMaxOpenConns(stats.MaxOpenConnections)
		t.Fatal("the refresh grant needs a second pool connection inside its transaction (OAU-041)")
	}
}

// refreshableTokens registers a public SPA, runs the code flow with PKCE and
// offline_access, and returns the client id and the refresh token.
func refreshableTokens(t *testing.T, redirectURI string) (string, string) {
	t.Helper()
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	operator, err := harness.StepUp(session)
	require.NoError(t, err)
	reg := registerSPA(t, operator, admin, redirectURI)

	verifier := "integration-verifier-pool-0123456789-abcdefghijklmnopqrstuvwxyz"
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {reg.ClientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {"openid profile email offline_access"},
		"state":                 {"st-pool"},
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
	code := back.Query().Get("code")
	require.NotEmpty(t, code, authz.RedirectURI)

	tokens := tokenRequest(t, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {reg.ClientID},
		"code_verifier": {verifier},
	})
	require.NotEmpty(t, tokens.RefreshToken, "offline_access was granted")
	return reg.ClientID, tokens.RefreshToken
}
