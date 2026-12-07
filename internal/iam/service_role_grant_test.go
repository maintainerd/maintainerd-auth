package iam

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoleRepository_FindActiveNonSystemByIDs(t *testing.T) {
	t.Run("filters tenant, status, system and soft delete", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "roles" WHERE \(role_id IN \(\$1,\$2\) AND is_system = FALSE AND status = \$3\) AND tenant_id = \$4 AND "roles"\."deleted_at" IS NULL`).
			WithArgs(int64(4), int64(5), shared.StatusActive, int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "tenant_id", "name"}).AddRow(int64(4), int64(7), "member"))
		roles, err := NewRoleRepository(db).FindActiveNonSystemByIDs(context.Background(), 7, []int64{4, 5})
		require.NoError(t, err)
		require.Len(t, roles, 1)
		assert.Equal(t, "member", roles[0].Name)
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("no ids never queries", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		roles, err := NewRoleRepository(db).FindActiveNonSystemByIDs(context.Background(), 7, nil)
		require.NoError(t, err)
		assert.Nil(t, roles)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestRolePermissionRepository_FindPermissionNamesByRoleID(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`SELECT "permissions"\."name" FROM "role_permissions" JOIN permissions ON permissions\.permission_id = role_permissions\.permission_id WHERE role_permissions\.role_id = \$1 AND permissions\.deleted_at IS NULL`).
		WithArgs(int64(4)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("users:read").AddRow("users:write"))
	names, err := NewRolePermissionRepository(db).FindPermissionNamesByRoleID(context.Background(), 4)
	require.NoError(t, err)
	assert.Equal(t, []string{"users:read", "users:write"}, names)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRoleService_ActiveNonSystemRoles(t *testing.T) {
	t.Run("maps to role refs", func(t *testing.T) {
		svc := mustNewRoleService(RoleServiceDeps{RoleRepo: &mockRoleRepo{findActiveNonSystemByIDsFn: func(tenantID int64, ids []int64) ([]Role, error) {
			assert.Equal(t, int64(7), tenantID)
			assert.Equal(t, []int64{4, 5}, ids)
			return []Role{{RoleID: 4, TenantID: 7, Name: "member"}}, nil
		}}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{}})
		refs, err := svc.ActiveNonSystemRoles(context.Background(), 7, []int64{4, 5})
		require.NoError(t, err)
		assert.Equal(t, []shared.RoleRef{{RoleID: 4, TenantID: 7, Name: "member"}}, refs)
	})
	t.Run("read error", func(t *testing.T) {
		svc := mustNewRoleService(RoleServiceDeps{RoleRepo: &mockRoleRepo{findActiveNonSystemByIDsFn: func(int64, []int64) ([]Role, error) {
			return nil, assert.AnError
		}}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{}})
		_, err := svc.ActiveNonSystemRoles(context.Background(), 7, []int64{4})
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestRoleService_PermissionNamesByRoleID(t *testing.T) {
	svc := mustNewRoleService(RoleServiceDeps{RoleRepo: &mockRoleRepo{}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{findPermissionNamesFn: func(roleID int64) ([]string, error) {
		assert.Equal(t, int64(4), roleID)
		return []string{"users:read"}, nil
	}}})
	names, err := svc.PermissionNamesByRoleID(context.Background(), 4)
	require.NoError(t, err)
	assert.Equal(t, []string{"users:read"}, names)
}
