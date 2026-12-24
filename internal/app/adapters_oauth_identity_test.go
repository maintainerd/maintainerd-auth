package app

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ARC-004 row 4: oauth reads the sub through the user domain's repository, so
// the reachability SQL lives in one place (user.userIdentityRepository).
func TestOAuthUserIdentityRepo_FindByUserIDAndClientReachable(t *testing.T) {
	cols := []string{"user_identity_id", "user_id", "sub"}

	t.Run("maps the reachable identity to its sub", func(t *testing.T) {
		db, mock, closeDB := newIdentityAdapterDB(t)
		defer closeDB()
		mock.ExpectQuery(`FROM "user_identities" JOIN client_identity_providers cip`).
			WillReturnRows(sqlmock.NewRows(cols).AddRow(int64(1), int64(5), "sub-5"))

		got, err := newOAuthUserIdentityRepo(db).FindByUserIDAndClientReachable(context.Background(), 5, 9)

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "sub-5", got.Sub)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("no reachable identity is nil, not an error", func(t *testing.T) {
		db, mock, closeDB := newIdentityAdapterDB(t)
		defer closeDB()
		mock.ExpectQuery(`FROM "user_identities"`).WillReturnRows(sqlmock.NewRows(cols))

		got, err := newOAuthUserIdentityRepo(db).FindByUserIDAndClientReachable(context.Background(), 5, 9)

		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("database error is returned", func(t *testing.T) {
		db, mock, closeDB := newIdentityAdapterDB(t)
		defer closeDB()
		mock.ExpectQuery(`FROM "user_identities"`).WillReturnError(errors.New("db down"))

		got, err := newOAuthUserIdentityRepo(db).FindByUserIDAndClientReachable(context.Background(), 5, 9)

		require.Error(t, err)
		assert.Nil(t, got)
	})
}
