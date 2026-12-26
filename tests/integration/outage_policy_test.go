//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// PLT-055: a tenant's security settings that cannot be read are not the shipped
// defaults. "MFA is required" and "sign-up is closed" must hold.
func TestOutage_KeepsTheTenantPolicy(t *testing.T) {
	admin, op := operator(t)
	user, pass := createUser(t, op, fmt.Sprintf("policy-%d", time.Now().UnixNano()))
	username := scalar(t, `SELECT username FROM users WHERE user_uuid = ?`, user)
	client := scalar(t, `SELECT identifier FROM clients WHERE tenant_id = ? AND name = ?`, admin.TenantID, shared.SystemClientNameAuthIdentity)

	session, err := env.Login(admin.ConsoleClientID, username, pass) // acr 1, from before MFA was required
	require.NoError(t, err)

	before := scalar(t, `SELECT mfa_config::text FROM security_settings WHERE tenant_id = ?`, admin.TenantID)
	require.NoError(t, env.DB.Exec(`UPDATE security_settings SET mfa_config = mfa_config || '{"mode":"enforced","grace_period_days":0,"admin_grace_period_days":0}' WHERE tenant_id = ?`, admin.TenantID).Error)
	defer func() {
		require.NoError(t, env.DB.Exec(`UPDATE security_settings SET mfa_config = ?::jsonb WHERE tenant_id = ?`, before, admin.TenantID).Error)
	}()

	// Only the tenant's setting keeps sign-up closed.
	require.NoError(t, env.DB.Exec(`UPDATE clients SET allow_registration = TRUE WHERE identifier = ?`, client).Error)
	defer func() {
		require.NoError(t, env.DB.Exec(`UPDATE clients SET allow_registration = FALSE WHERE identifier = ?`, client).Error)
	}()
	const callback = "https://policy.external.test/cb"
	reg := registerSPA(t, op, admin, callback)
	authorize := func() (int, string) {
		status, body, err := harness.Do(http.MethodGet, env.Public.URL+"/api/v1/oauth/authorize?"+url.Values{
			"response_type": {"code"}, "client_id": {reg.ClientID}, "redirect_uri": {callback}, "scope": {"openid"}, "state": {"s"},
			"code_challenge": {crypto.GeneratePKCEChallenge("policy-verifier-0123456789-abcdefghijklmnopqrstuvwxyz")}, "code_challenge_method": {"S256"},
		}.Encode(), session, nil)
		require.NoError(t, err)
		return status, string(body)
	}

	login := func() (int, string) {
		status, body, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/login?client_id="+url.QueryEscape(client), "", map[string]string{"username": username, "password": pass})
		require.NoError(t, err)
		return status, string(body)
	}
	status, body := login()
	require.Equal(t, http.StatusUnauthorized, status, "MFA is required and the user has no factor: "+body)
	_, body = authorize()
	require.Contains(t, body, "step_up_required")

	withoutTable(t, "security_settings", func() {
		status, body := login()
		assert.GreaterOrEqual(t, status, 500, body)
		assert.NotContains(t, body, "access_token")

		assert.Equal(t, http.StatusOK, userinfoStatus(t, session), "a signed-in user stays signed in")
		_, body = authorize()
		assert.Contains(t, body, "server_error", "an acr 1 session gets no code")
		assert.NotContains(t, body, "code=")

		name := fmt.Sprintf("closed-%d", time.Now().UnixNano())
		status, raw, err := harness.Do(http.MethodPost, env.Public.URL+"/api/v1/register?client_id="+url.QueryEscape(client), "", map[string]string{
			"username": name, "fullname": "Closed Signup", "email": name + "@example.com", "password": "Integration-User-Pass-7!",
		})
		require.NoError(t, err)
		assert.GreaterOrEqual(t, status, 500, string(raw))
	})
}
