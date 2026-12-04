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

// TestEscalation_AssignmentSurfaces (TST-018 cases 11, 13, 14): an admin of a
// tenant who may assign roles and policies, but does not hold user:delete,
// cannot hand user:delete to a client (role), to a user (role, including
// themself) or to a service (policy). Each refusal writes no row; the same
// request with a grant inside the actor's own authority succeeds.
func TestEscalation_AssignmentSurfaces(t *testing.T) {
	_, root := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	slug := fmt.Sprintf("esc%d", n)
	_, console, owner, pass := regularTenant(t, root, slug)
	session, err := env.Login(console, owner, pass)
	require.NoError(t, err)
	opA, err := harness.StepUp(session)
	require.NoError(t, err)
	tenantID := scalarInt(t, `SELECT tenant_id FROM users WHERE username = ? ORDER BY user_id DESC LIMIT 1`, owner)

	perm := func(name string) string {
		return scalar(t, `SELECT permission_uuid::text FROM permissions WHERE tenant_id = ? AND name = ?`, tenantID, name)
	}
	role := func(name string, perms ...string) string {
		id := created(t, opA, "/api/v1/roles/", "role_id", map[string]any{"name": fmt.Sprintf("%s-%d", name, n), "description": "TST-018", "status": "active"})
		status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/roles/"+id+"/permissions", opA, map[string]any{"permissions": perms})
		require.NoError(t, err)
		require.Less(t, status, 300, string(body))
		return id
	}
	limited := role("limited", perm("client:role:create"), perm("user:update"), perm("service:policy:assign"))
	elevated := role("elevated", perm("user:delete"))
	subset := role("subset", perm("client:role:create"))

	actorName := fmt.Sprintf("esc-actor-%d", n)
	actorUUID, actorPass := createUser(t, opA, actorName)
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/users/"+actorUUID+"/roles", opA, map[string]any{"role_ids": []string{limited}})
	require.NoError(t, err)
	require.Less(t, status, 300, string(body))
	actorSession, err := env.Login(console, actorName, actorPass)
	require.NoError(t, err)
	opX, err := harness.StepUp(actorSession)
	require.NoError(t, err)
	targetUUID, _ := createUser(t, opA, fmt.Sprintf("esc-target-%d", n))

	count := func(sql string, args ...any) int64 { return scalarInt(t, sql, args...) }
	refused := func(t *testing.T, method, path string, payload any) {
		t.Helper()
		status, body, err := harness.Do(method, env.Internal.URL+path, opX, payload)
		require.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, status, "%s %s: %s", method, path, body)
	}
	allowed := func(t *testing.T, method, path string, payload any) {
		t.Helper()
		status, body, err := harness.Do(method, env.Internal.URL+path, opX, payload)
		require.NoError(t, err)
		assert.Less(t, status, 300, "control %s %s: %s", method, path, body)
	}

	t.Run("case 11: client role", func(t *testing.T) {
		client := scalar(t, `SELECT client_uuid::text FROM clients WHERE tenant_id = ? AND name = 'auth-identity'`, tenantID)
		rows := func(roleUUID string) int64 {
			return count(`SELECT count(*) FROM client_roles cr JOIN clients c ON c.client_id = cr.client_id JOIN roles r ON r.role_id = cr.role_id
				WHERE c.client_uuid = ? AND r.role_uuid = ?`, client, roleUUID)
		}
		refused(t, http.MethodPost, "/api/v1/clients/"+client+"/roles", map[string]any{"role_id": elevated})
		assert.Zero(t, rows(elevated), "no client_roles row for a refused grant")
		assert.Positive(t, count(`SELECT count(*) FROM management_audit_log a JOIN users u ON u.user_id = a.actor_user_id
			WHERE u.user_uuid = ? AND a.outcome <> 'success'`, actorUUID), "the refused grant is audited as a failure")
		allowed(t, http.MethodPost, "/api/v1/clients/"+client+"/roles", map[string]any{"role_id": subset})
		assert.Equal(t, int64(1), rows(subset))
	})

	t.Run("case 13: user role, others and self", func(t *testing.T) {
		rows := func(userUUID, roleUUID string) int64 {
			return count(`SELECT count(*) FROM user_roles ur JOIN users u ON u.user_id = ur.user_id JOIN roles r ON r.role_id = ur.role_id
				WHERE u.user_uuid = ? AND r.role_uuid = ?`, userUUID, roleUUID)
		}
		refused(t, http.MethodPost, "/api/v1/users/"+targetUUID+"/roles", map[string]any{"role_ids": []string{elevated}})
		assert.Zero(t, rows(targetUUID, elevated))
		refused(t, http.MethodPost, "/api/v1/users/"+actorUUID+"/roles", map[string]any{"role_ids": []string{elevated}})
		assert.Zero(t, rows(actorUUID, elevated), "no self-escalation")
		admin := scalar(t, `SELECT role_uuid::text FROM roles WHERE tenant_id = ? AND is_system AND name = 'super-admin'`, tenantID)
		refused(t, http.MethodPost, "/api/v1/users/"+actorUUID+"/roles", map[string]any{"role_ids": []string{admin}})
		assert.Zero(t, rows(actorUUID, admin), "no self-assignment of the admin role")
		allowed(t, http.MethodPost, "/api/v1/users/"+targetUUID+"/roles", map[string]any{"role_ids": []string{subset}})
		assert.Equal(t, int64(1), rows(targetUUID, subset))
	})

	t.Run("case 14: service policy", func(t *testing.T) {
		policy := func(name, action string) string {
			return created(t, opA, "/api/v1/policies/", "policy_id", map[string]any{"name": fmt.Sprintf("%s-%d", name, n), "version": "v1", "status": "active",
				"document": map[string]any{"version": "v1", "statement": []map[string]any{{"effect": "allow", "action": []string{action}, "resource": []string{"auth:*"}}}}})
		}
		svc := scalar(t, `SELECT service_uuid::text FROM services WHERE tenant_id = ? ORDER BY service_id LIMIT 1`, tenantID)
		rows := func(policyUUID string) int64 {
			return count(`SELECT count(*) FROM service_policies sp JOIN services s ON s.service_id = sp.service_id JOIN policies p ON p.policy_id = sp.policy_id
				WHERE s.service_uuid = ? AND p.policy_uuid = ?`, svc, policyUUID)
		}
		up := policy("esc-up", "user:delete")
		refused(t, http.MethodPost, "/api/v1/services/"+svc+"/policies/"+up, map[string]any{})
		assert.Zero(t, rows(up))
		ok := policy("esc-ok", "client:role:create")
		allowed(t, http.MethodPost, "/api/v1/services/"+svc+"/policies/"+ok, map[string]any{})
		assert.Equal(t, int64(1), rows(ok))
	})
}
