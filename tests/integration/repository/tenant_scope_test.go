//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// TestTenantScope_TenantACannotSeeTenantB (MTN-005, R3): on real Postgres, a
// query scoped to tenant A never returns, counts or changes tenant B's rows,
// whatever B's identifiers it names. The same query scoped to B is the control
// that proves the rows exist.
func TestTenantScope_TenantACannotSeeTenantB(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)

	t.Run("the scope itself, on every seeded tenant-owned table", func(t *testing.T) {
		for _, c := range []struct {
			table, idCol string
			bID          int64
		}{
			{"users", "user_id", b.user}, {"roles", "role_id", b.role}, {"clients", "client_id", b.client},
			{"services", "service_id", b.service}, {"apis", "api_id", b.api}, {"permissions", "permission_id", b.perm},
		} {
			count := func(tenantID int64) int64 {
				var n int64
				require.NoError(t, env.DB.Table(c.table).Where(c.idCol+" = ?", c.bID).Scopes(database.TenantScope(tenantID)).Count(&n).Error)
				return n
			}
			assert.Zero(t, count(a.tenant), "%s: tenant A sees tenant B's row", c.table)
			assert.Equal(t, int64(1), count(b.tenant), "%s: control", c.table)
		}
	})

	t.Run("scoped finders answer not found for the other tenant's uuid", func(t *testing.T) {
		clients := client.NewClientRepository(env.DB)
		got, err := clients.FindByUUIDAndTenantID(context.Background(), b.clientUUID, a.tenant)
		require.NoError(t, err)
		assert.Nil(t, got, "client")
		got, err = clients.FindByUUIDAndTenantID(context.Background(), b.clientUUID, b.tenant)
		require.NoError(t, err)
		require.NotNil(t, got, "client control")

		roles := iam.NewRoleRepository(env.DB)
		role, err := roles.FindByUUIDAndTenantID(context.Background(), b.roleUUID, a.tenant)
		require.NoError(t, err)
		assert.Nil(t, role, "role")
		role, err = roles.FindByUUIDAndTenantID(context.Background(), b.roleUUID, b.tenant)
		require.NoError(t, err)
		require.NotNil(t, role, "role control")
	})

	t.Run("a scoped write leaves the other tenant's row unchanged", func(t *testing.T) {
		res := env.DB.Table("clients").Where("client_uuid = ?", b.clientUUID).
			Scopes(database.TenantScope(a.tenant)).Update("display_name", "hijacked")
		require.NoError(t, res.Error)
		assert.Zero(t, res.RowsAffected)
		var name string
		require.NoError(t, env.DB.Raw(`SELECT display_name FROM clients WHERE client_uuid = ?`, b.clientUUID).Scan(&name).Error)
		assert.Equal(t, "c", name)
	})
}
