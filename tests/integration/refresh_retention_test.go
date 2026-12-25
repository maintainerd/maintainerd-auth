//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// issueOfflineTokens runs authorize + code redemption for client and returns
// the first token set, whose refresh token starts a new family.
func issueOfflineTokens(t *testing.T, session string, client registeredClient, redirectURI string) tokenSet {
	t.Helper()
	verifier := "retention-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
	q := url.Values{
		"response_type": {"code"}, "client_id": {client.ClientID}, "redirect_uri": {redirectURI},
		"scope": {"openid offline_access"}, "state": {"st"}, "nonce": {"n"},
		"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"},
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
	return tokenRequest(t, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"client_id": {client.ClientID}, "code_verifier": {verifier},
	})
}

func refreshWith(t *testing.T, client registeredClient, refreshToken string) (int, string) {
	t.Helper()
	env.ClearIPRateLimits()
	status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/token", "", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {client.ClientID},
	})
	require.NoError(t, err)
	return status, string(body)
}

// ageRevocation backdates when the refresh token was revoked, as time would.
func ageRevocation(t *testing.T, refreshToken string, age time.Duration) {
	t.Helper()
	res := env.DB.Exec(`UPDATE oauth_refresh_tokens SET revoked_at = ? WHERE token_hash = ? AND is_revoked`,
		time.Now().Add(-age), crypto.HashRefreshToken(refreshToken))
	require.NoError(t, res.Error)
	require.EqualValues(t, 1, res.RowsAffected)
}

func refreshRowCount(t *testing.T, refreshToken string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM oauth_refresh_tokens WHERE token_hash = ?`,
		crypto.HashRefreshToken(refreshToken)).Scan(&n).Error)
	return n
}

func runRefreshPurge(t *testing.T) {
	t.Helper()
	for _, p := range oauth.ExpiredRowPurges(env.DB, 0) {
		if p.Table == "oauth_refresh_tokens" {
			_, err := p.Purge(context.Background(), time.Now())
			require.NoError(t, err)
			return
		}
	}
	t.Fatal("no oauth_refresh_tokens purge")
}

// TestRefreshRetention_ReplayWindowAndPurge (DAT-022): inside the reuse window a
// replayed rotated-out token still revokes its family; once the purge has
// removed the row, a replay is invalid_grant and the live token keeps working.
func TestRefreshRetention_ReplayWindowAndPurge(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	operator, err := harness.StepUp(session)
	require.NoError(t, err)
	const redirectURI = "https://retention.external.test/callback"
	client := registerSPA(t, operator, admin, redirectURI)

	// Family A: rotate once, replay the old token inside the window.
	a0 := issueOfflineTokens(t, session, client, redirectURI)
	status, body := refreshWith(t, client, a0.RefreshToken)
	require.Equal(t, http.StatusOK, status, body)
	var a1 tokenSet
	require.NoError(t, json.Unmarshal([]byte(body), &a1))
	ageRevocation(t, a0.RefreshToken, time.Minute) // past the 10s grace interval
	runRefreshPurge(t)
	assert.EqualValues(t, 1, refreshRowCount(t, a0.RefreshToken), "a minute-old revoked row is inside the window")
	status, body = refreshWith(t, client, a0.RefreshToken)
	assert.Equal(t, http.StatusBadRequest, status, body)
	assert.Contains(t, body, "invalid_grant")
	status, _ = refreshWith(t, client, a1.RefreshToken)
	assert.Equal(t, http.StatusBadRequest, status, "the replay revoked the family")

	// Family B: rotate twice, age the first token past the window, purge.
	b0 := issueOfflineTokens(t, session, client, redirectURI)
	status, body = refreshWith(t, client, b0.RefreshToken)
	require.Equal(t, http.StatusOK, status, body)
	var b1 tokenSet
	require.NoError(t, json.Unmarshal([]byte(body), &b1))
	status, body = refreshWith(t, client, b1.RefreshToken)
	require.Equal(t, http.StatusOK, status, body)
	var b2 tokenSet
	require.NoError(t, json.Unmarshal([]byte(body), &b2))
	ageRevocation(t, b0.RefreshToken, 25*time.Hour)
	runRefreshPurge(t)
	assert.Zero(t, refreshRowCount(t, b0.RefreshToken), "row past the window is purged")
	assert.EqualValues(t, 1, refreshRowCount(t, b1.RefreshToken), "recently rotated row stays")
	assert.EqualValues(t, 1, refreshRowCount(t, b2.RefreshToken), "live row stays")
	status, body = refreshWith(t, client, b0.RefreshToken)
	assert.Equal(t, http.StatusBadRequest, status, body)
	assert.Contains(t, body, "invalid_grant")
	status, body = refreshWith(t, client, b2.RefreshToken)
	assert.Equal(t, http.StatusOK, status, "a replay after the purge does not revoke the family: "+body)
}

// TestRefreshRetention_RowsStayBoundedOverRotations (DAT-022): a session that
// refreshes for weeks holds its live token and the rotations of the reuse window,
// not one row for every rotation it ever made.
func TestRefreshRetention_RowsStayBoundedOverRotations(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	operator, err := harness.StepUp(session)
	require.NoError(t, err)
	const redirectURI = "https://bounded.external.test/callback"
	client := registerSPA(t, operator, admin, redirectURI)
	token := issueOfflineTokens(t, session, client, redirectURI).RefreshToken

	const days, rotationsPerDay = 4, 3
	for day := 0; day < days; day++ {
		for range rotationsPerDay {
			status, body := refreshWith(t, client, token)
			require.Equal(t, http.StatusOK, status, body)
			var next tokenSet
			require.NoError(t, json.Unmarshal([]byte(body), &next))
			token = next.RefreshToken
		}
		var held int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM oauth_refresh_tokens WHERE family_id =
			(SELECT family_id FROM oauth_refresh_tokens WHERE token_hash = ?)`, crypto.HashRefreshToken(token)).Scan(&held).Error)
		assert.EqualValues(t, rotationsPerDay+1, held, "day %d: one day of rotations and the live token", day)

		// A day passes, then the daily purge runs.
		require.NoError(t, env.DB.Exec(`UPDATE oauth_refresh_tokens SET revoked_at = revoked_at - interval '25 hours'
			WHERE is_revoked AND client_id = (SELECT client_id FROM clients WHERE identifier = ?)`, client.ClientID).Error)
		runRefreshPurge(t)
	}
}
