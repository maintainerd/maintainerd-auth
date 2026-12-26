//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// PLT-054: while a table cannot be read, a request is a server error, never
// "sign in again" or "it does not exist". The user is still signed in once the
// table is back, and a cookie client keeps its cookies.
func TestOutage_KeepsUsersSignedIn(t *testing.T) {
	admin, op := operator(t)
	user, pass := createUser(t, op, fmt.Sprintf("outage-%d", time.Now().UnixNano()))
	username := scalar(t, `SELECT username FROM users WHERE user_uuid = ?`, user)

	identityClient := scalar(t, `SELECT identifier FROM clients WHERE tenant_id = ? AND name = ?`, admin.TenantID, shared.SystemClientNameAuthIdentity)

	post := func(path string, body any, cookies ...*http.Cookie) (*http.Response, map[string]any) {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req, err := http.NewRequest(http.MethodPost, env.Public.URL+path, bytes.NewReader(raw))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			req.AddCookie(c)
			req.AddCookie(&http.Cookie{Name: "__Host-csrf", Value: "integration"}) // the double-submit pair a browser sends
			req.Header.Set("X-CSRF-Token", "integration")
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		var out struct {
			Data map[string]any `json:"data"`
		}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res, out.Data
	}
	res, tokens := post("/api/v1/login?client_id="+identityClient, map[string]string{"username": username, "password": pass})
	require.Equal(t, http.StatusOK, res.StatusCode)
	access, _ := tokens["access_token"].(string)
	refresh, _ := tokens["refresh_token"].(string)
	require.NotEmpty(t, access)
	require.NotEmpty(t, refresh)
	require.Equal(t, http.StatusOK, userinfoStatus(t, access))

	withoutTable(t, "user_sessions", func() {
		res, _ := post("/api/v1/refresh-token", map[string]any{}, &http.Cookie{Name: "__Secure-refresh_token", Value: refresh})
		assert.GreaterOrEqual(t, res.StatusCode, 500, "the session could not be read")
		assert.Empty(t, res.Cookies(), "the sign-in cookies stay")
		assert.GreaterOrEqual(t, userinfoStatus(t, access), 500)
	})
	withoutTable(t, "client_uris", func() {
		// An admin lookup that fails is not a missing record.
		status, body, err := harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/clients/"+scalar(t, `SELECT client_uuid::text FROM clients WHERE identifier = ?`, identityClient), op, nil)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, status, 500, string(body))
	})

	require.Equal(t, http.StatusOK, userinfoStatus(t, access), "still signed in after the outage")
	res, tokens = post("/api/v1/refresh-token", map[string]any{"refresh_token": refresh})
	require.Equal(t, http.StatusOK, res.StatusCode, "the same refresh token still works")
	assert.NotEmpty(t, tokens["access_token"])
}

// withoutTable runs fn while a table can be neither read nor written.
func withoutTable(t *testing.T, table string, fn func()) {
	t.Helper()
	require.NoError(t, env.DB.Exec(`ALTER TABLE `+table+` RENAME TO `+table+`_outage`).Error)
	defer func() { require.NoError(t, env.DB.Exec(`ALTER TABLE `+table+`_outage RENAME TO `+table).Error) }()
	fn()
}

// OAU-046: revoke and logout do not answer "done" for something that failed.
func TestOutage_RevokeAndLogoutSayTheyFailed(t *testing.T) {
	admin, op := operator(t)
	const callback = "https://outage.external.test/cb"
	reg := registerSPA(t, op, admin, callback)
	tokens := codeFlow(t, reg.ClientID, callback, admin)

	revoke := func() int {
		status, _, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/oauth/revoke", "", url.Values{"token": {tokens.RefreshToken}, "client_id": {reg.ClientID}})
		require.NoError(t, err)
		return status
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	logout := func() *http.Response {
		res, err := noRedirect.Get(env.Public.URL + "/api/v1/oauth/end_session?" + url.Values{"id_token_hint": {tokens.IDToken}, "client_id": {reg.ClientID}}.Encode())
		require.NoError(t, err)
		_ = res.Body.Close()
		return res
	}

	withoutTable(t, "oauth_refresh_tokens", func() {
		assert.GreaterOrEqual(t, revoke(), 500, "the refresh token is still usable")
	})
	withoutTable(t, "user_sessions", func() {
		res := logout()
		assert.Contains(t, res.Header.Get("Location"), "error=server_error")
		assert.Empty(t, res.Cookies(), "the browser is still signed in")
	})

	assert.NotContains(t, logout().Header.Get("Location"), "error=")
	assert.Equal(t, http.StatusOK, revoke())
}
