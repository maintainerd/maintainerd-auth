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
	svc := NewSignInAccountService(repo, &mockUserIdentityRepo{})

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
	}, &mockUserIdentityRepo{})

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

// mfa loads the tenant's MFA policy from the lowest tenant the user holds an
// identity in, as its old ORDER BY tenant_id LIMIT 1 read did.
func TestSignInAccountService_FirstIdentityTenantID(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name       string
		identities []UserIdentity
		err        error
		want       int64
	}{
		{name: "lowest tenant wins", identities: []UserIdentity{{TenantID: 9}, {TenantID: 3}, {TenantID: 5}}, want: 3},
		{name: "one identity", identities: []UserIdentity{{TenantID: 4}}, want: 4},
		{name: "no identity", want: 0},
		{name: "read error", err: boom, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked int64
			svc := NewSignInAccountService(&mockUserRepo{}, &mockUserIdentityRepo{
				findByUserIDFn: func(userID int64) ([]UserIdentity, error) { asked = userID; return tt.identities, tt.err },
			})
			got, err := svc.FirstIdentityTenantID(context.Background(), 42)
			assert.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, int64(42), asked)
		})
	}
}
