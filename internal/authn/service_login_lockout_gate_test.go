package authn

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keyedLockoutRepo reports a lock for the listed identifiers only and records
// every failure write.
type keyedLockoutRepo struct {
	locked   map[string]bool
	recorded []string
}

func (m *keyedLockoutRepo) RecordFailure(_ context.Context, _ int64, id, _ string, _ LockoutRules) (LockoutResult, error) {
	m.recorded = append(m.recorded, id)
	return LockoutResult{}, nil
}
func (m *keyedLockoutRepo) IsLocked(_ context.Context, _ int64, id string) (bool, error) {
	return m.locked[id], nil
}
func (m *keyedLockoutRepo) ClearLockout(context.Context, int64, string) error     { return nil }
func (m *keyedLockoutRepo) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }
func (m *keyedLockoutRepo) ResetExpiredLockouts(_ context.Context) (int64, error) { return 0, nil }

// TST-001 case 1: the identifier as typed is checked before any lookup or
// password work, so a locked identifier is refused even with the CORRECT
// password, no transaction is opened, and nothing more is recorded against it.
func TestLoginPublic_LockedIdentifierRefusedBeforePasswordCheck(t *testing.T) {
	const password = "S3cur3P@ss!"
	initTestJWTKeysService(t)
	gormDB, mock := newMockGormDB(t) // no Begin expected: the gate is pre-transaction

	user := buildActiveUser(t, password)
	lockouts := &keyedLockoutRepo{locked: map[string]bool{"locked-typed-id": true}}
	svc := &loginService{
		db:                   gormDB,
		clientRepo:           &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }},
		userRepo:             &mockUserRepo{findByUsernameFn: func(string) (*User, error) { return user, nil }},
		userTokenRepo:        &mockUserTokenRepo{},
		userIdentityRepo:     &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-1"}, nil }},
		identityProviderRepo: &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) { return buildActiveIdentityProvider(), nil }},
		authEventService:     &mockAuthEventService{},
		minter:               jwt.Minter{},
		lockoutRepo:          lockouts,
	}

	resp, err := svc.LoginPublic(context.Background(), "locked-typed-id", password, strPtr("client-1"), nil)

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "temporarily locked")
	assert.Empty(t, lockouts.recorded)
	assert.NoError(t, mock.ExpectationsWereMet())
}
