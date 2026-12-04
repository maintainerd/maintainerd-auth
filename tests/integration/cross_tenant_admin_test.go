//go:build integration

package integration_test

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// tenantOwnerToken returns a step-up token of a fresh regular tenant's owner,
// with the tenant's UUID and id.
func tenantOwnerToken(t *testing.T, op, slug string) (tenantUUID string, tenantID int64, token string) {
	t.Helper()
	tenantUUID, console, user, pass := regularTenant(t, op, slug)
	session, err := env.Login(console, user, pass)
	require.NoError(t, err)
	token, err = harness.StepUp(session)
	require.NoError(t, err)
	require.NoError(t, env.DB.Raw(`SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, tenantUUID).Scan(&tenantID).Error)
	return tenantUUID, tenantID, token
}

// TestRootIT_AdministersAnotherTenant (MTN-004 remainder): root IT reads and
// changes another tenant's users through /admin/tenants/{tenant_uuid}/…, the
// write lands in that tenant and is audited there and in the root; a regular
// tenant's owner is refused on the same routes.
func TestRootIT_AdministersAnotherTenant(t *testing.T) {
	admin, op := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	tenantB, tenantBID, _ := tenantOwnerToken(t, op, fmt.Sprintf("xadb%d", n))
	_, _, tokenA := tenantOwnerToken(t, op, fmt.Sprintf("xada%d", n))
	base := env.Internal.URL + "/api/v1/admin/tenants/" + tenantB

	code, body, err := harness.Do(http.MethodGet, base+"/users", op, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code, string(body))
	assert.Contains(t, string(body), fmt.Sprintf("xadb%d-owner", n), "root IT lists B's users")

	name := fmt.Sprintf("xadnew%d", n)
	code, body, err = harness.Do(http.MethodPost, base+"/users", op, map[string]any{
		"username": name, "email": name + "@integration.test", "password": "Integration-User-Pass-7!", "status": "active",
	})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, code, string(body))
	var inB int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM users WHERE tenant_id = ? AND username = ?`, tenantBID, name).Scan(&inB).Error)
	assert.Equal(t, int64(1), inB, "the user is created in tenant B")
	var rows []struct{ TenantID, ActorTenantID int64 }
	require.NoError(t, env.DB.Raw(`SELECT tenant_id, actor_tenant_id FROM management_audit_log
		WHERE actor_tenant_id = ? AND resource_type = 'user' AND changes::text LIKE ?`, admin.TenantID, "%"+name+"%").Scan(&rows).Error)
	tenants := map[int64]bool{}
	for _, r := range rows {
		tenants[r.TenantID] = true
	}
	assert.True(t, tenants[tenantBID] && tenants[admin.TenantID], "audited in B and in the root: %+v", rows)

	code, body, err = harness.Do(http.MethodGet, base+"/users", tokenA, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, code, "a regular tenant's owner: %s", body)
}

// routeFixtures names, for every path parameter of the internal router, the
// value the walk sends: tenant B's real row where B has one, else a value no
// row has. A route with a parameter missing here fails the walk.
func routeFixtures(t *testing.T, tenantB string, tenantBID int64) map[string]string {
	t.Helper()
	one := func(table, col string) string {
		var v string
		_ = env.DB.Raw(`SELECT `+col+`::text FROM `+table+` WHERE tenant_id = ? LIMIT 1`, tenantBID).Scan(&v).Error
		if v == "" {
			return uuid.NewString()
		}
		return v
	}
	return map[string]string{
		"tenant_uuid":                       tenantB,
		"user_uuid":                         one("users", "user_uuid"),
		"client_uuid":                       one("clients", "client_uuid"),
		"role_uuid":                         one("roles", "role_uuid"),
		"policy_uuid":                       one("policies", "policy_uuid"),
		"api_uuid":                          one("apis", "api_uuid"),
		"service_uuid":                      one("services", "service_uuid"),
		"permission_uuid":                   one("permissions", "permission_uuid"),
		"webhook_endpoint_uuid":             one("webhook_endpoints", "webhook_endpoint_uuid"),
		"registration_flow_uuid":            one("registration_flows", "registration_flow_uuid"),
		"ip_restriction_rule_uuid":          one("ip_restriction_rules", "ip_restriction_rule_uuid"),
		"identity_provider_uuid":            one("identity_providers", "identity_provider_uuid"),
		"client_uri_uuid":                   one("client_uris", "client_uri_uuid"),
		"branding_uuid":                     one("brandings", "branding_uuid"),
		"email_template_uuid":               one("email_templates", "email_template_uuid"),
		"sms_template_uuid":                 one("sms_templates", "sms_template_uuid"),
		"invite_uuid":                       one("invites", "invite_uuid"),
		"tenant_member_uuid":                one("tenant_members", "tenant_member_uuid"),
		"profile_uuid":                      uuid.NewString(),
		"client_identity_provider_uuid":     uuid.NewString(),
		"workload_identity_federation_uuid": uuid.NewString(),
		"event_route_uuid":                  uuid.NewString(),
		"device_uuid":                       uuid.NewString(),
		"session_uuid":                      uuid.NewString(),
		"identity_uuid":                     uuid.NewString(),
		"auth_event_uuid":                   uuid.NewString(),
		"audit_log_uuid":                    uuid.NewString(),
		"version_number":                    "1",
		"kid":                               "unknown-kid",
		"name":                              "unknown-name",
		"method":                            "totp",
		"client_id":                         "unknown-client",
	}
}

// tenantFingerprint summarises tenant B's management rows, so a walk that
// changes any of them is caught.
func tenantFingerprint(t *testing.T, tenantID int64) string {
	t.Helper()
	var parts []string
	for _, table := range []string{"tenants", "users", "clients", "roles", "permissions", "policies", "apis", "services", "tenant_members", "identity_providers", "invites", "webhook_endpoints"} {
		var v string
		require.NoError(t, env.DB.Raw(`SELECT count(*)::text || ':' || COALESCE(max(updated_at)::text, '') FROM `+table+` WHERE tenant_id = ?`, tenantID).Scan(&v).Error, table)
		parts = append(parts, table+"="+v)
	}
	return strings.Join(parts, " ")
}

var routeParam = regexp.MustCompile(`\{([a-z_]+)\}`)

// TestTenantIsolation_EveryManagementRouteWalk (MTN-005 remainder): every
// internal route that names a record (from the route/authz golden, which a new
// route must be added to) is called with tenant A's step-up owner token and
// tenant B's identifiers. None may answer 2xx, and none of B's rows changes.
// Collection routes without a parameter are scoped by the caller's own tenant.
func TestTenantIsolation_EveryManagementRouteWalk(t *testing.T) {
	_, op := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	tenantB, tenantBID, _ := tenantOwnerToken(t, op, fmt.Sprintf("walkb%d", n))
	_, _, tokenA := tenantOwnerToken(t, op, fmt.Sprintf("walka%d", n))
	fixtures := routeFixtures(t, tenantB, tenantBID)
	// Control: A's token works on A's own data, so the refusals below are the
	// tenant boundary and not a dead credential.
	code, body, err := harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/users", tokenA, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code, string(body))

	f, err := os.Open("../../internal/server/testdata/route_authz.golden")
	require.NoError(t, err)
	defer f.Close()
	before := tenantFingerprint(t, tenantBID)
	walked := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 || fields[0] != "internal" || !strings.Contains(fields[2], "{") {
			continue
		}
		method, path := fields[1], fields[2]
		var missing []string
		url := routeParam.ReplaceAllStringFunc(path, func(p string) string {
			v, ok := fixtures[strings.Trim(p, "{}")]
			if !ok {
				missing = append(missing, p)
			}
			return v
		})
		if len(missing) > 0 {
			t.Errorf("%s %s: no fixture for %v; add one to routeFixtures", method, path, missing)
			continue
		}
		var body any
		if method != http.MethodGet && method != http.MethodDelete {
			body = map[string]any{}
		}
		code, resp, err := harness.Do(method, env.Internal.URL+url, tokenA, body)
		require.NoError(t, err)
		walked++
		if code >= 200 && code < 300 {
			t.Errorf("%s %s: tenant A got %d with tenant B's ids: %.200s", method, path, code, resp)
		}
	}
	require.NoError(t, sc.Err())
	assert.Greater(t, walked, 200, "the walk read the route table")
	assert.Equal(t, before, tenantFingerprint(t, tenantBID), "a call through tenant A changed tenant B")
}
