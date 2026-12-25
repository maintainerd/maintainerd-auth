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

// TestUserAdminChanges_LandWithOneAuditRow (ARC-002 row 10): every admin action
// on a user takes effect on the real schema and leaves exactly one audit row.
func TestUserAdminChanges_LandWithOneAuditRow(t *testing.T) {
	admin, op := operator(t)
	users := env.Internal.URL + "/api/v1/users"
	name := fmt.Sprintf("audit-tx-%d", time.Now().UnixNano())
	userUUID, _ := createUser(t, op, name)
	target := users + "/" + userUUID
	require.NoError(t, env.DB.Exec(`UPDATE users SET phone = '+14155550199', is_email_verified = false WHERE user_uuid = ?`, userUUID).Error)
	var roleUUID string
	require.NoError(t, env.DB.Raw(`SELECT role_uuid FROM roles r JOIN tenants t ON t.tenant_id = r.tenant_id
		WHERE t.tenant_id = ? AND r.name = 'registered'`, admin.TenantID).Scan(&roleUUID).Error)
	require.NotEmpty(t, roleUUID)

	// Everything the changes below touch on the user.
	state := func() string {
		var s string
		require.NoError(t, env.DB.Raw(`SELECT concat_ws('|', username, status, is_email_verified, is_phone_verified,
			force_password_change, password, deleted_at IS NULL,
			(SELECT count(*) FROM user_roles ur WHERE ur.user_id = u.user_id),
			(SELECT count(*) FROM user_identities ui WHERE ui.user_id = u.user_id))
			FROM users u WHERE user_uuid = ?`, userUUID).Scan(&s).Error)
		require.NotEmpty(t, s)
		return s
	}
	rows := func(action string) int64 {
		var n int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM management_audit_log WHERE action = ? AND outcome = 'success' AND resource_uuid = ?`,
			action, userUUID).Scan(&n).Error)
		return n
	}

	for _, tc := range []struct {
		action, method, url string
		body                map[string]any
	}{
		{"user.update", http.MethodPut, target, map[string]any{"username": name + "-b", "status": "active"}},
		{"user.verify_email", http.MethodPatch, target + "/verify-email", map[string]any{}},
		{"user.verify_phone", http.MethodPatch, target + "/verify-phone", map[string]any{}},
		{"user.force_password_change", http.MethodPut, target + "/force-password-change", map[string]any{"force": true}},
		{"user.set_password", http.MethodPut, target + "/password", map[string]any{"password": "Quiet-Harbor-7291!", "temporary": false}},
		{"user.remove_role", http.MethodDelete, target + "/roles/" + roleUUID, nil},
		{"user.assign_roles", http.MethodPost, target + "/roles", map[string]any{"role_ids": []string{roleUUID}}},
		{"user.set_status", http.MethodPatch, target + "/status", map[string]any{"status": "inactive"}},
		{"user.delete", http.MethodDelete, target, nil},
	} {
		t.Run(tc.action, func(t *testing.T) {
			var body any
			if tc.body != nil {
				body = tc.body
			}
			before, had := state(), rows(tc.action)
			status, raw, err := harness.Do(tc.method, tc.url, op, body)
			require.NoError(t, err)
			require.Less(t, status, http.StatusMultipleChoices, string(raw))
			assert.NotEqual(t, before, state())
			assert.Equal(t, had+1, rows(tc.action))
		})
	}
}
