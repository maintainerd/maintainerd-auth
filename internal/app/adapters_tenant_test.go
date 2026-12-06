package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// ADR-0005: the owner's super-admin grant and revoke join the membership
// transaction ctx carries, so ownership and its role commit together.
func TestTenantUserProvisioner_RoleChangesJoinCtxTransaction(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	p := newTenantUserProvisioner(nil, db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "roles" WHERE \(tenant_id = \$1 AND name = \$2\)`).
		WithArgs(int64(7), "super-admin", 1).
		WillReturnRows(sqlmock.NewRows([]string{"role_id"}).AddRow(int64(3)))
	mock.ExpectQuery(`INSERT INTO "user_roles"`).
		WillReturnRows(sqlmock.NewRows([]string{"user_role_id"}).AddRow(int64(1)))
	mock.ExpectExec(`DELETE FROM "user_roles" WHERE user_id = \$1 AND role_id IN \(SELECT "role_id" FROM "roles" WHERE \(tenant_id = \$2 AND name = \$3\)`).
		WithArgs(int64(9), int64(7), "super-admin").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		if err := p.GrantRoleByName(ctx, 5, 7, "super-admin"); err != nil {
			return err
		}
		return p.RevokeRoleByName(ctx, 9, 7, "super-admin")
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
