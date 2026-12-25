//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestSelfService_WorksOnTheRealSchema walks an ordinary user through their own
// account pages on the data plane: account, profiles, MFA, consents, devices,
// sessions, username, password, export and deletion. Each request must answer
// 2xx for rows that exist; the unit tests answer the same calls from mocks.
// Steps that need a delivered code (email, phone) or a security key are left to
// the browser tests.
func TestSelfService_WorksOnTheRealSchema(t *testing.T) {
	admin, op := operator(t)
	api := env.Public.URL + "/api/v1"
	username := fmt.Sprintf("self%d", time.Now().UnixNano()%1_000_000_000)
	userUUID, password := createUser(t, op, username)
	// The account pages take tokens of the first-party apps only.
	var identityClient string
	require.NoError(t, env.DB.Raw(`SELECT identifier FROM clients WHERE tenant_id = ? AND name = 'auth-identity'`, admin.TenantID).Scan(&identityClient).Error)
	serveHostedLoginOnAPISite(t)
	sameTransaction := watchAuditTransactions(t)
	bearer := ""
	signIn := func() {
		t.Helper()
		bearer = hostedLoginToken(t, identityClient, username, password)
	}
	one := func(query string) string {
		t.Helper()
		var v string
		require.NoError(t, env.DB.Raw(query, userUUID).Scan(&v).Error)
		require.NotEmpty(t, v, query)
		return v
	}
	type m = map[string]any
	call := func(method, path string, body any) m {
		t.Helper()
		env.ClearIPRateLimits()
		status, raw, err := harness.Do(method, api+path, bearer, body)
		require.NoError(t, err)
		require.Less(t, status, http.StatusMultipleChoices, "%s %s: %s", method, path, raw)
		if method != http.MethodGet {
			// Signing out ends the session even when a later step fails, so its row follows it.
			ending := method == http.MethodDelete && strings.HasPrefix(path, "/account/sessions") && path != "/account/sessions/others"
			sameTransaction(t, method+" "+path, ending)
		}
		out := m{}
		_ = json.Unmarshal(unwrap(raw), &out)
		return out
	}

	signIn()
	t.Run("reads", func(t *testing.T) {
		for _, path := range []string{"/account", "/account/export", "/account/sessions", "/account/consents", "/account/identities", "/me/devices", "/profiles", "/mfa/status", "/mfa/backup-codes/count", "/oauth/consent/grants"} {
			call(http.MethodGet, path, nil)
		}
	})

	t.Run("profiles", func(t *testing.T) {
		call(http.MethodPost, "/profile", m{"first_name": "Ada", "last_name": "Lovelace"})
		call(http.MethodPut, "/profile", m{"first_name": "Ada", "last_name": "King"})
		assert.Equal(t, "King", call(http.MethodGet, "/profile", nil)["last_name"])
		second := call(http.MethodPost, "/profiles", m{"first_name": "Countess"})["profile_id"].(string)
		call(http.MethodGet, "/profiles/"+second, nil)
		call(http.MethodPut, "/profiles/"+second, m{"first_name": "Countess", "last_name": "Lovelace"})
		call(http.MethodPut, "/profiles/"+second+"/set-default", m{})
		assert.Equal(t, "Countess", call(http.MethodGet, "/profile", nil)["first_name"])
		first := one(`SELECT profile_uuid FROM profiles p JOIN users u USING (user_id) WHERE u.user_uuid = ? AND NOT p.is_default AND p.deleted_at IS NULL`)
		call(http.MethodDelete, "/profiles/"+first, nil)
	})

	t.Run("consents", func(t *testing.T) {
		call(http.MethodPost, "/account/consent", m{"consent_type": "privacy_policy", "policy_version": "1.0"})
		call(http.MethodPost, "/account/consents/withdraw", m{"consent_type": "privacy_policy"})
	})

	t.Run("authenticator app and step-up", func(t *testing.T) {
		secret := call(http.MethodPost, "/mfa/totp/enroll", m{})["secret"].(string)
		code := func(at time.Time) string {
			c, err := totp.GenerateCode(secret, at)
			require.NoError(t, err)
			return c
		}
		// A step is accepted once: enrol with the previous one, step up with this one.
		now := time.Now()
		call(http.MethodPost, "/mfa/totp/verify", m{"code": code(now.Add(-30 * time.Second))})
		challenge := call(http.MethodPost, "/mfa/step-up/challenge", m{})["challenge_token"]
		bearer = call(http.MethodPost, "/mfa/step-up/verify", m{"challenge_token": challenge, "method": "totp", "code": code(now)})["access_token"].(string)
		call(http.MethodPost, "/mfa/backup-codes/regenerate", m{})
		call(http.MethodDelete, "/mfa/totp", m{})
		call(http.MethodPost, "/mfa/reset", m{})
	})

	t.Run("sessions", func(t *testing.T) {
		signIn() // a second session, now the current one
		call(http.MethodDelete, "/account/sessions/others", nil)
		current := bearer
		signIn()
		other := bearer
		bearer = current
		id := one(`SELECT s.user_session_uuid FROM user_sessions s JOIN users u USING (user_id) WHERE u.user_uuid = ? AND s.revoked_at IS NULL ORDER BY s.created_at DESC LIMIT 1`)
		call(http.MethodDelete, "/account/sessions/"+id, nil)
		status, _, err := harness.Do(http.MethodGet, api+"/account", other, nil)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, status, "the ended session is out")
		call(http.MethodDelete, "/account/sessions", nil)
	})

	t.Run("username and password", func(t *testing.T) {
		signIn()
		username += "-b"
		call(http.MethodPut, "/account/username", m{"new_username": username, "current_password": password})
		signIn()
		next := "Quiet-Harbor-7291!"
		call(http.MethodPut, "/account/password", m{"current_password": password, "new_password": next})
		password = next
		signIn()
	})

	t.Run("deletion", func(t *testing.T) {
		call(http.MethodDelete, "/account", m{"current_password": password})
		_, err := env.Login(identityClient, username, password)
		assert.Error(t, err, "an account pending deletion cannot sign in")
	})

	// What the user did is in their tenant's log of security events.
	var events int64
	require.NoError(t, env.DB.Raw(`SELECT count(DISTINCT event_type) FROM auth_events e JOIN users u ON u.user_id = e.actor_user_id WHERE u.user_uuid = ? AND e.tenant_id = ?`, userUUID, admin.TenantID).Scan(&events).Error)
	assert.Greater(t, events, int64(4))
}
