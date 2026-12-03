//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-019: erasure keeps every audit row but removes the erased user's
// identifiers and network data from it; other people's data is untouched.
func TestAnonymizeUser_PseudonymisesTheAuditTrail(t *testing.T) {
	a := seedTenant(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		require.NoError(t, env.DB.Exec(sql, args...).Error, sql)
	}
	exec(`UPDATE users SET username = 'erin.v', email = 'Erin@Example.com', phone = '+15550001111' WHERE user_id = ?`, a.user)
	var userUUID string
	require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE user_id = ?`, a.user).Scan(&userUUID).Error)

	// Erin's own sign-in, an admin acting on her, and an unrelated row that
	// merely contains a longer name with hers as a prefix.
	exec(`INSERT INTO auth_events (tenant_id, actor_user_id, ip_address, user_agent, category, event_type, result, description, metadata)
		VALUES (?, ?, '203.0.113.7', 'Firefox', 'AUTHN', 'login', 'success', 'login by erin.v', '{"email":"erin@example.com"}')`, a.tenant, a.user)
	exec(`INSERT INTO auth_events (tenant_id, target_user_id, ip_address, user_agent, category, event_type, result, description)
		VALUES (?, ?, '198.51.100.9', 'AdminBrowser', 'USER', 'password_change', 'success', 'Password set by an administrator: erin.v')`, a.tenant, a.user)
	exec(`INSERT INTO auth_events (tenant_id, ip_address, category, event_type, result, description)
		VALUES (?, '192.0.2.1', 'USER', 'login', 'success', 'login by erin.vance')`, a.tenant)
	exec(`INSERT INTO management_audit_log (tenant_id, action, resource_type, resource_id, resource_uuid, changes, ip_address)
		VALUES (?, 'user.update', 'user', ?, ?::uuid, '{"update":{"phone":"+15550001111"}}', '198.51.100.9')`, a.tenant, userUUID, userUUID)

	require.NoError(t, env.App.UserService.AnonymizeUser(context.Background(), a.user))

	type ev struct {
		IP, UA, Description, Metadata string
	}
	var rows []ev
	require.NoError(t, env.DB.Raw(`SELECT host(ip_address) AS ip, COALESCE(user_agent, '') AS ua, description, metadata::text AS metadata
		FROM auth_events WHERE tenant_id = ? ORDER BY auth_event_id`, a.tenant).Scan(&rows).Error)
	require.Len(t, rows, 3, "every audit row is kept")
	assert.Equal(t, ev{IP: "0.0.0.0", UA: "", Description: "login by [erased]", Metadata: `{"email": "[erased]"}`}, rows[0],
		"her own row loses her network data and identifiers")
	assert.Equal(t, "198.51.100.9", rows[1].IP, "the admin's network data is not hers to erase")
	assert.Equal(t, "Password set by an administrator: [erased]", rows[1].Description)
	assert.Equal(t, "login by erin.vance", rows[2].Description, "another person's row is untouched")

	var changes string
	require.NoError(t, env.DB.Raw(`SELECT changes::text FROM management_audit_log WHERE resource_uuid = ?::uuid`, userUUID).Scan(&changes).Error)
	assert.Equal(t, `{"update": {"phone": "[erased]"}}`, changes)

	// The immutability triggers are back in force after the erasure.
	err := env.DB.Exec(`UPDATE auth_events SET description = 'x' WHERE tenant_id = ?`, a.tenant).Error
	assert.Error(t, err)
}
