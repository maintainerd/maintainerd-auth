//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// TestRolePolicies_UserIsAPolicyPrincipal (IAM-008): a policy attached to a
// role decides for every ACTIVE user holding that ACTIVE role, in the role's
// tenant only, and stops deciding once the role is disabled or the policy is
// detached.
func TestRolePolicies_UserIsAPolicyPrincipal(t *testing.T) {
	ctx := context.Background()
	a, b := seedTenant(t), seedTenant(t)
	exec := func(sql string, args ...any) { require.NoError(t, env.DB.Exec(sql, args...).Error, sql) }

	exec(`UPDATE roles SET status = 'active' WHERE role_id = ?`, a.role)
	exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.user, a.role)
	policyUUID := uuid.New()
	exec(`INSERT INTO policies (policy_uuid, tenant_id, name, document, version, status) VALUES (?, ?, 'read', ?, 'v1', 'active')`,
		policyUUID, a.tenant, `{"version":"v1","statement":[{"sid":"Read","effect":"allow","action":["doc:read"],"resource":["*"]}]}`)
	var userUUIDStr string
	require.NoError(t, env.DB.Raw(`SELECT user_uuid::text FROM users WHERE user_id = ?`, a.user).Scan(&userUUIDStr).Error)
	userUUID := uuid.MustParse(userUUIDStr)

	rolePolicies := iam.NewRolePolicyRepository(env.DB)
	newRoles := func(held ...string) iam.RoleService {
		svc, err := iam.NewRoleService(iam.RoleServiceDeps{
			DB:             env.DB,
			RoleRepo:       iam.NewRoleRepository(env.DB),
			Actors:         heldPermissions(held),
			PolicyRepo:     iam.NewPolicyRepository(env.DB),
			RolePolicyRepo: rolePolicies,
			Audit:          dbAuditRecorder(t),
		})
		require.NoError(t, err)
		return svc
	}
	// IAM-002 containment: an actor who does not hold doc:read cannot attach it.
	assert.Error(t, newRoles().AttachPolicy(ctx, a.roleUUID, policyUUID, a.tenant, a.user))
	roles := newRoles("doc:read")
	pdp := iam.NewServiceAuthorizationService(nil, nil, rolePolicies, nil, 0)
	ask := func(tenantID int64) iam.Decision {
		return pdp.Authorize(ctx, iam.AuthzRequest{Principal: userUUID.String(), PrincipalType: iam.PrincipalTypeUser,
			Action: "doc:read", Resource: "x", TenantID: tenantID})
	}

	assert.False(t, ask(a.tenant).Allowed, "nothing attached yet")

	require.NoError(t, roles.AttachPolicy(ctx, a.roleUUID, policyUUID, a.tenant, a.user))
	require.NoError(t, roles.AttachPolicy(ctx, a.roleUUID, policyUUID, a.tenant, a.user), "attach is idempotent")
	assert.Error(t, roles.AttachPolicy(ctx, a.roleUUID, policyUUID, b.tenant, a.user), "another tenant cannot attach to this role")

	// UIX-007: the attachment can be read from both sides, in its tenant only.
	listed, err := roles.ListPolicies(ctx, a.roleUUID, a.tenant)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, policyUUID, listed[0].PolicyUUID)
	_, err = roles.ListPolicies(ctx, a.roleUUID, b.tenant)
	assert.Error(t, err, "another tenant cannot read this role's policies")
	holders, err := roles.ListRolesByPolicy(ctx, policyUUID, a.tenant)
	require.NoError(t, err)
	require.Len(t, holders, 1)
	assert.Equal(t, a.roleUUID, holders[0].RoleUUID)

	got := ask(a.tenant)
	assert.True(t, got.Allowed)
	assert.Equal(t, []string{"Read"}, got.MatchedStatements)
	assert.NotEmpty(t, got.PolicyVersion)
	assert.False(t, ask(b.tenant).Allowed, "the user's policies are read in its own tenant only")

	exec(`UPDATE roles SET status = 'inactive' WHERE role_id = ?`, a.role)
	assert.False(t, ask(a.tenant).Allowed, "an inactive role grants nothing")
	exec(`UPDATE roles SET status = 'active' WHERE role_id = ?`, a.role)

	require.NoError(t, roles.DetachPolicy(ctx, a.roleUUID, policyUUID, a.tenant, a.user))
	assert.False(t, ask(a.tenant).Allowed, "a detached policy grants nothing")
}

// TestRolePolicies_RolePermissionsDecide (IAM-029): a permission a user holds
// through an active role allows its action on the API's service resources in
// the user's own tenant, as the token's permissions claim does; a role policy
// deny still wins, and an inactive API or permission grants nothing.
func TestRolePolicies_RolePermissionsDecide(t *testing.T) {
	ctx := context.Background()
	a, b := seedTenant(t), seedTenant(t)
	exec := func(sql string, args ...any) { require.NoError(t, env.DB.Exec(sql, args...).Error, sql) }
	scan := func(dst any, sql string, args ...any) {
		require.NoError(t, env.DB.Raw(sql, args...).Scan(dst).Error, sql)
	}

	exec(`UPDATE roles SET status = 'active' WHERE role_id = ?`, a.role)
	exec(`UPDATE apis SET status = 'active' WHERE api_id = ?`, a.api)
	exec(`INSERT INTO user_roles (user_role_uuid, user_id, role_id) VALUES (gen_random_uuid(), ?, ?)`, a.user, a.role)
	exec(`INSERT INTO role_permissions (role_permission_uuid, role_id, permission_id) VALUES (gen_random_uuid(), ?, ?)`, a.role, a.perm)
	var userUUID, slugA, slugB string
	scan(&userUUID, `SELECT user_uuid::text FROM users WHERE user_id = ?`, a.user)
	scan(&slugA, `SELECT name FROM tenants WHERE tenant_id = ?`, a.tenant)
	scan(&slugB, `SELECT name FROM tenants WHERE tenant_id = ?`, b.tenant)

	pdp := iam.NewServiceAuthorizationService(nil, nil, iam.NewRolePolicyRepository(env.DB), nil, 0)
	ask := func(tenantID int64, action, resource string) iam.Decision {
		return pdp.Authorize(ctx, iam.AuthzRequest{Principal: userUUID, PrincipalType: iam.PrincipalTypeUser,
			Action: action, Resource: resource, TenantID: tenantID})
	}
	own := "mrn:s:" + slugA + "::doc/1"

	got := ask(a.tenant, "p:read", own)
	assert.True(t, got.Allowed, got.Reason)
	assert.Equal(t, []string{"rbac.p.read"}, got.MatchedStatements)
	assert.False(t, ask(a.tenant, "p:write", own).Allowed, "an action the role does not hold")
	assert.False(t, ask(a.tenant, "p:read", "mrn:s:"+slugB+"::doc/1").Allowed, "another tenant's resource")
	assert.False(t, ask(a.tenant, "p:read", "mrn:other:"+slugA+"::doc/1").Allowed, "another service's resource")
	assert.False(t, ask(b.tenant, "p:read", "mrn:s:"+slugB+"::doc/1").Allowed, "the user's grants are read in its own tenant only")

	policyUUID := uuid.New()
	exec(`INSERT INTO policies (policy_uuid, tenant_id, name, document, version, status) VALUES (?, ?, 'guard', ?, 'v1', 'active')`,
		policyUUID, a.tenant, `{"version":"v1","statement":[{"sid":"Guard","effect":"deny","action":["p:read"],"resource":["mrn:s:`+slugA+`::doc/1"]}]}`)
	exec(`INSERT INTO role_policies (role_policy_uuid, role_id, policy_id) SELECT gen_random_uuid(), ?, policy_id FROM policies WHERE policy_uuid = ?`, a.role, policyUUID)
	got = ask(a.tenant, "p:read", own)
	assert.False(t, got.Allowed, "a role policy deny overrides the role permission")
	assert.Equal(t, []string{"Guard"}, got.MatchedStatements)
	assert.True(t, ask(a.tenant, "p:read", "mrn:s:"+slugA+"::doc/2").Allowed)

	exec(`UPDATE apis SET status = 'inactive' WHERE api_id = ?`, a.api)
	assert.False(t, ask(a.tenant, "p:read", "mrn:s:"+slugA+"::doc/2").Allowed, "an inactive API grants nothing")
	exec(`UPDATE apis SET status = 'active' WHERE api_id = ?`, a.api)
	exec(`UPDATE permissions SET status = 'inactive' WHERE permission_id = ?`, a.perm)
	assert.False(t, ask(a.tenant, "p:read", "mrn:s:"+slugA+"::doc/2").Allowed, "an inactive permission grants nothing")
}

// heldPermissions is the acting user's permission set for the containment check.
type heldPermissionsRepo struct {
	iam.ActorReader
	names []string
}

func heldPermissions(names []string) iam.ActorReader { return heldPermissionsRepo{names: names} }

func (h heldPermissionsRepo) EffectivePermissions(context.Context, int64, int64) ([]shared.PermissionRef, error) {
	refs := make([]shared.PermissionRef, 0, len(h.names))
	for _, n := range h.names {
		refs = append(refs, shared.PermissionRef{Name: n})
	}
	return refs, nil
}
