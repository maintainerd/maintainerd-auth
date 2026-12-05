package idp

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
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
			audit: noopAudit(t),
			db:    gdb,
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

func TestFederationService_UnlinkIdentity(t *testing.T) {
	identUUID := uuid.New()
	userID := int64(1)
	// The user can still sign in with a password, so unlinking is allowed.
	withPassword := &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
		pw := "hash"
		return &User{UserID: userID, Password: &pw}, nil
	}}

	t.Run("FindByUserID error", func(t *testing.T) {
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return nil, errors.New("db error")
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity lookup failed")
	})

	t.Run("identity not found", func(t *testing.T) {
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{UserIdentityUUID: uuid.New()}}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity not found")
	})

	t.Run("built-in identity cannot be unlinked", func(t *testing.T) {
		defaultIdent := UserIdentity{
			UserIdentityID:   10,
			UserIdentityUUID: identUUID,
			Provider:         shared.ProviderMaintainerd,
			UserID:           userID,
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{defaultIdent}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "built-in identity")
	})

	t.Run("delete fails", func(t *testing.T) {
		extIdent := UserIdentity{
			UserIdentityID:   10,
			UserIdentityUUID: identUUID,
			Provider:         "google",
			UserID:           userID,
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{extIdent}, nil
			},
			deleteByIDFn: func(any) error { return errors.New("del err") },
		}
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			userRepo:         withPassword,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to unlink")
	})

	t.Run("success", func(t *testing.T) {
		extIdent := UserIdentity{
			UserIdentityID:   10,
			UserIdentityUUID: identUUID,
			Provider:         "google",
			UserID:           userID,
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{extIdent}, nil
			},
		}
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		rec, audit := testAudit(t)
		svc := &federationService{
			audit:            rec,
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			userRepo:         withPassword,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.NoError(t, err)

		// ARC-002: the service records the unlink, with no tenant, as the handler did.
		require.Len(t, audit.entries, 1)
		e := audit.entries[0]
		assert.Equal(t, "federated_identity.unlink", e.Action)
		assert.Equal(t, "federated_identity", e.ResourceType)
		assert.Equal(t, identUUID.String(), e.ResourceID)
		assert.Equal(t, int64(0), e.TenantID)
		assert.JSONEq(t, `{"before":{"id":"`+identUUID.String()+`"}}`, e.Changes)
	})

	// An EXTERNAL maintainerd federated identity (provider="maintainerd" but
	// linked to a non-system IdP) can be unlinked — the built-in guard must key
	// off the tenant's system IdP id, not the provider string.
	t.Run("external maintainerd federated identity is unlinkable", func(t *testing.T) {
		extIDPID := int64(2)
		extMaintainerd := UserIdentity{
			UserIdentityID:     10,
			UserIdentityUUID:   identUUID,
			Provider:           shared.ProviderMaintainerd,
			IdentityProviderID: extIDPID,
			TenantID:           1,
			UserID:             userID,
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{extMaintainerd}, nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			findSystemByTenantIDFn: func(int64) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, IsSystem: true, ProviderType: shared.IDPTypeSystem}, nil
			},
		}
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			userRepo:         withPassword,
			userIdentityRepo: identityRepo,
			idpRepo:          idpRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.NoError(t, err)
	})

	// The real built-in system identity (linked to the tenant's system IdP) must
	// never be unlinkable, decided by is_system — not the provider string.
	t.Run("built-in system identity cannot be unlinked (by is_system)", func(t *testing.T) {
		systemIDPID := int64(1)
		builtin := UserIdentity{
			UserIdentityID:     10,
			UserIdentityUUID:   identUUID,
			Provider:           shared.ProviderMaintainerd,
			IdentityProviderID: systemIDPID,
			TenantID:           1,
			UserID:             userID,
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{builtin}, nil
			},
		}
		idpRepo := &mockIdentityProviderRepo{
			findSystemByTenantIDFn: func(int64) (*IdentityProvider, error) {
				return &IdentityProvider{IdentityProviderID: 1, IsSystem: true, ProviderType: shared.IDPTypeSystem}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userIdentityRepo: identityRepo,
			idpRepo:          idpRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.UnlinkIdentity(context.Background(), userID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "built-in identity")
	})
}

func TestFederationService_AdminUnlinkIdentity(t *testing.T) {
	tenantID := int64(1)
	actorUserID := int64(42)
	targetUserID := int64(7)
	targetUserUUID := uuid.New()
	identUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil },
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("user lookup error", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) { return nil, errors.New("db error") },
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user lookup failed")
	})

	t.Run("cross-tenant target returns not found", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: 999}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("FindByUserID error", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: tenantID}, nil
			},
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) { return nil, errors.New("db error") },
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity lookup failed")
	})

	t.Run("identity not found", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: tenantID}, nil
			},
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{UserIdentityUUID: uuid.New(), TenantID: tenantID}}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity not found")
	})

	t.Run("identity belongs to another tenant returns not found", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: tenantID}, nil
			},
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{
					UserIdentityID:   10,
					UserIdentityUUID: identUUID,
					Provider:         "google",
					UserID:           targetUserID,
					TenantID:         999,
				}}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity not found")
	})

	t.Run("built-in identity cannot be unlinked", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: tenantID}, nil
			},
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{
					UserIdentityID:   10,
					UserIdentityUUID: identUUID,
					Provider:         shared.ProviderMaintainerd,
					UserID:           targetUserID,
					TenantID:         tenantID,
				}}, nil
			},
		}
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			userRepo:         userRepo,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "built-in identity")
	})

	t.Run("delete fails rolls back", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: tenantID}, nil
			},
		}
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{
					UserIdentityID:   10,
					UserIdentityUUID: identUUID,
					Provider:         "google",
					UserID:           targetUserID,
					TenantID:         tenantID,
				}}, nil
			},
			deleteByIDFn: func(any) error { return errors.New("del err") },
		}
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			userRepo:         userRepo,
			userIdentityRepo: identityRepo,
			authEventService: &mockAuthEventService{},
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to unlink")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success logs admin actor", func(t *testing.T) {
		userRepo := &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: targetUserID, UserUUID: targetUserUUID, TenantID: tenantID}, nil
			},
		}
		var deletedID any
		identityRepo := &mockFederationUserIdentityRepo{
			findByUserIDFn: func(int64) ([]UserIdentity, error) {
				return []UserIdentity{{
					UserIdentityID:   10,
					UserIdentityUUID: identUUID,
					Provider:         "google",
					UserID:           targetUserID,
					TenantID:         tenantID,
				}}, nil
			},
			deleteByIDFn: func(id any) error { deletedID = id; return nil },
		}
		var logged authevent.AuthEventInput
		authSvc := &mockAuthEventService{logFn: func(_ context.Context, in authevent.AuthEventInput) { logged = in }}
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := &federationService{
			audit:            noopAudit(t),
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			userRepo:         userRepo,
			userIdentityRepo: identityRepo,
			authEventService: authSvc,
		}
		err := svc.AdminUnlinkIdentity(context.Background(), tenantID, actorUserID, targetUserUUID, identUUID.String())
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
		assert.Equal(t, int64(10), deletedID)
		require.NotNil(t, logged.ActorUserID)
		assert.Equal(t, actorUserID, *logged.ActorUserID)
		require.NotNil(t, logged.Description)
		assert.Contains(t, *logged.Description, targetUserUUID.String())
	})
}
