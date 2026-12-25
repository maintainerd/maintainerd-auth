//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/maintainerd/maintainerd-auth/docs"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestDocumentedReads_AnswerOnTheRealSchema asks every GET the OpenAPI spec
// lists on the control plane for a row that exists, as the tenant's operator,
// and expects a 2xx. Unit tests answer from mocks, which hand a service rows
// and relations its real query may not load; a read that can only answer 404 or
// 500 passes them (the force-password-change lookup did, ARC-002).
func TestDocumentedReads_AnswerOnTheRealSchema(t *testing.T) {
	admin, op := operator(t)
	api := env.Internal.URL + "/api/v1"
	stamp := fmt.Sprint(time.Now().UnixNano())
	create := func(path string, body map[string]any) {
		t.Helper()
		status, raw, err := harness.Do(http.MethodPost, api+path, op, body)
		require.NoError(t, err)
		require.Less(t, status, http.StatusMultipleChoices, "POST %s: %s", path, raw)
	}
	id := func(query string, args ...any) string {
		t.Helper()
		var v string
		require.NoError(t, env.DB.Raw(query, args...).Scan(&v).Error)
		require.NotEmpty(t, v, query)
		return v
	}

	// What a fresh install does not have.
	user, _ := createUser(t, op, "reads-"+stamp)
	create("/users/"+user+"/profiles", map[string]any{"first_name": "Ada", "last_name": "Lovelace"})
	create("/ip-restriction-rules", map[string]any{"type": "allow", "ip_address": "203.0.113.7", "status": "inactive", "description": "reads"})
	create("/webhook-endpoints", map[string]any{"url": "https://hooks.example.com/" + stamp, "events": []string{"user.created"}, "status": "inactive"})

	// Straight into the table: sending an invite needs a mail provider.
	require.NoError(t, env.DB.Exec(`INSERT INTO invites (invite_uuid, tenant_id, client_id, invited_email, invite_token)
		SELECT gen_random_uuid(), tenant_id, client_id, ?, ? FROM clients WHERE identifier = ?`,
		"reads-invite-"+stamp+"@integration.test", stamp, admin.ConsoleClientID).Error)
	create("/registration_flows", map[string]any{"name": "reads-" + stamp, "description": "reads", "client_id": id(`SELECT client_uuid FROM clients WHERE identifier = ?`, admin.ConsoleClientID)})

	tenant := func(table, column string) string {
		return id(fmt.Sprintf(`SELECT %s FROM %s WHERE tenant_id = ? ORDER BY 1 LIMIT 1`, column, table), admin.TenantID)
	}
	values := map[string]string{
		"tenant_uuid": id(`SELECT tenant_uuid FROM tenants WHERE tenant_id = ?`, admin.TenantID),
		"name":        id(`SELECT name FROM tenants WHERE tenant_id = ?`, admin.TenantID),
		"user_uuid":   user, "role_uuid": tenant("roles", "role_uuid"),
		"client_uuid": tenant("clients", "client_uuid"), "idp_uuid": tenant("identity_providers", "identity_provider_uuid"),
		"webhook_endpoint_uuid":    tenant("webhook_endpoints", "webhook_endpoint_uuid"),
		"ip_restriction_rule_uuid": tenant("ip_restriction_rules", "ip_restriction_rule_uuid"),
		"auth_event_uuid":          tenant("auth_events", "auth_event_uuid"),
		"audit_log_uuid":           tenant("management_audit_log", "management_audit_log_uuid"),
		"permission_uuid":          tenant("permissions", "permission_uuid"),
		"policy_uuid":              tenant("policies", "policy_uuid"),
		"email_template_uuid":      tenant("email_templates", "email_template_uuid"),
		"sms_template_uuid":        tenant("sms_templates", "sms_template_uuid"),
		"service_uuid":             tenant("services", "service_uuid"),
		"api_uuid":                 tenant("apis", "api_uuid"),
		"invite_uuid":              tenant("invites", "invite_uuid"),
		"registration_flow_uuid":   tenant("registration_flows", "registration_flow_uuid"),
		"profile_uuid":             id(`SELECT profile_uuid FROM profiles p JOIN users u USING (user_id) WHERE u.user_uuid = ?`, user),
	}

	// Reads that need more than a row: covered by the test named, or not at all.
	elsewhere := map[string]string{
		"/services/me/policy-bundle":                                         "takes a service token, not an operator's",
		"/oauth/register/{client_id}":                                        "takes a registration access token (TestDynamicClientRegistration_PersistsOnPostgres registers one)",
		"/profile":                                                           "the operator has no profile, which is a 404 by contract",
		"/profiles/{profile_uuid}/picture":                                   "the profile has no picture, which is a 404 by contract",
		"/clients/{client_uuid}/apis/{api_uuid}/permissions":                 "needs the pair linked",
		"/policies/{policy_uuid}/history/{version_number}":                   "needs an edited policy",
		"/event-routes/{event_route_uuid}":                                   "no event route is created here",
		"/workload-identity-federations/{workload_identity_federation_uuid}": "creating one probes its issuer over the network",
	}

	var spec struct {
		Servers []struct{ URL string }    `yaml:"servers"`
		Paths   map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(docs.OpenAPISpec, &spec))
	param := regexp.MustCompile(`\{(\w+)\}`)
	paths := make([]string, 0, len(spec.Paths))
	for p := range spec.Paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		get, ok := spec.Paths[p]["get"].(map[string]any)
		if !ok || get["servers"] != nil || spec.Paths[p]["servers"] != nil || strings.HasPrefix(p, "/admin/") {
			continue // another port, or the cross-tenant twin of a path tested here
		}
		t.Run(p, func(t *testing.T) {
			if why, ok := elsewhere[p]; ok {
				t.Skip(why)
			}
			path := param.ReplaceAllStringFunc(p, func(m string) string {
				v, ok := values[m[1:len(m)-1]]
				if !ok {
					t.Errorf("no row for %s: create one above, or say in elsewhere why not", m)
				}
				return v
			})
			if p == "/auth-events/count" {
				path += "?event_type=login_success"
			}
			status, raw, err := harness.Do(http.MethodGet, api+path, op, nil)
			require.NoError(t, err)
			assert.Less(t, status, http.StatusMultipleChoices, "%s", raw)
		})
	}
}
