//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// operator returns a step-up management token for the bootstrap admin.
func operator(t *testing.T) (*harness.Admin, string) {
	t.Helper()
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	session, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	op, err := harness.StepUp(session)
	require.NoError(t, err)
	return admin, op
}

// createUser makes an active, verified user that can sign in at once, and
// returns its UUID and password.
func createUser(t *testing.T, op, username string) (string, string) {
	t.Helper()
	password := "Integration-User-Pass-7!"
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/users", op, map[string]any{
		"username": username, "email": username + "@integration.test", "password": password, "status": "active",
	})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
	var u struct {
		UUID string `json:"user_id"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &u))
	require.NotEmpty(t, u.UUID, string(body))
	require.NoError(t, env.DB.Exec(`UPDATE users SET is_email_verified = true, email_verified_at = now(), force_password_change = false WHERE user_uuid = ?`, u.UUID).Error)
	return u.UUID, password
}

func userinfoStatus(t *testing.T, token string) int {
	t.Helper()
	status, _, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/userinfo", token, nil)
	require.NoError(t, err)
	return status
}

// TestSessionRevocation_AdminSuspendsUser (TST-017 case 6): suspending a user
// stops their live access token on the next request (the user-context cache in
// real Redis is invalidated, not left to expire), and they cannot sign in.
func TestSessionRevocation_AdminSuspendsUser(t *testing.T) {
	admin, op := operator(t)
	uuid, pass := createUser(t, op, fmt.Sprintf("suspend-me-%d", time.Now().UnixNano()))
	var username string
	require.NoError(t, env.DB.Raw(`SELECT username FROM users WHERE user_uuid = ?`, uuid).Scan(&username).Error)

	token, err := env.Login(admin.ConsoleClientID, username, pass)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, userinfoStatus(t, token), "warm the user-context cache")

	status, body, err := harness.Do(http.MethodPatch, env.Internal.URL+"/api/v1/users/"+uuid+"/status", op, map[string]string{"status": "suspended"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))

	assert.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, userinfoStatus(t, token),
		"a suspended user's live token must stop working on the next request")
	_, err = env.Login(admin.ConsoleClientID, username, pass)
	assert.Error(t, err, "a suspended user cannot sign in")
}

// TestJTIDenylist_TTLMatchesTokenLifetime (TST-017 case 12): revoking an
// access token writes its jti to the real Redis denylist with a TTL that
// covers the token's remaining life and does not outlive it by more than the
// validation leeway; the token is refused while the entry lives.
func TestJTIDenylist_TTLMatchesTokenLifetime(t *testing.T) {
	admin, op := operator(t)
	reg := registerSPA(t, op, admin, "https://jti.external.test/cb")
	tokens := codeFlow(t, reg.ClientID, "https://jti.external.test/cb", admin)

	claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), tokens.AccessToken)
	require.NoError(t, err)
	jti, _ := claims["jti"].(string)
	exp, err := claims.GetExpirationTime()
	require.NoError(t, err)

	status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/revoke", "", url.Values{
		"token": {tokens.AccessToken}, "token_type_hint": {"access_token"}, "client_id": {reg.ClientID},
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))

	ttl, err := env.Redis.TTL(context.Background(), "jti:deny:"+jti).Result()
	require.NoError(t, err)
	remaining := time.Until(exp.Time)
	assert.Greater(t, ttl, remaining-5*time.Second, "the denylist entry must not expire before the token does")
	assert.LessOrEqual(t, ttl, remaining+2*time.Minute, "and must not linger far beyond it")
	assert.Equal(t, http.StatusUnauthorized, userinfoStatus(t, tokens.AccessToken))
}

// codeFlow runs one authorization code + PKCE round for the admin.
func codeFlow(t *testing.T, clientID, redirectURI string, admin *harness.Admin) tokenSet {
	t.Helper()
	user, err := env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	verifier := "code-flow-verifier-0123456789-abcdefghijklmnopqrstuvwxyz"
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURI},
		"scope": {"openid offline_access"}, "state": {"s"}, "nonce": {"n"},
		"code_challenge": {crypto.GeneratePKCEChallenge(verifier)}, "code_challenge_method": {"S256"}}
	status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+q.Encode(), user, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))
	var authz struct {
		RedirectURI      string `json:"redirect_uri"`
		ConsentChallenge string `json:"consent_challenge"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	if authz.ConsentChallenge != "" {
		_, body, err = harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/consent", user,
			map[string]any{"challenge_id": authz.ConsentChallenge, "approved": true})
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(unwrap(body), &authz))
	}
	back, err := url.Parse(authz.RedirectURI)
	require.NoError(t, err)
	return tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")},
		"redirect_uri": {redirectURI}, "client_id": {clientID}, "code_verifier": {verifier}})
}
