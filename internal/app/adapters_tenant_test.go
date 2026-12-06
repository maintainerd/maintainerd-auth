package app

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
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

// The seed opens its own transaction when ctx carries none; a failed first
// step rolls it back whole.
func TestTenantSeederAdapter_SeedsInATransaction(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	mock.ExpectBegin()
	mock.ExpectQuery(`.`).WillReturnError(errors.New("seed step failed"))
	mock.ExpectRollback()

	err := tenantSeederAdapter{db: db}.SeedTenant(context.Background(), 7)
	require.ErrorContains(t, err, "seed step failed")
	require.NoError(t, mock.ExpectationsWereMet())
}

// ADR-0005: invite's client and registration-flow reads join the invite's
// transaction.
func TestInviteAdapters_JoinCtxTransaction(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	none := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"client_id"}) }
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "clients" WHERE is_system = \$1`).WillReturnRows(none())
	mock.ExpectQuery(`FROM "clients" WHERE \(tenant_id = \$1 AND is_system = \$2`).WillReturnRows(none())
	mock.ExpectQuery(`FROM "registration_flows" WHERE \(?registration_flow_uuid = \$1 AND tenant_id = \$2`).
		WillReturnRows(sqlmock.NewRows([]string{"registration_flow_id"}))
	mock.ExpectCommit()

	clients, flows := newInviteClientRepo(db), newInviteRegistrationFlowRepo(db)
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		c, err := clients.FindSystem(ctx)
		require.NoError(t, err)
		require.Nil(t, c)
		c, err = clients.FindSystemIdentityByTenantID(ctx, 7)
		require.NoError(t, err)
		require.Nil(t, c)
		f, err := flows.FindByUUIDAndTenantID(ctx, uuid.New(), 7)
		require.NoError(t, err)
		require.Nil(t, f)
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
