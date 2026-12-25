//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestDocumentedWrites_SettingsMembersAndDelivery is the rest of
// TestDocumentedWrites_WorkOnTheRealSchema: the settings pages, tenant members,
// event types and routes, delivery providers, branding switches and consents.
// Every write answers 2xx and leaves a success row in the tenant's audit log.
func TestDocumentedWrites_SettingsMembersAndDelivery(t *testing.T) {
	admin, op := operator(t)
	api := env.Internal.URL + "/api/v1"
	tag := fmt.Sprintf("s%d", time.Now().UnixNano()%1_000_000_000)
	sameTransaction := watchAuditTransactions(t)
	one := func(query string, args ...any) string {
		t.Helper()
		var v string
		require.NoError(t, env.DB.Raw(query, args...).Scan(&v).Error)
		require.NotEmpty(t, v, query)
		return v
	}
	type m = map[string]any
	write := func(name, method, path string, body any) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			var last int64
			require.NoError(t, env.DB.Raw(`SELECT coalesce(max(management_audit_log_id), 0) FROM management_audit_log`).Scan(&last).Error)
			status, raw, err := harness.Do(method, api+path, op, body)
			require.NoError(t, err)
			require.Less(t, status, http.StatusMultipleChoices, "%s %s: %s", method, path, raw)
			var rows int64
			require.NoError(t, env.DB.Raw(`SELECT count(*) FROM management_audit_log WHERE management_audit_log_id > ? AND outcome = 'success' AND tenant_id = ?`,
				last, admin.TenantID).Scan(&rows).Error)
			assert.Positive(t, rows, "the change is audited in the tenant's log")
			// The security settings' own row is in security_settings_audit, written
			// in the transaction; the log's row is the route's floor row.
			sameTransaction(t, name, strings.HasPrefix(name, "security-settings/"))
		})
	}

	// Each settings page, saved as it was loaded.
	for _, page := range []string{"security-settings/lockout", "security-settings/mfa", "security-settings/password", "security-settings/registration",
		"security-settings/session", "security-settings/threat", "security-settings/token", "tenant-settings/audit", "tenant-settings/maintenance", "tenant-settings/rate-limit"} {
		status, raw, err := harness.Do(http.MethodGet, api+"/"+page, op, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, string(raw))
		write(page, http.MethodPut, "/"+page, json.RawMessage(unwrap(raw)))
	}

	// Members.
	userUUID, _ := createUser(t, op, tag+"-member")
	members := "/tenants/" + one(`SELECT tenant_uuid FROM tenants WHERE tenant_id = ?`, admin.TenantID) + "/members/"
	write("member add", http.MethodPost, members, m{"user_id": userUUID, "role": "member"})
	member := one(`SELECT tm.tenant_member_uuid FROM tenant_members tm JOIN users u ON u.user_id = tm.user_id WHERE u.user_uuid = ? AND tm.deleted_at IS NULL`, userUUID)
	write("member role", http.MethodPatch, members+member+"/role", m{"role": "admin"})
	write("member remove", http.MethodDelete, members+member, nil)

	// Event types and routes.
	eventType := one(`SELECT event_type_uuid FROM event_types ORDER BY event_type_id LIMIT 1`)
	write("event type on", http.MethodPut, "/tenant-event-types/", m{"event_type_id": eventType, "enabled": true})
	write("event route create", http.MethodPost, "/event-routes/", m{"event_type_id": eventType, "enabled": false})
	route := one(`SELECT event_route_uuid FROM event_routes WHERE tenant_id = ? ORDER BY event_route_id DESC LIMIT 1`, admin.TenantID)
	write("event route update", http.MethodPut, "/event-routes/"+route, m{"event_type_id": eventType, "enabled": true})
	write("event route delete", http.MethodDelete, "/event-routes/"+route, nil)

	// Delivery providers, in test mode; the tenant had none, so remove them again.
	t.Cleanup(func() {
		env.DB.Exec(`DELETE FROM email_config WHERE tenant_id = ?`, admin.TenantID)
		env.DB.Exec(`DELETE FROM sms_config WHERE tenant_id = ?`, admin.TenantID)
	})
	write("email config", http.MethodPut, "/email-config/", m{"provider": "smtp", "host": "smtp.example.com", "port": 587, "username": "u", "password": "p",
		"from_address": "no-reply@example.com", "from_name": "Writes", "encryption": "tls", "test_mode": true})
	write("sms config", http.MethodPut, "/sms-config/", m{"provider": "twilio", "account_sid": "AC00000000000000000000000000000000", "auth_token": "t", "from_number": "+14155550100", "test_mode": true})

	// Branding: another one takes over, then the seeded one again.
	seeded := one(`SELECT branding_uuid FROM branding WHERE tenant_id = ? AND is_system ORDER BY branding_id LIMIT 1`, admin.TenantID)
	status, raw, err := harness.Do(http.MethodPost, api+"/branding", op, m{"name": tag, "layout": "centered"})
	require.NoError(t, err)
	require.Less(t, status, http.StatusMultipleChoices, string(raw))
	var created struct {
		ID string `json:"branding_id"`
	}
	require.NoError(t, json.Unmarshal(unwrap(raw), &created))
	write("branding activate", http.MethodPatch, "/branding/"+created.ID+"/activate", m{})
	write("branding seeded again", http.MethodPatch, "/branding/"+seeded+"/activate", m{})
	write("branding restore", http.MethodPatch, "/branding/"+seeded+"/restore", m{})

	// An admin clears a user's second factors.
	write("mfa reset", http.MethodPost, "/mfa/admin/users/"+userUUID+"/reset", m{})
	write("mfa method reset", http.MethodPost, "/mfa/admin/users/"+userUUID+"/reset/totp", m{})

	// A consent the user gave, withdrawn by the admin.
	require.NoError(t, env.DB.Exec(`INSERT INTO user_consents (user_id, tenant_id, consent_type, policy_version, accepted)
		SELECT user_id, tenant_id, 'privacy_policy', '1.0', TRUE FROM users WHERE user_uuid = ?`, userUUID).Error)
	write("consent withdraw", http.MethodPost, "/users/"+userUUID+"/consents/withdraw", m{"consent_type": "privacy_policy"})
}
