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

// TestUserAdminActions_OnRelatedRows is the rest of the admin's actions on a
// user: identities, sessions, profiles, MFA and erasure. Each answers 2xx for a
// row that exists and leaves one success audit row.
func TestUserAdminActions_OnRelatedRows(t *testing.T) {
	admin, op := operator(t)
	api := env.Internal.URL + "/api/v1"
	name := fmt.Sprintf("related-%d", time.Now().UnixNano())
	userUUID, pass := createUser(t, op, name)
	target := api + "/users/" + userUUID
	one := func(query string, args ...any) string {
		t.Helper()
		var v string
		require.NoError(t, env.DB.Raw(query, args...).Scan(&v).Error)
		require.NotEmpty(t, v, query)
		return v
	}
	var idp string
	require.NoError(t, env.DB.Raw(`INSERT INTO identity_providers (identity_provider_uuid, tenant_id, name, display_name, provider, provider_type, identifier, status)
		VALUES (gen_random_uuid(), ?, ?, 'Related', 'google', 'social', ?, 'active') RETURNING identity_provider_uuid`, admin.TenantID, name, name).Scan(&idp).Error)
	require.NotEmpty(t, idp)
	signIn := func() {
		t.Helper()
		_, err := env.Login(admin.ConsoleClientID, name, pass)
		require.NoError(t, err)
	}
	ofUser := func(table, column string) string {
		return one(fmt.Sprintf(`SELECT x.%s FROM %s x JOIN users u ON u.user_id = x.user_id WHERE u.user_uuid = ? ORDER BY x.created_at DESC LIMIT 1`, column, table), userUUID)
	}

	for _, tc := range []struct {
		action, method string
		before         func()
		url            func() string
		body           any
	}{
		{"profile.admin_create", http.MethodPost, nil, func() string { return target + "/profiles" }, map[string]any{"first_name": "Ada"}},
		{"profile.admin_update", http.MethodPut, nil, func() string { return target + "/profiles/" + ofUser("profiles", "profile_uuid") }, map[string]any{"first_name": "Grace"}},
		{"user.link_identity", http.MethodPost, nil, func() string { return target + "/identities" }, map[string]any{"identity_provider_id": idp, "sub": name}},
		{"user.unlink_identity", http.MethodDelete, nil, func() string {
			return target + "/identities/" + one(`SELECT user_identity_uuid FROM user_identities WHERE sub = ?`, name)
		}, nil},
		{"user.revoke_session", http.MethodDelete, signIn, func() string { return target + "/sessions/" + ofUser("user_sessions", "user_session_uuid") }, nil},
		{"user.revoke_all_sessions", http.MethodDelete, signIn, func() string { return target + "/sessions" }, nil},
		{"mfa.admin_reset", http.MethodPost, nil, func() string { return api + "/mfa/admin/users/" + userUUID + "/reset" }, map[string]any{}},
		{"erasure.request_create", http.MethodPost, nil, func() string { return target + "/erasure-requests" }, map[string]any{"reason": "integration"}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			if tc.before != nil {
				tc.before()
			}
			count := func() (n int64) {
				require.NoError(t, env.DB.Raw(`SELECT count(*) FROM management_audit_log WHERE action = ? AND outcome = 'success'`, tc.action).Scan(&n).Error)
				return n
			}
			had := count()
			status, raw, err := harness.Do(tc.method, tc.url(), op, tc.body)
			require.NoError(t, err)
			require.Less(t, status, http.StatusMultipleChoices, string(raw))
			assert.Equal(t, had+1, count())
		})
	}

	// The security events of the same actions reach their table too.
	for _, like := range []string{"Admin reset MFA for user " + userUUID, "admin unlinked external identity google from user " + userUUID} {
		var n int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM auth_events WHERE tenant_id = ? AND description = ?`, admin.TenantID, like).Scan(&n).Error)
		assert.Equal(t, int64(1), n, like)
	}
}

// IAM-046: an edit that does not name the status keeps the stored one, and does
// not sign the user out.
func TestUserEdit_KeepsTheStatusItDoesNotName(t *testing.T) {
	_, op := operator(t)
	name := fmt.Sprintf("status-keep-%d", time.Now().UnixNano())
	userUUID, _ := createUser(t, op, name)
	target := env.Internal.URL + "/api/v1/users/" + userUUID
	require.NoError(t, env.DB.Exec(`INSERT INTO user_tokens (user_token_uuid, user_id, token_type, token, is_revoked)
		SELECT gen_random_uuid(), user_id, 'user:session', ?, false FROM users WHERE user_uuid = ?`, name, userUUID).Error)
	read := func() (status string, revoked bool) {
		require.NoError(t, env.DB.Raw(`SELECT u.status, ut.is_revoked FROM users u JOIN user_tokens ut USING (user_id)
			WHERE u.user_uuid = ? AND ut.token = ?`, userUUID, name).Row().Scan(&status, &revoked))
		return status, revoked
	}
	edit := func(phone string) {
		code, body, err := harness.Do(http.MethodPut, target, op, map[string]any{"username": name, "phone": phone})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, code, string(body))
	}

	edit("+14155550101")
	status, revoked := read()
	assert.Equal(t, "active", status)
	assert.False(t, revoked, "a phone edit does not end the user's sessions")

	code, body, err := harness.Do(http.MethodPatch, target+"/status", op, map[string]any{"status": "suspended"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code, string(body))
	edit("+14155550102")
	status, _ = read()
	assert.Equal(t, "suspended", status)
}
