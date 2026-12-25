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

// TestDocumentedWrites_WorkOnTheRealSchema walks each management resource
// through its life on the control plane, as the console does: create, change,
// set status, link, unlink, delete. Every step must answer 2xx and leave a
// success row in the management audit log. The steps run in order; a later one
// uses what an earlier one made.
func TestDocumentedWrites_WorkOnTheRealSchema(t *testing.T) {
	admin, op := operator(t)
	api := env.Internal.URL + "/api/v1"
	tag := fmt.Sprintf("w%d", time.Now().UnixNano()%1_000_000_000)
	sameTransaction := watchAuditTransactions(t)
	ids := map[string]string{}
	one := func(query string, args ...any) string {
		t.Helper()
		var v string
		require.NoError(t, env.DB.Raw(query, args...).Scan(&v).Error)
		require.NotEmpty(t, v, query)
		return v
	}
	ids["emailTemplate"] = one(`SELECT email_template_uuid FROM email_templates WHERE tenant_id = ? ORDER BY 1 LIMIT 1`, admin.TenantID)
	ids["smsTemplate"] = one(`SELECT sms_template_uuid FROM sms_templates WHERE tenant_id = ? ORDER BY 1 LIMIT 1`, admin.TenantID)
	// An admin may only grant what they hold, so the grants use a seeded permission.
	ids["held"] = one(`SELECT permission_uuid FROM permissions WHERE tenant_id = ? AND name = 'webhook-endpoint:read'`, admin.TenantID)
	ids["heldApi"] = one(`SELECT a.api_uuid FROM apis a JOIN permissions p USING (api_id) WHERE p.permission_uuid = ?`, ids["held"])
	ids["idp"] = one(`INSERT INTO identity_providers (identity_provider_uuid, tenant_id, name, display_name, provider, provider_type, identifier, status)
		VALUES (gen_random_uuid(), ?, ?, 'Writes', 'google', 'social', ?, 'active') RETURNING identity_provider_uuid`, admin.TenantID, tag, tag)

	type m = map[string]any
	policy := m{"version": "v1", "statement": []m{{"effect": "allow", "action": []string{"user:read"}, "resource": []string{"*"}}}}
	template := func(table, column, key string) string {
		return one(fmt.Sprintf(`SELECT %s FROM %s WHERE %s = ?`, column, table, strings.TrimSuffix(table, "s")+"_uuid"), ids[key])
	}
	for _, s := range []struct {
		name, method, path string
		body               any
		keep, from         string // store the created row's id field `from` as ids[keep]
	}{
		{"service create", http.MethodPost, "/services", m{"name": tag, "display_name": "Writes", "description": "writes", "version": "v1", "status": "active"}, "service", "service_id"},
		{"service update", http.MethodPut, "/services/{service}", m{"name": tag, "display_name": "Writes 2", "description": "writes", "version": "v1", "status": "active"}, "", ""},
		{"service status", http.MethodPut, "/services/{service}/status", m{"status": "maintenance"}, "", ""},
		{"service active", http.MethodPut, "/services/{service}/status", m{"status": "active"}, "", ""},
		{"api create", http.MethodPost, "/apis", m{"name": tag, "display_name": "Writes", "description": "writes", "status": "active", "service_id": "{service}", "identifier": "https://" + tag + ".example.com"}, "api", "api_id"},
		{"api update", http.MethodPut, "/apis/{api}", m{"name": tag, "display_name": "Writes 2", "description": "writes", "status": "active", "service_id": "{service}"}, "", ""},
		{"api status", http.MethodPut, "/apis/{api}/status", m{"status": "active"}, "", ""},
		{"permission create", http.MethodPost, "/permissions", m{"name": tag + ":read", "description": "writes", "status": "active", "api_id": "{api}"}, "permission", "permission_id"},
		{"permission update", http.MethodPut, "/permissions/{permission}", m{"name": tag + ":read", "description": "writes 2", "status": "active"}, "", ""},
		{"permission status", http.MethodPut, "/permissions/{permission}/status", m{"status": "active"}, "", ""},
		{"policy create", http.MethodPost, "/policies", m{"name": tag, "description": "writes", "document": policy, "version": "v1", "status": "active"}, "policy", "policy_id"},
		{"policy update", http.MethodPut, "/policies/{policy}", m{"name": tag, "description": "writes 2", "document": policy, "version": "v2", "status": "active"}, "", ""},
		{"policy status", http.MethodPut, "/policies/{policy}/status", m{"status": "active"}, "", ""},
		{"service policy add", http.MethodPost, "/services/{service}/policies/{policy}", m{}, "", ""},
		{"service policy remove", http.MethodDelete, "/services/{service}/policies/{policy}", nil, "", ""},
		{"role create", http.MethodPost, "/roles", m{"name": tag, "description": "writes", "status": "active"}, "role", "role_id"},
		{"role update", http.MethodPut, "/roles/{role}", m{"name": tag, "description": "writes 2", "status": "active"}, "", ""},
		{"role status", http.MethodPut, "/roles/{role}/status", m{"status": "active"}, "", ""},
		{"role permission add", http.MethodPost, "/roles/{role}/permissions", m{"permissions": []string{"{held}"}}, "", ""},
		{"role permission remove", http.MethodDelete, "/roles/{role}/permissions/{held}", nil, "", ""},
		{"role policy add", http.MethodPost, "/roles/{role}/policies/{policy}", m{}, "", ""},
		{"role policy remove", http.MethodDelete, "/roles/{role}/policies/{policy}", nil, "", ""},
		{"client create", http.MethodPost, "/clients", m{"name": tag, "display_name": "Writes m2m", "client_type": "m2m", "domain": tag + ".example.com", "status": "active", "identity_provider_id": admin.IdentityProvUUID,
			"config": m{"grant_types": []string{"client_credentials"}, "token_endpoint_auth_method": "client_secret_basic", "allowed_scopes": []string{"writes:read"}}}, "client", "client.client_id"},
		{"client status", http.MethodPut, "/clients/{client}/status", m{"status": "active"}, "", ""},
		{"client secret rotate", http.MethodPost, "/clients/{client}/rotate-secret", m{}, "", ""},
		{"client role add", http.MethodPost, "/clients/{client}/roles", m{"role_id": "{role}"}, "", ""},
		{"client role remove", http.MethodDelete, "/clients/{client}/roles/{role}", nil, "", ""},
		{"client api add", http.MethodPost, "/clients/{client}/apis", m{"api_ids": []string{"{heldApi}"}}, "", ""},
		{"client api permission add", http.MethodPost, "/clients/{client}/apis/{heldApi}/permissions", m{"permission_ids": []string{"{held}"}}, "", ""},
		{"client api permission remove", http.MethodDelete, "/clients/{client}/apis/{heldApi}/permissions/{held}", nil, "", ""},
		{"client api remove", http.MethodDelete, "/clients/{client}/apis/{heldApi}", nil, "", ""},
		{"web client create", http.MethodPost, "/clients", m{"name": tag + "-web", "display_name": "Writes web", "client_type": "spa", "domain": tag + "-web.example.com", "status": "active", "identity_provider_id": admin.IdentityProvUUID,
			"config": m{"grant_types": []string{"authorization_code"}, "token_endpoint_auth_method": "none"}}, "web", "client.client_id"},
		{"uri create", http.MethodPost, "/clients/{web}/uris", m{"uri": "https://" + tag + ".example.com/cb", "type": "redirect_uri"}, "", ""},
		{"uri update", http.MethodPut, "/clients/{web}/uris/{uri}", m{"uri": "https://" + tag + ".example.com/cb2", "type": "redirect_uri"}, "", ""},
		{"uris replace", http.MethodPut, "/clients/{web}/uris", m{"redirect_uri": []string{"https://" + tag + ".example.com/cb2"}, "logout_uri": []string{"https://" + tag + ".example.com/out"}}, "", ""},
		{"uri delete", http.MethodDelete, "/clients/{web}/uris/{uri}", nil, "", ""},
		{"connection add", http.MethodPost, "/clients/{web}/identity_providers", m{"identity_provider_id": "{idp}"}, "", ""},
		{"connection update", http.MethodPut, "/clients/{web}/identity_providers/{connection}", m{"enabled": false}, "", ""},
		{"connection remove", http.MethodDelete, "/clients/{web}/identity_providers/{connection}", nil, "", ""},
		{"registration flow create", http.MethodPost, "/registration_flows", m{"name": tag, "description": "writes", "client_id": "{web}"}, "flow", "registration_flow_id"},
		{"registration flow update", http.MethodPut, "/registration_flows/{flow}", m{"name": tag, "description": "writes 2", "client_id": "{web}"}, "", ""},
		{"registration flow status", http.MethodPatch, "/registration_flows/{flow}/status", m{"status": "active"}, "", ""},
		{"registration flow role add", http.MethodPost, "/registration_flows/{flow}/roles/", m{"role_ids": []string{"{role}"}}, "", ""},
		{"registration flow role remove", http.MethodDelete, "/registration_flows/{flow}/roles/{role}", nil, "", ""},
		{"registration flow delete", http.MethodDelete, "/registration_flows/{flow}", nil, "", ""},
		{"webhook create", http.MethodPost, "/webhook-endpoints", m{"url": "https://hooks.example.com/" + tag, "status": "inactive"}, "webhook", "webhook_endpoint_id"},
		{"webhook update", http.MethodPut, "/webhook-endpoints/{webhook}", m{"url": "https://hooks.example.com/" + tag + "/2", "rotate_secret": true, "status": "inactive"}, "", ""},
		{"webhook status", http.MethodPatch, "/webhook-endpoints/{webhook}/status", m{"status": "active"}, "", ""},
		{"webhook delete", http.MethodDelete, "/webhook-endpoints/{webhook}", nil, "", ""},
		{"ip rule create", http.MethodPost, "/ip-restriction-rules", m{"type": "deny", "ip_address": "203.0.113.9", "status": "inactive", "description": tag}, "ipRule", "ip_restriction_rule_id"},
		{"ip rule update", http.MethodPut, "/ip-restriction-rules/{ipRule}", m{"type": "deny", "ip_address": "203.0.113.10", "status": "inactive", "description": tag}, "", ""},
		{"ip rule status", http.MethodPatch, "/ip-restriction-rules/{ipRule}/status", m{"status": "inactive"}, "", ""},
		{"ip rule delete", http.MethodDelete, "/ip-restriction-rules/{ipRule}", nil, "", ""},
		{"email template update", http.MethodPut, "/email_templates/{emailTemplate}", m{"subject": template("email_templates", "subject", "emailTemplate"), "body_html": template("email_templates", "body_html", "emailTemplate")}, "", ""},
		{"email template status", http.MethodPatch, "/email_templates/{emailTemplate}/status", m{"status": "active"}, "", ""},
		{"sms template update", http.MethodPut, "/sms_templates/{smsTemplate}", m{"message": template("sms_templates", "message", "smsTemplate")}, "", ""},
		{"sms template status", http.MethodPatch, "/sms_templates/{smsTemplate}/status", m{"status": "active"}, "", ""},
		{"branding create", http.MethodPost, "/branding", m{"name": tag, "layout": "centered"}, "branding", "branding_id"},
		{"branding update", http.MethodPut, "/branding/{branding}", m{"name": tag, "layout": "centered", "company_name": "Writes"}, "", ""},
		{"branding delete", http.MethodDelete, "/branding/{branding}", nil, "", ""},
		{"identity provider status", http.MethodPut, "/identity_providers/{idp}/status", m{"status": "inactive"}, "", ""},
		{"identity provider delete", http.MethodDelete, "/identity_providers/{idp}", nil, "", ""},
		{"client delete", http.MethodDelete, "/clients/{client}", nil, "", ""},
		{"web client delete", http.MethodDelete, "/clients/{web}", nil, "", ""},
		{"role delete", http.MethodDelete, "/roles/{role}", nil, "", ""},
		{"policy delete", http.MethodDelete, "/policies/{policy}", nil, "", ""},
		{"permission delete", http.MethodDelete, "/permissions/{permission}", nil, "", ""},
		{"api delete", http.MethodDelete, "/apis/{api}", nil, "", ""},
		{"service delete", http.MethodDelete, "/services/{service}", nil, "", ""},
	} {
		t.Run(s.name, func(t *testing.T) {
			if strings.Contains(s.path, "{connection}") {
				ids["connection"] = one(`SELECT client_identity_provider_uuid FROM client_identity_providers cip JOIN clients c USING (client_id)
					JOIN identity_providers i ON i.identity_provider_id = cip.identity_provider_id WHERE c.client_uuid = ? AND i.identity_provider_uuid = ?`, ids["web"], ids["idp"])
			}
			if strings.Contains(s.path, "{uri}") {
				ids["uri"] = one(`SELECT client_uri_uuid FROM client_uris u JOIN clients c USING (client_id) WHERE c.client_uuid = ? AND u.type = 'redirect_uri' ORDER BY u.created_at DESC LIMIT 1`, ids["web"])
			}
			if s.name == "registration flow role add" { // a flow may only hand out a role its author holds
				require.NoError(t, env.DB.Exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) SELECT gen_random_uuid(), u.user_id, r.role_id FROM users u, roles r WHERE u.username = ? AND u.tenant_id = ? AND r.role_uuid = ?`,
					admin.Username, admin.TenantID, ids["role"]).Error)
			}
			fill := func(v string) string {
				for k, id := range ids {
					v = strings.ReplaceAll(v, "{"+k+"}", id)
				}
				return v
			}
			path := fill(s.path)
			require.NotContains(t, path, "{", "an earlier step did not make its row")
			var body any
			if s.body != nil {
				raw, err := json.Marshal(s.body)
				require.NoError(t, err)
				body = json.RawMessage(fill(string(raw)))
			}
			var last int64
			require.NoError(t, env.DB.Raw(`SELECT coalesce(max(management_audit_log_id), 0) FROM management_audit_log`).Scan(&last).Error)

			status, raw, err := harness.Do(s.method, api+path, op, body)
			require.NoError(t, err)
			require.Less(t, status, http.StatusMultipleChoices, "%s %s: %s", s.method, path, raw)

			if s.keep != "" {
				var v any
				require.NoError(t, json.Unmarshal(unwrap(raw), &v))
				for _, k := range strings.Split(s.from, ".") {
					v = v.(map[string]any)[k]
				}
				id, _ := v.(string)
				require.NotEmpty(t, id, "%s in %s", s.from, raw)
				ids[s.keep] = id
			}
			var rows int64
			require.NoError(t, env.DB.Raw(`SELECT count(*) FROM management_audit_log WHERE management_audit_log_id > ? AND outcome = 'success' AND tenant_id = ?`,
				last, admin.TenantID).Scan(&rows).Error)
			assert.Positive(t, rows, "the change is audited in the tenant's log")
			sameTransaction(t, s.name, false)
		})
	}
}

// watchAuditTransactions makes the database note, for each audit row, whether
// its transaction had written anything before it. The returned check fails
// when a row since the last check came in a transaction of its own: a crash
// between the change and that row would lose the row (ARC-002). exempt skips
// the rows of a change that is meant to be recorded after it.
func watchAuditTransactions(t *testing.T) (check func(t *testing.T, what string, exempt bool)) {
	t.Helper()
	for _, q := range []string{
		`CREATE TABLE test_audit_tx (alone boolean NOT NULL)`,
		// A statement trigger runs before the insert's own sequence and heap
		// writes, so an assigned transaction id means an earlier write.
		`CREATE FUNCTION test_audit_tx() RETURNS trigger AS $$ BEGIN
			INSERT INTO test_audit_tx SELECT pg_current_xact_id_if_assigned() IS NULL; RETURN NULL; END $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER test_audit_tx BEFORE INSERT ON management_audit_log FOR EACH STATEMENT EXECUTE FUNCTION test_audit_tx()`,
	} {
		require.NoError(t, env.DB.Exec(q).Error)
	}
	t.Cleanup(func() {
		assert.NoError(t, env.DB.Exec(`DROP TRIGGER test_audit_tx ON management_audit_log`).Error)
		assert.NoError(t, env.DB.Exec(`DROP FUNCTION test_audit_tx()`).Error)
		assert.NoError(t, env.DB.Exec(`DROP TABLE test_audit_tx`).Error)
	})
	return func(t *testing.T, what string, exempt bool) {
		t.Helper()
		var alone int64
		require.NoError(t, env.DB.Raw(`WITH seen AS (DELETE FROM test_audit_tx RETURNING alone) SELECT count(*) FROM seen WHERE alone`).Scan(&alone).Error)
		assert.True(t, exempt || alone == 0, "%s: the audit row is not in the change's transaction", what)
	}
}
