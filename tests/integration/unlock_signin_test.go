//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestAdminUnlock_LockedUserSignsInAtOnce (AUN-026): after the failed sign-ins
// lock an account, an admin's unlock lets the right password in straight away,
// typed as the username and as the email. The unlock used to clear the
// username and email rows only, while the sign-in locks on the account key and
// on the limiter's lock for what was typed.
func TestAdminUnlock_LockedUserSignsInAtOnce(t *testing.T) {
	admin, op := operator(t)
	userUUID, pass := createUser(t, op, fmt.Sprintf("unlock-me-%d", time.Now().UnixNano()))
	var username, email string
	require.NoError(t, env.DB.Raw(`SELECT username FROM users WHERE user_uuid = ?`, userUUID).Scan(&username).Error)
	require.NoError(t, env.DB.Raw(`SELECT email FROM users WHERE user_uuid = ?`, userUUID).Scan(&email).Error)

	for range 8 {
		_, _ = env.Login(admin.ConsoleClientID, username, "wrong-"+pass)
		_, _ = env.Login(admin.ConsoleClientID, email, "wrong-"+pass)
	}
	for _, typed := range []string{username, email} {
		_, err := env.Login(admin.ConsoleClientID, typed, pass)
		require.Error(t, err, "the account is locked out when typed as %q", typed)
		assert.Contains(t, err.Error(), "account_locked", "AUN-025: one lockout answer from both stores")
	}

	// The dashboard counts these events; every one used to be lost (AUN-026).
	var locks int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM auth_events WHERE event_type = 'authn_login_lock' AND tenant_id = ? AND description LIKE ?`,
		admin.TenantID, "%"+username+"%").Scan(&locks).Error)
	assert.Positive(t, locks, "the lockout is recorded")
	assert.LessOrEqual(t, locks, int64(2), "once per lock (the username's and the email's), not once per blocked attempt")

	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/users/"+userUUID+"/unlock", op, map[string]any{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, string(body))

	for _, typed := range []string{username, email} {
		_, err := env.Login(admin.ConsoleClientID, typed, pass)
		assert.NoError(t, err, "the right password signs in right after the unlock, typed as %q", typed)
	}
}
