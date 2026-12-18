package iam

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingInvalidator struct {
	subs []string
}

func (r *recordingInvalidator) InvalidateUserAll(_ context.Context, sub string) {
	r.subs = append(r.subs, sub)
}

func (r *recordingInvalidator) InvalidateUser(context.Context, string, string) {}
func (r *recordingInvalidator) InvalidateAllUsers(context.Context)             {}
func (r *recordingInvalidator) InvalidateTenant(context.Context, int64)        {}

func TestDBAuthorizationTokenInvalidator_InvalidateRoleChange(t *testing.T) {
	db, mock := newMockGormDB(t)
	cacheInvalidator := &recordingInvalidator{}
	sets := &countingPolicySets{}
	invalidator := NewDBAuthorizationTokenInvalidator(db, cacheInvalidator, sets)

	mock.ExpectQuery(`SELECT DISTINCT "user_id" FROM "user_roles" WHERE role_id IN \(\$1\)`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(int64(11)).AddRow(int64(12)))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "user_tokens" SET "is_revoked"=\$1 WHERE user_id IN \(\$2,\$3\)`).
		WithArgs(true, int64(11), int64(12)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT DISTINCT "sub" FROM "user_identities" WHERE user_id IN \(\$1,\$2\) AND sub <> ''`).
		WithArgs(int64(11), int64(12)).
		WillReturnRows(sqlmock.NewRows([]string{"sub"}).AddRow("sub-11").AddRow("sub-12"))

	require.NoError(t, invalidator.InvalidateRoleChange(context.Background(), 7))
	assert.ElementsMatch(t, []string{"sub-11", "sub-12"}, cacheInvalidator.subs)
	assert.Equal(t, 1, sets.n, "role permissions feed users' PDP policy sets (IAM-029)")
	assert.NoError(t, mock.ExpectationsWereMet())

	require.NoError(t, invalidator.InvalidateRoleChange(context.Background()))
	assert.Equal(t, 1, sets.n, "no role, nothing to retire")
}

func TestDBAuthorizationTokenInvalidator_EdgeCases(t *testing.T) {
	t.Run("constructor uses nop invalidator when nil", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		got := NewDBAuthorizationTokenInvalidator(db, nil, nil)
		assert.NotNil(t, got)
	})

	t.Run("nil receiver db and empty role IDs are noops", func(t *testing.T) {
		var invalidator *dbAuthorizationTokenInvalidator
		require.NoError(t, invalidator.InvalidateRoleChange(context.Background(), 1))
		require.NoError(t, invalidator.InvalidatePermissionChange(context.Background(), 1))

		invalidator = &dbAuthorizationTokenInvalidator{}
		require.NoError(t, invalidator.InvalidateRoleChange(context.Background(), 1))
		require.NoError(t, invalidator.InvalidatePermissionChange(context.Background(), 1))
		db, _ := newMockGormDB(t)
		invalidator = &dbAuthorizationTokenInvalidator{db: db}
		require.NoError(t, invalidator.InvalidateRoleChange(context.Background()))
	})

	t.Run("role lookup error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := NewDBAuthorizationTokenInvalidator(db, nil, nil)
		mock.ExpectQuery(`SELECT DISTINCT "user_id" FROM "user_roles".*`).
			WillReturnError(errors.New("pluck error"))

		err := invalidator.InvalidateRoleChange(context.Background(), 7)

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("permission lookup error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := NewDBAuthorizationTokenInvalidator(db, nil, nil)
		mock.ExpectQuery(`SELECT DISTINCT "role_id" FROM "role_permissions".*`).
			WillReturnError(errors.New("pluck error"))

		err := invalidator.InvalidatePermissionChange(context.Background(), 9)

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("permission change with no roles is noop after lookup", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := NewDBAuthorizationTokenInvalidator(db, nil, nil)
		mock.ExpectQuery(`SELECT DISTINCT "role_id" FROM "role_permissions".*`).
			WillReturnRows(sqlmock.NewRows([]string{"role_id"}))

		require.NoError(t, invalidator.InvalidatePermissionChange(context.Background(), 9))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invalidate users update error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := &dbAuthorizationTokenInvalidator{db: db, cacheInvalidator: &recordingInvalidator{}}
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens".*`).WillReturnError(errors.New("update error"))
		mock.ExpectRollback()

		err := invalidator.invalidateUsers(context.Background(), []int64{11})

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invalidate users with empty users is noop", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		invalidator := &dbAuthorizationTokenInvalidator{db: db, cacheInvalidator: &recordingInvalidator{}}

		require.NoError(t, invalidator.invalidateUsers(context.Background(), nil))
	})

	t.Run("invalidate users sub lookup error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := &dbAuthorizationTokenInvalidator{db: db, cacheInvalidator: &recordingInvalidator{}}
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens".*`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		mock.ExpectQuery(`SELECT DISTINCT "sub" FROM "user_identities".*`).WillReturnError(errors.New("sub error"))

		err := invalidator.invalidateUsers(context.Background(), []int64{11})

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// countingPolicySets counts PolicySetInvalidator calls.
type countingPolicySets struct{ n int }

func (c *countingPolicySets) InvalidatePolicySets(context.Context) { c.n++ }

func TestNoopAuthorizationTokenInvalidator(t *testing.T) {
	var inv AuthorizationTokenInvalidator = noopAuthorizationTokenInvalidator{}
	t.Run("every method succeeds without effect", func(t *testing.T) {
		require.NoError(t, inv.InvalidateRoleChange(context.Background(), 1))
		require.NoError(t, inv.InvalidatePermissionChange(context.Background(), 1))
		require.NoError(t, inv.InvalidateAPIChange(context.Background(), 1))
		require.NoError(t, inv.InvalidateUsers(context.Background(), 1, 2))
		assert.NotPanics(t, func() { inv.InvalidatePolicySets(context.Background()) })
	})
}

func TestDBAuthorizationTokenInvalidator_InvalidateUsers(t *testing.T) {
	t.Run("nil receiver and nil db are noops", func(t *testing.T) {
		var nilInv *dbAuthorizationTokenInvalidator
		require.NoError(t, nilInv.InvalidateUsers(context.Background(), 11))
		require.NoError(t, (&dbAuthorizationTokenInvalidator{}).InvalidateUsers(context.Background(), 11))
	})

	t.Run("no users touches nothing", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		cacheInvalidator := &recordingInvalidator{}
		require.NoError(t, NewDBAuthorizationTokenInvalidator(db, cacheInvalidator, nil).InvalidateUsers(context.Background()))
		assert.Empty(t, cacheInvalidator.subs)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("revokes the users' tokens and clears their cached context", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		cacheInvalidator := &recordingInvalidator{}
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens" SET "is_revoked"=\$1 WHERE user_id IN \(\$2,\$3\)`).
			WithArgs(true, int64(11), int64(12)).
			WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		mock.ExpectQuery(`SELECT DISTINCT "sub" FROM "user_identities" WHERE user_id IN \(\$1,\$2\) AND sub <> ''`).
			WithArgs(int64(11), int64(12)).
			WillReturnRows(sqlmock.NewRows([]string{"sub"}).AddRow("sub-11").AddRow("sub-12"))

		require.NoError(t, NewDBAuthorizationTokenInvalidator(db, cacheInvalidator, nil).InvalidateUsers(context.Background(), 11, 12))
		assert.ElementsMatch(t, []string{"sub-11", "sub-12"}, cacheInvalidator.subs)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("revocation error is returned and no cache is cleared", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		cacheInvalidator := &recordingInvalidator{}
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens".*`).WillReturnError(errors.New("update error"))
		mock.ExpectRollback()

		err := NewDBAuthorizationTokenInvalidator(db, cacheInvalidator, nil).InvalidateUsers(context.Background(), 11)
		require.EqualError(t, err, "update error")
		assert.Empty(t, cacheInvalidator.subs)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDBAuthorizationTokenInvalidator_InvalidatePolicySets(t *testing.T) {
	t.Run("forwards to the PDP's policy-set invalidator", func(t *testing.T) {
		sets := &countingPolicySets{}
		NewDBAuthorizationTokenInvalidator(nil, nil, sets).InvalidatePolicySets(context.Background())
		assert.Equal(t, 1, sets.n)
	})

	t.Run("nil receiver and unwired invalidator are noops", func(t *testing.T) {
		var nilInv *dbAuthorizationTokenInvalidator
		assert.NotPanics(t, func() { nilInv.InvalidatePolicySets(context.Background()) })
		assert.NotPanics(t, func() { NewDBAuthorizationTokenInvalidator(nil, nil, nil).InvalidatePolicySets(context.Background()) })
	})
}

func TestDBAuthorizationTokenInvalidator_InvalidateAPIChange_Errors(t *testing.T) {
	t.Run("nil db is a noop", func(t *testing.T) {
		require.NoError(t, (&dbAuthorizationTokenInvalidator{}).InvalidateAPIChange(context.Background(), 4))
	})

	t.Run("role lookup error is returned and no token is revoked", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		cacheInvalidator := &recordingInvalidator{}
		mock.ExpectQuery(`SELECT DISTINCT "role_permissions"."role_id" FROM "role_permissions".*`).
			WillReturnError(errors.New("pluck error"))

		err := NewDBAuthorizationTokenInvalidator(db, cacheInvalidator, nil).InvalidateAPIChange(context.Background(), 4)
		require.EqualError(t, err, "pluck error")
		assert.Empty(t, cacheInvalidator.subs)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
