package client

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientService_UserPermissionNamesForAudience(t *testing.T) {
	t.Run("trimmed, deduplicated and sorted", func(t *testing.T) {
		var got []any
		svc := newMachineClientService(&mockClientRepo{},
			&mockClientPermissionRepo{findUserPermissionNamesFn: func(userID, tenantID, clientID int64, apiAudience string) ([]string, error) {
				got = []any{userID, tenantID, clientID, apiAudience}
				return []string{"orders:write", " orders:read ", "", "orders:write"}, nil
			}}, &mockClientRoleRepo{})

		names, err := svc.UserPermissionNamesForAudience(context.Background(), 42, 1, 10, "  https://orders.example.com ")
		require.NoError(t, err)
		assert.Equal(t, []string{"orders:read", "orders:write"}, names)
		assert.Equal(t, []any{int64(42), int64(1), int64(10), "https://orders.example.com"}, got)
	})
	t.Run("a read error is returned", func(t *testing.T) {
		svc := newMachineClientService(&mockClientRepo{},
			&mockClientPermissionRepo{findUserPermissionNamesFn: func(int64, int64, int64, string) ([]string, error) { return nil, assert.AnError }},
			&mockClientRoleRepo{})
		names, err := svc.UserPermissionNamesForAudience(context.Background(), 42, 1, 10, "https://orders.example.com")
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, names)
	})
	t.Run("nothing asked reads nothing", func(t *testing.T) {
		svc := newMachineClientService(&mockClientRepo{},
			&mockClientPermissionRepo{findUserPermissionNamesFn: func(int64, int64, int64, string) ([]string, error) {
				t.Fatal("no read expected")
				return nil, nil
			}}, &mockClientRoleRepo{})
		for _, args := range [][3]any{{int64(0), int64(1), "https://a"}, {int64(42), int64(0), "https://a"}, {int64(42), int64(1), "  "}} {
			names, err := svc.UserPermissionNamesForAudience(context.Background(), args[0].(int64), args[1].(int64), 10, args[2].(string))
			require.NoError(t, err)
			assert.Nil(t, names)
		}
	})
}

func TestClientPermissionRepository_FindUserPermissionNamesForAudience(t *testing.T) {
	const audience = "https://orders.example.com"
	t.Run("the user's role permissions on the API, limited to the client's grants", func(t *testing.T) {
		db, mock, executed := newRecordingGormDB(t)
		mock.ExpectQuery("").
			WithArgs(int64(42), audience, shared.StatusActive, shared.StatusActive, shared.StatusActive, int64(10), int64(10), int64(1), int64(1), int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("orders:delete").AddRow("orders:read"))

		names, err := NewClientPermissionRepository(db).FindUserPermissionNamesForAudience(context.Background(), 42, 1, 10, audience)
		require.NoError(t, err)
		assert.Equal(t, []string{"orders:delete", "orders:read"}, names)
		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, *executed, 1)
		q := (*executed)[0]
		for _, want := range []string{
			`SELECT DISTINCT permissions.name FROM "permissions"`,
			"JOIN apis ON apis.api_id = permissions.api_id",
			"JOIN role_permissions ON role_permissions.permission_id = permissions.permission_id",
			"JOIN roles ON roles.role_id = role_permissions.role_id",
			"JOIN user_roles ON user_roles.role_id = roles.role_id",
			"user_roles.user_id =",
			// The tenant predicate on every tenant-owned table (MTN-005 R3).
			"permissions.tenant_id = $8 AND roles.tenant_id = $9 AND apis.tenant_id = $10",
			"apis.identifier =",
			"apis.include_permissions_in_token",
			"permissions.deleted_at IS NULL AND apis.deleted_at IS NULL AND roles.deleted_at IS NULL",
			"permissions.status = $3 AND roles.status = $4 AND apis.status = $5",
			"(NOT EXISTS (SELECT 1 FROM client_permissions cp JOIN client_apis ca ON ca.client_api_id = cp.client_api_id WHERE ca.client_id = $6 AND ca.api_id = apis.api_id) OR EXISTS (SELECT 1 FROM client_permissions cp JOIN client_apis ca ON ca.client_api_id = cp.client_api_id WHERE ca.client_id = $7 AND ca.api_id = apis.api_id AND cp.permission_id = permissions.permission_id))",
			`"permissions"."deleted_at" IS NULL`,
			"ORDER BY permissions.name ASC",
		} {
			assert.Contains(t, q, want)
		}
	})
	t.Run("a query error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT permissions.name`).WillReturnError(assert.AnError)
		names, err := NewClientPermissionRepository(db).FindUserPermissionNamesForAudience(context.Background(), 42, 1, 10, audience)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, names)
	})
}
