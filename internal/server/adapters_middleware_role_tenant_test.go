package server

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// M44 (TST-013): one person can hold roles in several tenants. The request
// context for tenant 1 must carry only tenant 1's roles, or a tenant-2 admin
// role would authorize requests made in tenant 1.
func TestToAuthUser_KeepsOnlyTheRequestTenantsRoles(t *testing.T) {
	role := func(id, tenantID int64, name, perm string) user.UserRole {
		return user.UserRole{RoleID: id, Role: &user.Role{
			RoleID: id, TenantID: tenantID, Name: name, Status: "active",
			RolePermissions: []user.RolePermission{{Permission: user.Permission{PermissionID: id, Name: perm, Status: "active"}}},
		}}
	}
	u := &user.User{
		UserID: 7,
		UserIdentities: []user.UserIdentity{
			{TenantID: 1, Sub: "sub-t1"},
			{TenantID: 2, Sub: "sub-t2"},
		},
		UserRoles: []user.UserRole{
			role(10, 1, "member", "account:read"),
			role(20, 2, "owner", "tenant:delete"),
		},
	}
	names := func(roles []authctx.AuthRole) []string {
		out := make([]string, 0, len(roles))
		for _, r := range roles {
			out = append(out, r.Name)
		}
		return out
	}

	t.Run("by sub", func(t *testing.T) {
		uc := toUserContext(u, "sub-t1", nil)
		require.NotNil(t, uc.User)
		assert.Equal(t, []string{"member"}, names(uc.User.Roles))
	})
	t.Run("by tenant", func(t *testing.T) {
		uc := toUserContextByTenant(u, 2)
		require.NotNil(t, uc.User)
		assert.Equal(t, []string{"owner"}, names(uc.User.Roles))
	})
}
