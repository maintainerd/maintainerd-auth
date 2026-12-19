package iam

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func rolePermissionRows(values ...driver.Value) *sqlmock.Rows {
	if len(values) == 0 {
		values = []driver.Value{int64(1), testResourceUUID.String(), int64(2), int64(3), time.Now()}
	}
	return sqlmock.NewRows([]string{
		"role_permission_id", "role_permission_uuid", "role_id", "permission_id", "created_at",
	}).AddRow(values...)
}

func TestRolePermissionRepository(t *testing.T) {
	t.Run("constructor and Assign", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "role_permissions".*RETURNING`).WillReturnRows(rolePermissionRows())
		mock.ExpectCommit()
		repo := NewRolePermissionRepository(db)

		got, err := repo.Assign(context.Background(), &RolePermission{RoleID: 2, PermissionID: 3})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByRoleAndPermission success not found and error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectAnySelect(mock, "role_permissions").WillReturnRows(rolePermissionRows())
		expectAnySelect(mock, "role_permissions").WillReturnError(gorm.ErrRecordNotFound)
		expectAnySelect(mock, "role_permissions").WillReturnError(errors.New("db error"))
		repo := NewRolePermissionRepository(db)

		got, err := repo.FindByRoleAndPermission(context.Background(), 2, 3)
		require.NoError(t, err)
		require.NotNil(t, got)
		got, err = repo.FindByRoleAndPermission(context.Background(), 2, 3)
		require.NoError(t, err)
		assert.Nil(t, got)
		got, err = repo.FindByRoleAndPermission(context.Background(), 2, 3)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// The client-grant guard counts a parked permission (no status filter) and
	// drops a soft-deleted one; the SQL is the one the client domain ran.
	t.Run("FindPermissionRefsByRoleID reads live permissions of any status", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT permissions.permission_id AS id,permissions.name AS name FROM "role_permissions" ` +
			`JOIN permissions ON permissions.permission_id = role_permissions.permission_id ` +
			`WHERE role_permissions.role_id = \$1 AND permissions.deleted_at IS NULL$`).
			WithArgs(int64(2)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(int64(3), "tenant:delete"))
		mock.ExpectQuery(`FROM "role_permissions"`).WillReturnError(errors.New("db error"))
		repo := NewRolePermissionRepository(db)

		got, err := repo.FindPermissionRefsByRoleID(context.Background(), 2)
		require.NoError(t, err)
		assert.Equal(t, []shared.PermissionRef{{ID: 3, Name: "tenant:delete"}}, got)
		_, err = repo.FindPermissionRefsByRoleID(context.Background(), 2)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindAll helpers return rows", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectAnySelect(mock, "role_permissions").WillReturnRows(rolePermissionRows())
		expectAnySelect(mock, "role_permissions").WillReturnRows(rolePermissionRows())
		repo := NewRolePermissionRepository(db)

		byRole, err := repo.FindAllByRoleID(context.Background(), 2)
		require.NoError(t, err)
		assert.Len(t, byRole, 1)
		byPermission, err := repo.FindAllByPermissionID(context.Background(), 3)
		require.NoError(t, err)
		assert.Len(t, byPermission, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("delete and update helpers", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "role_permissions".*`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		mock.ExpectBegin()
		expectAnyUpdate(mock, "role_permissions").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		repo := NewRolePermissionRepository(db)

		require.NoError(t, repo.RemoveByRoleAndPermission(context.Background(), 2, 3))
		require.NoError(t, repo.SetDefaultStatusByUUID(context.Background(), testResourceUUID, true))
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
