package iam

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func rolePolicyRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"role_policy_id", "role_policy_uuid", "role_id", "policy_id", "created_at"}).
		AddRow(int64(1), testResourceUUID.String(), int64(3), int64(9), time.Now())
}

func TestRolePolicyRepository(t *testing.T) {
	ctx := context.Background()

	t.Run("constructor and WithTx", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		repo := NewRolePolicyRepository(db)
		require.NotNil(t, repo)
		tx := repo.WithTx(db)
		require.NotNil(t, tx)
		assert.NotSame(t, repo, tx)
	})

	t.Run("FindByRoleAndPolicy", func(t *testing.T) {
		const q = `SELECT \* FROM "role_policies" WHERE role_id = \$1 AND policy_id = \$2`
		t.Run("found", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(q).WithArgs(int64(3), int64(9), 1).WillReturnRows(rolePolicyRows())
			got, err := NewRolePolicyRepository(db).FindByRoleAndPolicy(ctx, 3, 9)
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, int64(3), got.RoleID)
			assert.Equal(t, int64(9), got.PolicyID)
			assert.Equal(t, testResourceUUID, got.RolePolicyUUID)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run("not found is nil, nil", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(q).WillReturnError(gorm.ErrRecordNotFound)
			got, err := NewRolePolicyRepository(db).FindByRoleAndPolicy(ctx, 3, 9)
			require.NoError(t, err)
			assert.Nil(t, got)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run("db error is returned", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(q).WillReturnError(errors.New("db error"))
			got, err := NewRolePolicyRepository(db).FindByRoleAndPolicy(ctx, 3, 9)
			require.EqualError(t, err, "db error")
			assert.Nil(t, got)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	})

	t.Run("DeleteByRoleAndPolicy deletes only that pair", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "role_policies" WHERE role_id = \$1 AND policy_id = \$2`).
			WithArgs(int64(3), int64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		require.NoError(t, NewRolePolicyRepository(db).DeleteByRoleAndPolicy(ctx, 3, 9))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("DeleteByRoleAndPolicy error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "role_policies"`).WillReturnError(errors.New("delete failed"))
		mock.ExpectRollback()
		require.EqualError(t, NewRolePolicyRepository(db).DeleteByRoleAndPolicy(ctx, 3, 9), "delete failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("CountByPolicyID", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "role_policies" WHERE policy_id = \$1`).
			WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(4)))
		mock.ExpectQuery(`SELECT count\(\*\) FROM "role_policies"`).WillReturnError(errors.New("count failed"))
		repo := NewRolePolicyRepository(db)

		n, err := repo.CountByPolicyID(ctx, 9)
		require.NoError(t, err)
		assert.Equal(t, int64(4), n)
		_, err = repo.CountByPolicyID(ctx, 9)
		require.EqualError(t, err, "count failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindPoliciesByUserUUID joins only active users and roles, scoped to the tenant", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT policies\.\* FROM "policies" `+
			`JOIN role_policies ON role_policies\.policy_id = policies\.policy_id `+
			`JOIN roles ON roles\.role_id = role_policies\.role_id AND roles\.status = \$1 AND roles\.deleted_at IS NULL `+
			`JOIN user_roles ON user_roles\.role_id = roles\.role_id `+
			`JOIN users ON users\.user_id = user_roles\.user_id AND users\.status = \$2 AND users\.deleted_at IS NULL `+
			`WHERE users\.user_uuid = \$3 AND users\.tenant_id = \$4 AND policies\.tenant_id = \$5`).
			WithArgs(shared.StatusActive, shared.StatusActive, testUserUUID, tenantID, tenantID).
			WillReturnRows(policyRows())
		mock.ExpectQuery(`SELECT DISTINCT policies\.\* FROM "policies"`).WillReturnError(errors.New("join failed"))
		repo := NewRolePolicyRepository(db)

		got, err := repo.FindPoliciesByUserUUID(ctx, testUserUUID, tenantID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "policy", got[0].Name)
		_, err = repo.FindPoliciesByUserUUID(ctx, testUserUUID, tenantID)
		require.EqualError(t, err, "join failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindPoliciesByRoleID lists live policies of the tenant by name", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT .* FROM "policies" JOIN role_policies ON role_policies\.policy_id = policies\.policy_id `+
			`WHERE \(role_policies\.role_id = \$1 AND policies\.deleted_at IS NULL\) AND policies\.tenant_id = \$2 AND "policies"\."deleted_at" IS NULL ORDER BY policies\.name`).
			WithArgs(int64(3), tenantID).
			WillReturnRows(policyRows())
		mock.ExpectQuery(`SELECT .* FROM "policies"`).WillReturnError(errors.New("list failed"))
		repo := NewRolePolicyRepository(db)

		got, err := repo.FindPoliciesByRoleID(ctx, 3, tenantID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		_, err = repo.FindPoliciesByRoleID(ctx, 3, tenantID)
		require.EqualError(t, err, "list failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindRolesByPolicyID lists live roles of the tenant by name", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT .* FROM "roles" JOIN role_policies ON role_policies\.role_id = roles\.role_id `+
			`WHERE \(role_policies\.policy_id = \$1 AND roles\.deleted_at IS NULL\) AND roles\.tenant_id = \$2 AND "roles"\."deleted_at" IS NULL ORDER BY roles\.name`).
			WithArgs(int64(9), tenantID).
			WillReturnRows(roleRows())
		mock.ExpectQuery(`SELECT .* FROM "roles"`).WillReturnError(errors.New("list failed"))
		repo := NewRolePolicyRepository(db)

		got, err := repo.FindRolesByPolicyID(ctx, 9, tenantID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "role", got[0].Name)
		_, err = repo.FindRolesByPolicyID(ctx, 9, tenantID)
		require.EqualError(t, err, "list failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
