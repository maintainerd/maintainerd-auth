//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// regularTenant creates a regular tenant as root IT and makes a fresh root user
// its owner. It returns the tenant UUID, the tenant's console client and the
// owner's credentials.
func regularTenant(t *testing.T, op, slug string) (tenantUUID, consoleClient, username, password string) {
	t.Helper()
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/tenants", op, map[string]string{
		"name": slug, "display_name": slug, "description": "MTN-003 suspension", "status": shared.StatusPending,
	})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))
	var tn struct {
		UUID string `json:"tenant_id"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &tn))

	username = slug + "-owner"
	userUUID, password := createUser(t, op, username)
	status, body, err = harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/tenants/"+tn.UUID+"/members", op, map[string]string{
		"user_id": userUUID, "role": "owner",
	})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, status, string(body))

	var tenantID int64
	require.NoError(t, env.DB.Raw(`SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, tn.UUID).Scan(&tenantID).Error)
	require.NoError(t, env.DB.Raw(`SELECT identifier FROM clients WHERE tenant_id = ? AND is_system AND name = ?`,
		tenantID, shared.SystemClientNameAuthConsole).Scan(&consoleClient).Error)
	require.NotEmpty(t, consoleClient)
	// The operator's account in the tenant carries no password (MTN-006); the
	// fixture gives it the root account's hash instead of a set-password email.
	require.NoError(t, env.DB.Exec(`UPDATE users SET is_email_verified = true, email_verified_at = now(), force_password_change = false,
		password = (SELECT password FROM users WHERE user_uuid = ?) WHERE tenant_id = ? AND username = ?`,
		userUUID, tenantID, username).Error)
	return tn.UUID, consoleClient, username, password
}

// sessionless re-mints a user's token as a session-less (exchange) credential,
// which the session check skips by design.
func sessionless(t *testing.T, token string) string {
	t.Helper()
	c, err := jwt.ValidateAccessTokenWithContext(t.Context(), token)
	require.NoError(t, err)
	s := func(k string) string { v, _ := c[k].(string); return v }
	out, err := jwt.GenerateAccessTokenWithOptions(s("sub"), s("scope"), config.AppPublicHostname, s("aud"),
		s("client_id"), s("provider_id"), &jwt.AccessTokenOptions{SubjectType: "exchange", AuthTime: time.Now()})
	require.NoError(t, err)
	return out
}

// TestTenantSuspension_LocksOutTheTenantButNotRootIT (MTN-003): a suspended
// regular tenant admits no sign-in, its own console included, and a still-valid
// session-less credential of that tenant loses the management API. Root IT
// still reads and reactivates it from the root console, after which the
// tenant's owner signs in again.
func TestTenantSuspension_LocksOutTheTenantButNotRootIT(t *testing.T) {
	_, op := operator(t)
	slug := fmt.Sprintf("susp%d", time.Now().UnixNano()%1_000_000_000)
	tenantUUID, console, username, password := regularTenant(t, op, slug)

	session, err := env.Login(console, username, password)
	require.NoError(t, err, "the owner signs in to the tenant's own console")
	machine := sessionless(t, session)
	users := func(token string) int {
		status, _, err := harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/users", token, nil)
		require.NoError(t, err)
		return status
	}
	require.Equal(t, http.StatusOK, users(machine), "the session-less credential works while the tenant is active")

	setStatus := func(status string) {
		code, body, err := harness.Do(http.MethodPut, env.Internal.URL+"/api/v1/tenants/"+tenantUUID+"/status", op, map[string]string{"status": status})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, code, string(body))
	}
	setStatus(shared.StatusSuspended)

	_, err = env.Login(console, username, password)
	assert.ErrorContains(t, err, "tenant_unavailable", "the suspended tenant's own console admits no sign-in")
	assert.Equal(t, http.StatusForbidden, users(machine), "a session-less credential of a suspended tenant is refused")

	code, body, err := harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/tenants/"+tenantUUID, op, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, code, "root IT still reads the suspended tenant: %s", body)

	setStatus(shared.StatusActive)
	_, err = env.Login(console, username, password)
	assert.NoError(t, err, "after root IT reactivates it, the owner signs in again")
}
