package user

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUserService_GetUserIdentities(t *testing.T) {
	uid := uuid.New()
	tenantID := int64(1)
	filter := GetUserIdentitiesFilter{Page: 1, Limit: 10}

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("FindByUUID db error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, errors.New("db error") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "access denied")
	})

	t.Run("FindUserIdentitiesPaginated error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(1, tenantID), nil }
		ui.findUserIdentitiesPaginatedFn = func(_ GetUserIdentitiesFilter) (*PaginationResult[UserIdentity], error) {
			return nil, errors.New("ident err")
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ident err")
	})

	// An identity is reported with the PROVIDER that issued it — never with a
	// client. Applications are not owners of an identity (migration 030).
	t.Run("success with identity provider loaded", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		idpUUID := uuid.New()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(1, tenantID), nil }
		ui.findUserIdentitiesPaginatedFn = func(_ GetUserIdentitiesFilter) (*PaginationResult[UserIdentity], error) {
			return &PaginationResult[UserIdentity]{
				Data:  []UserIdentity{{UserIdentityUUID: uuid.New(), IdentityProviderID: 5, Provider: "default"}},
				Total: 1,
			}, nil
		}
		idp.findByIDFn = func(_ any, _ ...string) (*IdentityProvider, error) {
			return &IdentityProvider{IdentityProviderID: 5, TenantID: tenantID, IdentityProviderUUID: idpUUID, Name: "Built-in"}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.NoError(t, err)
		assert.Len(t, res, 1)
		require.NotNil(t, res[0].IdentityProviderUUID)
		assert.Equal(t, idpUUID, *res[0].IdentityProviderUUID)
		assert.Equal(t, "Built-in", res[0].IdentityProviderName)
	})

	// Cross-tenant leak guard: a provider row belonging to another tenant is
	// dropped rather than surfaced, even though the identity references it.
	t.Run("provider from another tenant is not surfaced", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(1, tenantID), nil }
		ui.findUserIdentitiesPaginatedFn = func(_ GetUserIdentitiesFilter) (*PaginationResult[UserIdentity], error) {
			return &PaginationResult[UserIdentity]{
				Data:  []UserIdentity{{UserIdentityUUID: uuid.New(), IdentityProviderID: 5}},
				Total: 1,
			}, nil
		}
		idp.findByIDFn = func(_ any, _ ...string) (*IdentityProvider, error) {
			return &IdentityProvider{IdentityProviderID: 5, TenantID: tenantID + 1, Name: "Other tenant"}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.NoError(t, err)
		assert.Len(t, res, 1)
		assert.Nil(t, res[0].IdentityProviderUUID)
		assert.Empty(t, res[0].IdentityProviderName)
	})

	t.Run("FindByID error → provider nil", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(1, tenantID), nil }
		ui.findUserIdentitiesPaginatedFn = func(_ GetUserIdentitiesFilter) (*PaginationResult[UserIdentity], error) {
			return &PaginationResult[UserIdentity]{
				Data:  []UserIdentity{{UserIdentityUUID: uuid.New(), IdentityProviderID: 5}},
				Total: 1,
			}, nil
		}
		idp.findByIDFn = func(_ any, _ ...string) (*IdentityProvider, error) { return nil, errors.New("find err") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, _, err := svc.GetUserIdentities(context.Background(), uid, tenantID, filter)
		require.NoError(t, err)
		assert.Nil(t, res[0].IdentityProviderUUID)
	})
}

func TestUserService_FindBySubAndClientID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findBySubAndClientIDFn = func(string, string) (*User, error) {
			return &User{UserUUID: uuid.New(), Status: shared.StatusActive}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		user, err := svc.FindBySubAndClientID(context.Background(), "sub1", "client1")
		require.NoError(t, err)
		assert.NotNil(t, user)
	})

	// This used to assert that ANY resolved row was returned regardless of
	// users.status — the fixture above did not even set a status. That was the
	// bug: nothing on the request path read the column back, so deactivating or
	// suspending an account left its access token working until expiry and its
	// refresh token minting replacements forever. The middleware turns nil into
	// 401, so a disabled user now stops being served on the next request.
	for _, status := range []string{shared.StatusInactive, shared.StatusSuspended, shared.StatusPending, ""} {
		t.Run("non-active status resolves to nil: "+status, func(t *testing.T) {
			ur, ui, urr, rr, tr, idp, cr := defaultMocks()
			ur.findBySubAndClientIDFn = func(string, string) (*User, error) {
				return &User{UserUUID: uuid.New(), Status: status}, nil
			}
			_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
			user, err := svc.FindBySubAndClientID(context.Background(), "sub1", "client1")
			require.NoError(t, err)
			assert.Nil(t, user)
		})
	}

	t.Run("FindByUserID applies the same status gate", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByIDFn = func(any, ...string) (*User, error) {
			return &User{UserUUID: uuid.New(), Status: shared.StatusSuspended}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		user, err := svc.FindByUserID(context.Background(), 7)
		require.NoError(t, err)
		assert.Nil(t, user, "the federated/multi-issuer path must not admit a suspended user either")
	})

	t.Run("repo error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findBySubAndClientIDFn = func(string, string) (*User, error) {
			return nil, errors.New("db error")
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		user, err := svc.FindBySubAndClientID(context.Background(), "sub1", "client1")
		require.Error(t, err)
		assert.Nil(t, user)
	})
}

func TestUserService_AdminLinkIdentity(t *testing.T) {
	targetUUID := uuid.New()
	actorUUID := uuid.New()
	idpUUID := uuid.New()

	t.Run("blank sub is rejected", func(t *testing.T) {
		_, svc := adminUserSvc(t, &mockUserRepo{}, &mockUserIdentityRepo{}, nil)
		_, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, "   ", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sub is required")
	})

	t.Run("user not found", func(t *testing.T) {
		ur := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil }}
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, nil)
		_, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, "sub-1", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	// A provider belonging to another tenant reads as missing, not forbidden, so
	// the endpoint cannot be used to enumerate other tenants' providers.
	t.Run("unknown or cross-tenant provider reads as not found", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, nil)
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).WillReturnError(gorm.ErrRecordNotFound)
		_, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, "sub-1", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity provider not found")
	})

	t.Run("a deactivated provider cannot be linked", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, nil)
		expectProviderLookup(mock, 5, idpUUID, shared.StatusInactive)
		_, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, "sub-1", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not active")
	})

	// The uniqueness constraint is (tenant_id, sub), so a sub already linked
	// anywhere in the tenant is a conflict — even under a different provider slug.
	t.Run("a sub already linked to another user is a conflict, never a move", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, nil)
		expectProviderLookup(mock, 5, idpUUID, shared.StatusActive)
		mock.ExpectQuery(`SELECT \* FROM "user_identities"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_identity_id", "user_id", "tenant_id", "sub"}).
				AddRow(int64(7), int64(4242), int64(1), "sub-1"))
		_, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, "sub-1", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already linked to another user")
	})

	t.Run("an unreadable existing-link check fails closed", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, nil)
		expectProviderLookup(mock, 5, idpUUID, shared.StatusActive)
		mock.ExpectQuery(`SELECT \* FROM "user_identities"`).WillReturnError(errors.New("db down"))
		_, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, "sub-1", actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to check existing identity links")
	})

	t.Run("success links the identity to the target user", func(t *testing.T) {
		ur := &mockUserRepo{}
		target := adminTargetUser()
		adminTargetAndActor(ur, target)
		var created *UserIdentity
		ui := &mockUserIdentityRepo{createFn: func(e *UserIdentity) (*UserIdentity, error) {
			created = e
			e.UserIdentityUUID = uuid.New()
			return e, nil
		}}
		mock, svc := adminUserSvc(t, ur, ui, nil)
		expectProviderLookup(mock, 5, idpUUID, shared.StatusActive)
		mock.ExpectQuery(`SELECT \* FROM "user_identities"`).WillReturnError(gorm.ErrRecordNotFound)

		res, err := svc.AdminLinkIdentity(context.Background(), targetUUID, 1, idpUUID, " sub-1 ", actorUUID)
		require.NoError(t, err)
		require.NotNil(t, res)
		require.NotNil(t, created)
		assert.Equal(t, target.UserID, created.UserID)
		assert.Equal(t, int64(5), created.IdentityProviderID)
		assert.Equal(t, "google", created.Provider)
		assert.Equal(t, "sub-1", created.Sub, "the sub must be trimmed before it reaches the unique index")
		assert.Equal(t, "google", res.Provider)
	})
}
