package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The login MFA trigger reads the MFA flags from the account, so the view
// must carry them across the domain boundary in both directions.
func TestSignInAccountService_CarriesMFAFlags(t *testing.T) {
	enrolledAt := time.Unix(1_700_000_000, 0).UTC()
	tempExpiresAt := time.Unix(1_700_100_000, 0).UTC()
	var created *User
	repo := &mockUserRepo{
		findByIDFn: func(any, ...string) (*User, error) {
			return &User{UserID: 7, IsTOTPEnabled: true, IsWebAuthnEnabled: true,
				FirstMFAEnrolledAt: &enrolledAt, TemporaryPasswordExpiresAt: &tempExpiresAt}, nil
		},
		createFn: func(u *User) (*User, error) { created = u; return u, nil },
	}
	svc := NewSignInAccountService(repo)

	got, err := svc.FindByID(context.Background(), 7)
	require.NoError(t, err)
	assert.True(t, got.IsTOTPEnabled)
	assert.True(t, got.IsWebAuthnEnabled)
	assert.Equal(t, &enrolledAt, got.FirstMFAEnrolledAt)
	assert.Equal(t, &tempExpiresAt, got.TemporaryPasswordExpiresAt)

	_, err = svc.Create(context.Background(), &shared.UserAccount{IsTOTPEnabled: true, IsWebAuthnEnabled: true,
		FirstMFAEnrolledAt: &enrolledAt, TemporaryPasswordExpiresAt: &tempExpiresAt})
	require.NoError(t, err)
	assert.True(t, created.IsTOTPEnabled)
	assert.True(t, created.IsWebAuthnEnabled)
	assert.Equal(t, &enrolledAt, created.FirstMFAEnrolledAt)
	assert.Equal(t, &tempExpiresAt, created.TemporaryPasswordExpiresAt)
}

func TestSignInAccountService_NotFoundAndErrors(t *testing.T) {
	boom := errors.New("boom")
	svc := NewSignInAccountService(&mockUserRepo{
		findByIDFn: func(any, ...string) (*User, error) { return nil, nil },
		findRolesFn: func(int64) ([]Role, error) {
			return []Role{{RoleID: 1, TenantID: 2, Name: shared.RoleSuperAdmin}}, nil
		},
		updateByIDFn: func(any, any) (*User, error) { return nil, boom },
	})

	got, err := svc.FindByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Nil(t, got, "a missing user stays nil, not a zero account")

	created, err := svc.Create(context.Background(), nil)
	require.NoError(t, err)
	assert.Nil(t, created)

	roles, err := svc.FindRoles(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, []shared.RoleRef{{RoleID: 1, TenantID: 2, Name: shared.RoleSuperAdmin}}, roles)

	assert.ErrorIs(t, svc.UpdateByID(context.Background(), 1, map[string]any{"status": "x"}), boom)
}
