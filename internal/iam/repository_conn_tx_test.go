package iam

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/require"
)

// Every iam repository reaches the database through Conn(ctx), so inside
// database.RunInTx it joins the one transaction (ADR-0005): one BEGIN, one
// COMMIT, and no transaction of its own around each write.
func TestRepositoriesJoinRunInTxTransaction(t *testing.T) {
	db, mock := newMockGormDB(t)
	apis := NewAPIRepository(db)
	rolePolicies := NewRolePolicyRepository(db)
	rolePermissions := NewRolePermissionRepository(db)
	history := NewPolicyVersionHistoryRepository(db)
	services := NewServicePolicyRepository(db)

	mock.ExpectBegin()
	expectAnyCount(mock, "apis").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	expectAnySelect(mock, "role_policies").WillReturnRows(sqlmock.NewRows([]string{"role_policy_id"}))
	mock.ExpectQuery(`INSERT INTO "role_permissions"`).WillReturnRows(rolePermissionRows())
	mock.ExpectExec(`DELETE FROM "role_permissions"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT COALESCE\(MAX\(version_number\), 0\) \+ 1`).WillReturnRows(sqlmock.NewRows([]string{"next"}).AddRow(4))
	mock.ExpectExec(`DELETE FROM "service_policies"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		n, err := apis.CountByServiceID(ctx, 1, tenantID)
		require.NoError(t, err)
		require.Equal(t, int64(2), n)
		rp, err := rolePolicies.FindByRoleAndPolicy(ctx, 1, 2)
		require.NoError(t, err)
		require.Nil(t, rp)
		_, err = rolePermissions.Assign(ctx, &RolePermission{RoleID: 1, PermissionID: 2})
		require.NoError(t, err)
		require.NoError(t, rolePermissions.RemoveByRoleAndPermission(ctx, 1, 2))
		next, err := history.NextVersionNumber(ctx, 42)
		require.NoError(t, err)
		require.Equal(t, 4, next)
		return services.DeleteByServiceAndPolicy(ctx, 1, 2)
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
