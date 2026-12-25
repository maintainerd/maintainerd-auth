package iam

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeUserAccess is the user domain's side of an access change.
type fakeUserAccess struct {
	usersByRole map[int64][]int64
	subs        []string
	roleErr     error
	revokeErr   error
	subsErr     error
	revoked     [][]int64
}

func (f *fakeUserAccess) UserIDsByRoleIDs(_ context.Context, roleIDs []int64) ([]int64, error) {
	var out []int64
	for _, id := range roleIDs {
		out = append(out, f.usersByRole[id]...)
	}
	return out, f.roleErr
}

func (f *fakeUserAccess) RevokeTokens(_ context.Context, userIDs []int64) error {
	f.revoked = append(f.revoked, userIDs)
	return f.revokeErr
}

func (f *fakeUserAccess) IdentitySubs(context.Context, []int64) ([]string, error) {
	return f.subs, f.subsErr
}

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
	db, _ := newMockGormDB(t)
	cacheInvalidator := &recordingInvalidator{}
	sets := &countingPolicySets{}
	users := &fakeUserAccess{usersByRole: map[int64][]int64{7: {11, 12}}, subs: []string{"sub-11", "sub-12"}}
	invalidator := NewDBAuthorizationTokenInvalidator(db, users, cacheInvalidator, sets)

	require.NoError(t, invalidator.InvalidateRoleChange(context.Background(), 7))
	assert.Equal(t, [][]int64{{11, 12}}, users.revoked)
	assert.ElementsMatch(t, []string{"sub-11", "sub-12"}, cacheInvalidator.subs)
	assert.Equal(t, 1, sets.n, "role permissions feed users' PDP policy sets (IAM-029)")

	require.NoError(t, invalidator.InvalidateRoleChange(context.Background()))
	assert.Equal(t, 1, sets.n, "no role, nothing to retire")
}

func TestDBAuthorizationTokenInvalidator_EdgeCases(t *testing.T) {
	t.Run("constructor uses nop invalidator when nil", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		got := NewDBAuthorizationTokenInvalidator(db, nil, nil, nil)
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
		invalidator = &dbAuthorizationTokenInvalidator{db: db, users: &fakeUserAccess{}}
		require.NoError(t, invalidator.InvalidateRoleChange(context.Background()))
	})

	t.Run("role lookup error is returned", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		users := &fakeUserAccess{roleErr: errors.New("pluck error")}
		invalidator := NewDBAuthorizationTokenInvalidator(db, users, nil, nil)

		err := invalidator.InvalidateRoleChange(context.Background(), 7)

		require.Error(t, err)
		assert.Empty(t, users.revoked)
	})

	t.Run("permission lookup error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := NewDBAuthorizationTokenInvalidator(db, &fakeUserAccess{}, nil, nil)
		mock.ExpectQuery(`SELECT DISTINCT "role_id" FROM "role_permissions".*`).
			WillReturnError(errors.New("pluck error"))

		err := invalidator.InvalidatePermissionChange(context.Background(), 9)

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("permission change with no roles is noop after lookup", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		invalidator := NewDBAuthorizationTokenInvalidator(db, &fakeUserAccess{}, nil, nil)
		mock.ExpectQuery(`SELECT DISTINCT "role_id" FROM "role_permissions".*`).
			WillReturnRows(sqlmock.NewRows([]string{"role_id"}))

		require.NoError(t, invalidator.InvalidatePermissionChange(context.Background(), 9))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("invalidate users update error is returned", func(t *testing.T) {
		invalidator := &dbAuthorizationTokenInvalidator{users: &fakeUserAccess{revokeErr: errors.New("update error")}, cacheInvalidator: &recordingInvalidator{}}

		err := invalidator.invalidateUsers(context.Background(), []int64{11})

		require.Error(t, err)
	})

	t.Run("invalidate users with empty users is noop", func(t *testing.T) {
		users := &fakeUserAccess{}
		invalidator := &dbAuthorizationTokenInvalidator{users: users, cacheInvalidator: &recordingInvalidator{}}

		require.NoError(t, invalidator.invalidateUsers(context.Background(), nil))
		assert.Empty(t, users.revoked)
	})

	t.Run("invalidate users sub lookup error is returned", func(t *testing.T) {
		invalidator := &dbAuthorizationTokenInvalidator{users: &fakeUserAccess{subsErr: errors.New("sub error")}, cacheInvalidator: &recordingInvalidator{}}

		err := invalidator.invalidateUsers(context.Background(), []int64{11})

		require.Error(t, err)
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
		users := &fakeUserAccess{}
		cacheInvalidator := &recordingInvalidator{}
		require.NoError(t, NewDBAuthorizationTokenInvalidator(nil, users, cacheInvalidator, nil).InvalidateUsers(context.Background()))
		assert.Empty(t, cacheInvalidator.subs)
		assert.Empty(t, users.revoked)
	})

	t.Run("revokes the users' tokens and clears their cached context", func(t *testing.T) {
		users := &fakeUserAccess{subs: []string{"sub-11", "sub-12"}}
		cacheInvalidator := &recordingInvalidator{}

		require.NoError(t, NewDBAuthorizationTokenInvalidator(nil, users, cacheInvalidator, nil).InvalidateUsers(context.Background(), 11, 12))
		assert.Equal(t, [][]int64{{11, 12}}, users.revoked)
		assert.ElementsMatch(t, []string{"sub-11", "sub-12"}, cacheInvalidator.subs)
	})

	t.Run("revocation error is returned and no cache is cleared", func(t *testing.T) {
		users := &fakeUserAccess{revokeErr: errors.New("update error"), subs: []string{"sub-11"}}
		cacheInvalidator := &recordingInvalidator{}

		err := NewDBAuthorizationTokenInvalidator(nil, users, cacheInvalidator, nil).InvalidateUsers(context.Background(), 11)
		require.EqualError(t, err, "update error")
		assert.Empty(t, cacheInvalidator.subs)
	})
}

func TestDBAuthorizationTokenInvalidator_InvalidatePolicySets(t *testing.T) {
	t.Run("forwards to the PDP's policy-set invalidator", func(t *testing.T) {
		sets := &countingPolicySets{}
		NewDBAuthorizationTokenInvalidator(nil, nil, nil, sets).InvalidatePolicySets(context.Background())
		assert.Equal(t, 1, sets.n)
	})

	t.Run("nil receiver and unwired invalidator are noops", func(t *testing.T) {
		var nilInv *dbAuthorizationTokenInvalidator
		assert.NotPanics(t, func() { nilInv.InvalidatePolicySets(context.Background()) })
		assert.NotPanics(t, func() {
			NewDBAuthorizationTokenInvalidator(nil, nil, nil, nil).InvalidatePolicySets(context.Background())
		})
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

		err := NewDBAuthorizationTokenInvalidator(db, &fakeUserAccess{}, cacheInvalidator, nil).InvalidateAPIChange(context.Background(), 4)
		require.EqualError(t, err, "pluck error")
		assert.Empty(t, cacheInvalidator.subs)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
