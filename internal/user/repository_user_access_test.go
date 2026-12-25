package user

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The SQL here moved from iam's token invalidator (ARC-004 row 6) unchanged.
func TestUserAccessRepository(t *testing.T) {
	ctx := context.Background()

	t.Run("user ids by role ids", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT "user_id" FROM "user_roles" WHERE role_id IN \(\$1,\$2\)`).
			WithArgs(int64(7), int64(8)).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(int64(11)).AddRow(int64(12)))

		got, err := NewUserAccessRepository(db).UserIDsByRoleIDs(ctx, []int64{7, 8})

		require.NoError(t, err)
		assert.Equal(t, []int64{11, 12}, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user ids lookup error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`FROM "user_roles"`).WillReturnError(errors.New("pluck error"))
		_, err := NewUserAccessRepository(db).UserIDsByRoleIDs(ctx, []int64{7})
		require.EqualError(t, err, "pluck error")
	})

	t.Run("revoke tokens marks every token of the users", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens" SET "is_revoked"=\$1,"updated_at"=\$2 WHERE user_id IN \(\$3,\$4\)`).
			WithArgs(true, sqlmock.AnyArg(), int64(11), int64(12)).
			WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()

		require.NoError(t, NewUserAccessRepository(db).RevokeTokens(ctx, []int64{11, 12}))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("revoke error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens"`).WillReturnError(errors.New("update error"))
		mock.ExpectRollback()
		require.EqualError(t, NewUserAccessRepository(db).RevokeTokens(ctx, []int64{11}), "update error")
	})

	t.Run("identity subs skip empty subs", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT "sub" FROM "user_identities" WHERE user_id IN \(\$1,\$2\) AND sub <> ''`).
			WithArgs(int64(11), int64(12)).
			WillReturnRows(sqlmock.NewRows([]string{"sub"}).AddRow("sub-11").AddRow("sub-12"))

		got, err := NewUserAccessRepository(db).IdentitySubs(ctx, []int64{11, 12})

		require.NoError(t, err)
		assert.Equal(t, []string{"sub-11", "sub-12"}, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity subs error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`FROM "user_identities"`).WillReturnError(errors.New("sub error"))
		_, err := NewUserAccessRepository(db).IdentitySubs(ctx, []int64{11})
		require.EqualError(t, err, "sub error")
	})
}
