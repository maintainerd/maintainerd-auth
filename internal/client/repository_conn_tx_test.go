package client

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/require"
)

// Every client repository reaches the database through Conn(ctx), so inside
// database.RunInTx it joins the one transaction (ADR-0005): one BEGIN, one
// COMMIT, and no transaction of its own around each statement.
func TestRepositoriesJoinRunInTxTransaction(t *testing.T) {
	db, mock := newMockGormDB(t)
	clients := NewClientRepository(db)
	uris := NewClientURIRepository(db)
	roles := NewClientRoleRepository(db)
	permissions := NewClientPermissionRepository(db)
	authority := NewGrantAuthorityRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT count\(\*\) FROM "clients"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT \* FROM "client_uris"`).WillReturnRows(sqlmock.NewRows([]string{"client_uri_id"}))
	mock.ExpectQuery(`SELECT \* FROM "client_roles"`).WillReturnRows(sqlmock.NewRows([]string{"client_role_id"}))
	mock.ExpectQuery(`SELECT \* FROM "client_permissions"`).WillReturnRows(sqlmock.NewRows([]string{"client_permission_id"}))
	mock.ExpectQuery(`FROM "?user_roles"?`).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}))
	mock.ExpectCommit()

	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		taken, err := clients.ExistsByIdentifier(ctx, "abc")
		require.NoError(t, err)
		require.False(t, taken)
		uri, err := uris.FindByURIAndType(ctx, "https://cb.test", "redirect-uri", 1, 1)
		require.NoError(t, err)
		require.Nil(t, uri)
		_, err = roles.ListRoles(ctx, 1)
		require.NoError(t, err)
		_, err = permissions.FindByClientAPIID(ctx, 1)
		require.NoError(t, err)
		_, err = authority.ActorPermissions(ctx, 1, 1)
		return err
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
