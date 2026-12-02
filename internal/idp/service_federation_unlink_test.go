package idp

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-035: a JIT user has no password, so unlinking their only external
// identity used to leave an account nobody could sign in to.
func TestFederationService_UnlinkIdentity_KeepsASignInMethod(t *testing.T) {
	const userID = int64(5)
	google := UserIdentity{UserIdentityID: 20, UserIdentityUUID: uuid.New(), TenantID: 1, IdentityProviderID: 7, Provider: "google", UserID: userID}
	github := UserIdentity{UserIdentityID: 21, UserIdentityUUID: uuid.New(), TenantID: 1, IdentityProviderID: 8, Provider: "github", UserID: userID}
	builtin := UserIdentity{UserIdentityID: 19, UserIdentityUUID: uuid.New(), TenantID: 1, IdentityProviderID: 1, Provider: "maintainerd", UserID: userID}
	hash := "hash"

	newSvc := func(t *testing.T, password *string, identities ...UserIdentity) (*federationService, *bool) {
		deleted := false
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		return &federationService{
			db: gdb,
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByUserIDFn: func(int64) ([]UserIdentity, error) { return identities, nil },
				deleteByIDFn:   func(any) error { deleted = true; return nil },
			},
			userRepo: &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: userID, Password: password}, nil
			}},
			idpRepo: &mockIdentityProviderRepo{findSystemByTenantIDFn: func(int64) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, IsSystem: true}, nil
			}},
			authEventService: &mockAuthEventService{},
		}, &deleted
	}

	t.Run("password-less user cannot unlink their only external identity", func(t *testing.T) {
		svc, deleted := newSvc(t, nil, builtin, google)
		err := svc.UnlinkIdentity(context.Background(), userID, google.UserIdentityUUID.String())
		var verr *apperror.ValidationError
		require.ErrorAs(t, err, &verr)
		assert.Contains(t, err.Error(), "Forgot password")
		assert.False(t, *deleted)
	})

	t.Run("a password is enough", func(t *testing.T) {
		svc, deleted := newSvc(t, &hash, builtin, google)
		require.NoError(t, svc.UnlinkIdentity(context.Background(), userID, google.UserIdentityUUID.String()))
		assert.True(t, *deleted)
	})

	t.Run("another external identity is enough", func(t *testing.T) {
		svc, deleted := newSvc(t, nil, builtin, google, github)
		require.NoError(t, svc.UnlinkIdentity(context.Background(), userID, google.UserIdentityUUID.String()))
		assert.True(t, *deleted)
	})
}
