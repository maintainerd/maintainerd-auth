//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestEscalation_GRPCServicePolicy (TST-018 case 14, gRPC half): over the real
// gRPC surface, AssignServicePolicy holds a delegating HUMAN to the same
// containment rule as REST: a user who may assign policies but does not hold
// user:delete cannot attach a policy allowing it (PermissionDenied, no row),
// and can attach one inside their authority. A bare service principal is not
// a human and is judged by the PDP alone, so its attach goes through: pinned
// as the documented design (core's steward wires catalog policies this way).
func TestEscalation_GRPCServicePolicy(t *testing.T) {
	_, root := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	slug := fmt.Sprintf("escg%d", n)
	tenantUUID, console, owner, pass := regularTenant(t, root, slug)
	session, err := env.Login(console, owner, pass)
	require.NoError(t, err)
	opA, err := harness.StepUp(session)
	require.NoError(t, err)
	tenantID := scalarInt(t, `SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, tenantUUID)

	perm := func(name string) string {
		return scalar(t, `SELECT permission_uuid::text FROM permissions WHERE tenant_id = ? AND name = ?`, tenantID, name)
	}
	limited := created(t, opA, "/api/v1/roles/", "role_id", map[string]any{"name": fmt.Sprintf("gl-%d", n), "description": "TST-018", "status": "active"})
	code, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/roles/"+limited+"/permissions", opA,
		map[string]any{"permissions": []string{perm("service:policy:assign"), perm("client:role:create")}})
	require.NoError(t, err)
	require.Less(t, code, 300, string(body))
	actorUUID, _ := createUser(t, opA, fmt.Sprintf("escg-actor-%d", n))
	code, body, err = harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/users/"+actorUUID+"/roles", opA, map[string]any{"role_ids": []string{limited}})
	require.NoError(t, err)
	require.Less(t, code, 300, string(body))

	principal := newServicePrincipal(t, opA, tenantID, tenantUUID, slug)
	conn := grpcConn(t)
	services := authv1.NewServiceServiceClient(conn)
	target := scalar(t, `SELECT service_uuid::text FROM services WHERE tenant_id = ? ORDER BY service_id LIMIT 1`, tenantID)
	policy := func(name, action string) string {
		return created(t, opA, "/api/v1/policies/", "policy_id", map[string]any{"name": fmt.Sprintf("%s-%d", name, n), "version": "v1", "status": "active",
			"document": map[string]any{"version": "v1", "statement": []map[string]any{{"effect": "allow", "action": []string{action}, "resource": []string{"auth:*"}}}}})
	}
	rows := func(policyUUID string) int64 {
		return scalarInt(t, `SELECT count(*) FROM service_policies sp JOIN services s ON s.service_id = sp.service_id JOIN policies p ON p.policy_id = sp.policy_id
			WHERE s.service_uuid = ? AND p.policy_uuid = ?`, target, policyUUID)
	}
	assign := func(token, policyUUID string) error {
		_, err := services.AssignServicePolicy(withBearer(context.Background(), token),
			&authv1.AssignServicePolicyRequest{TenantId: tenantUUID, ServiceId: target, PolicyId: policyUUID})
		return err
	}
	asHuman := principal.token(t, actorUUID)

	t.Run("a human cannot attach a policy beyond their authority", func(t *testing.T) {
		up := policy("escg-up", "user:delete")
		err := assign(asHuman, up)
		assert.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
		assert.Zero(t, rows(up), "no service_policies row for a refused attach")
	})
	t.Run("a human can attach a policy inside their authority", func(t *testing.T) {
		ok := policy("escg-ok", "client:role:create")
		require.NoError(t, assign(asHuman, ok))
		assert.Equal(t, int64(1), rows(ok))
	})
	t.Run("a bare service principal is judged by the PDP alone (by design)", func(t *testing.T) {
		up := policy("escg-svc", "user:delete")
		require.NoError(t, assign(principal.token(t, ""), up))
		assert.Equal(t, int64(1), rows(up))
	})
}
