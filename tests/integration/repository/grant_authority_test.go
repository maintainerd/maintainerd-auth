//go:build integration

package repository_test

import (
	"context"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// TST-018 cases 7-10: the SQL behind the client-grant escalation guard, which
// the client domain reads through its owners (ADR-0005): the actor's
// permissions from the user domain, a role's from iam. If EffectivePermissions
// over-reports (an inactive or deleted role, an inactive or
// deleted permission, another tenant), the guard approves an escalation; if
// FindPermissionRefsByRoleID under-reports, a role smuggles a permission past it.
func TestGrantAuthority_ActorAndRolePermissions(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		require.NoError(t, env.DB.Raw(sql, args...).Scan(&v).Error, sql)
		return v
	}
	perm := func(r tenantRows, api int64, name, status string, deleted bool) int64 {
		p := id(`INSERT INTO permissions (permission_uuid, tenant_id, api_id, name, status) VALUES (gen_random_uuid(), ?, ?, ?, ?) RETURNING permission_id`,
			r.tenant, api, name, status)
		if deleted {
			require.NoError(t, env.DB.Exec(`UPDATE permissions SET deleted_at = now() WHERE permission_id = ?`, p).Error)
		}
		return p
	}
	role := func(r tenantRows, name, status string, deleted bool, perms ...int64) int64 {
		ro := id(`INSERT INTO roles (role_uuid, tenant_id, name, status) VALUES (gen_random_uuid(), ?, ?, ?) RETURNING role_id`, r.tenant, name, status)
		if deleted {
			require.NoError(t, env.DB.Exec(`UPDATE roles SET deleted_at = now() WHERE role_id = ?`, ro).Error)
		}
		for _, p := range perms {
			require.NoError(t, env.DB.Exec(`INSERT INTO role_permissions (role_permission_uuid, tenant_id, role_id, permission_id) VALUES (gen_random_uuid(), ?, ?, ?)`,
				r.tenant, ro, p).Error)
		}
		require.NoError(t, env.DB.Exec(`INSERT INTO user_roles (user_role_uuid, tenant_id, user_id, role_id) VALUES (gen_random_uuid(), ?, ?, ?)`,
			r.tenant, r.user, ro).Error)
		return ro
	}
	// A second API on another service, so a role's permissions span both.
	svc2 := id(`INSERT INTO services (service_uuid, tenant_id, name, display_name, version) VALUES (gen_random_uuid(), ?, 's2', 's2', '1') RETURNING service_id`, a.tenant)
	api2 := id(`INSERT INTO apis (api_uuid, tenant_id, service_id, name, display_name, identifier) VALUES (gen_random_uuid(), ?, ?, 'a2', 'a2', ?) RETURNING api_id`,
		a.tenant, svc2, "https://a2-"+a.clientUUID.String()+".example")

	held := perm(a, a.api, "held:read", shared.StatusActive, false)
	other := perm(a, api2, "other-api:write", shared.StatusActive, false)
	parked := perm(a, a.api, "parked:write", "inactive", false)
	gone := perm(a, a.api, "gone:delete", shared.StatusActive, true)
	viaInactive := perm(a, a.api, "via-inactive-role:admin", shared.StatusActive, false)
	viaDeleted := perm(a, a.api, "via-deleted-role:admin", shared.StatusActive, false)

	r1 := role(a, "r1", shared.StatusActive, false, held, other, parked, gone)
	role(a, "r2-inactive", "inactive", false, viaInactive)
	role(a, "r3-deleted", shared.StatusActive, true, viaDeleted)
	// Tenant B: its user really holds b-only:admin, in B.
	role(b, "rb", shared.StatusActive, false, perm(b, b.api, "b-only:admin", shared.StatusActive, false))

	users := user.NewUserRepository(env.DB)
	rolePermissions := iam.NewRolePermissionRepository(env.DB)
	names := func(refs []shared.PermissionRef) []string {
		out := make([]string, 0, len(refs))
		for _, r := range refs {
			out = append(out, r.Name)
		}
		sort.Strings(out)
		return out
	}

	t.Run("actor holds only active permissions of active, live roles in this tenant (cases 7, 9)", func(t *testing.T) {
		got, err := users.EffectivePermissions(context.Background(), a.user, a.tenant)
		require.NoError(t, err)
		assert.Equal(t, []string{"held:read", "other-api:write"}, names(got))
	})

	t.Run("a permission held only in another tenant does not count here (case 8)", func(t *testing.T) {
		got, err := users.EffectivePermissions(context.Background(), b.user, a.tenant)
		require.NoError(t, err)
		assert.Empty(t, got)
		got, err = users.EffectivePermissions(context.Background(), b.user, b.tenant)
		require.NoError(t, err)
		assert.Equal(t, []string{"b-only:admin"}, names(got), "control: it does count in its own tenant")
	})

	// IAM-045: a custom permission is on no role when it is created. Only the
	// seeded super-admin role stands in for it, only for its own tenant's custom
	// permissions, and never for a seeded one the role does not carry.
	t.Run("a super-admin may grant the tenant's custom permissions, not a seeded one the role lacks", func(t *testing.T) {
		c := seedTenant(t)
		perm(c, c.api, "custom:read", shared.StatusActive, false)
		perm(c, c.api, "custom-parked:read", "inactive", false)
		seeded := perm(c, c.api, "root:everything", shared.StatusActive, false)
		require.NoError(t, env.DB.Exec(`UPDATE permissions SET is_system = TRUE WHERE permission_id = ?`, seeded).Error)

		impostor := role(c, "super-admin", shared.StatusActive, false) // named like it, not seeded
		got, err := users.EffectivePermissions(context.Background(), c.user, c.tenant)
		require.NoError(t, err)
		assert.Empty(t, got, "the name alone gives nothing")

		require.NoError(t, env.DB.Exec(`UPDATE roles SET is_system = TRUE WHERE role_id = ?`, impostor).Error)
		got, err = users.EffectivePermissions(context.Background(), c.user, c.tenant)
		require.NoError(t, err)
		assert.Equal(t, []string{"custom:read", "p:read"}, names(got), "p:read is seedTenant's own custom permission")
		got, err = users.EffectivePermissions(context.Background(), c.user, a.tenant)
		require.NoError(t, err)
		assert.Empty(t, got, "nothing in another tenant")

		require.NoError(t, env.DB.Exec(`UPDATE roles SET status = 'inactive' WHERE role_id = ?`, impostor).Error)
		got, err = users.EffectivePermissions(context.Background(), c.user, c.tenant)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a role confers every live permission, across APIs and parked ones included (case 10)", func(t *testing.T) {
		got, err := rolePermissions.FindPermissionRefsByRoleID(context.Background(), r1)
		require.NoError(t, err)
		assert.Equal(t, []string{"held:read", "other-api:write", "parked:write"}, names(got),
			"an inactive permission is still attached and must count; only a deleted one is gone")
	})
}

// OAU-027: the `permissions` claim of a user token follows the API's
// "add permissions to the access token" switch.
func TestFindUserPermissionNamesForAudience_FollowsTheAPISwitch(t *testing.T) {
	a := seedTenant(t)
	exec := func(sql string, args ...any) { t.Helper(); require.NoError(t, env.DB.Exec(sql, args...).Error, sql) }
	exec(`UPDATE apis SET status = 'active' WHERE api_id = ?`, a.api)
	exec(`UPDATE permissions SET status = 'active' WHERE permission_id = ?`, a.perm)
	exec(`UPDATE roles SET status = 'active' WHERE role_id = ?`, a.role)
	exec(`INSERT INTO role_permissions (role_permission_uuid, tenant_id, role_id, permission_id) VALUES (gen_random_uuid(), ?, ?, ?)`, a.tenant, a.role, a.perm)
	exec(`INSERT INTO user_roles (user_role_uuid, tenant_id, user_id, role_id) VALUES (gen_random_uuid(), ?, ?, ?)`, a.tenant, a.user, a.role)
	var audience string
	require.NoError(t, env.DB.Raw(`SELECT identifier FROM apis WHERE api_id = ?`, a.api).Scan(&audience).Error)

	got, err := client.NewClientPermissionRepository(env.DB).FindUserPermissionNamesForAudience(context.Background(), a.user, a.tenant, a.client, audience)
	require.NoError(t, err)
	assert.Equal(t, []string{"p:read"}, got, "a new API includes permissions by default")

	exec(`UPDATE apis SET include_permissions_in_token = FALSE WHERE api_id = ?`, a.api)
	got, err = client.NewClientPermissionRepository(env.DB).FindUserPermissionNamesForAudience(context.Background(), a.user, a.tenant, a.client, audience)
	require.NoError(t, err)
	assert.Empty(t, got, "switched off: no permissions claim")
}
