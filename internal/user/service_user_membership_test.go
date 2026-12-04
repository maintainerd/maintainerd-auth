package user

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TEN-009: a same-email row in the target tenant is adopted only when it is
// active and has verified the address; an unverified self-registration is a
// conflict, never silently made the member.
func TestUserService_EnsureUserInTenant_AdoptsOnlyVerifiedSameEmailRow(t *testing.T) {
	source := &User{UserID: 1, UserUUID: uuid.New(), Email: "a@x.com", Username: "alice"}
	for _, tc := range []struct {
		name     string
		existing *User
		wantID   int64
	}{
		{"verified active row is adopted", &User{UserID: 9, IsEmailVerified: true, Status: "active"}, 9},
		{"unverified row is refused", &User{UserID: 9, IsEmailVerified: false, Status: "active"}, 0},
		{"inactive row is refused", &User{UserID: 9, IsEmailVerified: true, Status: "pending"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			userRepo := &mockUserRepo{
				findByUUIDFn:             func(any, ...string) (*User, error) { return source, nil },
				findByEmailAndTenantIDFn: func(string, int64) (*User, error) { return tc.existing, nil },
			}
			_, svc := fullUserSvc(t, userRepo, &mockUserIdentityRepo{}, &mockUserRoleRepo{}, &mockRoleRepo{}, &mockTenantRepo{}, &mockIdentityProviderRepo{}, &mockClientRepo{})
			id, err := svc.EnsureUserInTenant(context.Background(), source.UserUUID, 7)
			if tc.wantID == 0 {
				require.Error(t, err)
				var conflict *apperror.ConflictError
				assert.ErrorAs(t, err, &conflict)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantID, id)
		})
	}
}

// MTN-006: the account root IT's platform operator gets in another tenant
// carries no password, so one credential never opens two tenants.
func TestUserService_EnsureUserInTenant_CopyHasNoPassword(t *testing.T) {
	hash := "$argon2id$secret"
	source := &User{UserID: 1, UserUUID: uuid.New(), Email: "op@root.test", Username: "op", Password: &hash, IsEmailVerified: true}
	var copied *User
	ur, ui, urr, rr, tr, idp, cr := defaultMocks()
	ur.findByUUIDFn = func(any, ...string) (*User, error) { return source, nil }
	ur.findByEmailAndTenantIDFn = func(string, int64) (*User, error) { return nil, nil }
	ur.createFn = func(u *User) (*User, error) { copied = u; u.UserID = 50; return u, nil }
	rr.findByNameAndTenantIDFn = func(string, int64) (*Role, error) { return &Role{RoleID: 3}, nil }
	_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
	mock.ExpectBegin()
	mock.ExpectQuery(`identity_providers`).WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id"}).AddRow(4))
	mock.ExpectQuery(`clients`).WillReturnRows(sqlmock.NewRows([]string{"client_id"}).AddRow(5))
	mock.ExpectQuery(`profiles`).WillReturnRows(sqlmock.NewRows([]string{"profile_id"}))
	mock.ExpectCommit()

	id, err := svc.EnsureUserInTenant(context.Background(), source.UserUUID, 7)

	require.NoError(t, err)
	assert.Equal(t, int64(50), id)
	require.NotNil(t, copied)
	assert.Nil(t, copied.Password, "the root password hash is not copied")
	assert.Equal(t, int64(7), copied.TenantID)
}

// TEN-002: tenant:member:create is held by every tenant's super-admin, so the
// candidate list (the system tenant's users, i.e. the platform operators) must
// be refused to any caller outside the system tenant.
func TestUserService_ListMembershipCandidates_SystemTenantOnly(t *testing.T) {
	const systemTenantID int64 = 1
	callerIn := func(tenantID int64) context.Context {
		ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: tenantID}})
		return middleware.WithCrossTenantPolicy(ctx, middleware.FixedCrossTenantPolicy{RootID: systemTenantID}, false)
	}

	newSvc := func(listed *bool) UserService {
		userRepo, uiRepo, urRepo, roleRepo, tenantRepo, idpRepo, clientRepo := defaultMocks()
		tenantRepo.findSystemFn = func() (*Tenant, error) { return &Tenant{TenantID: systemTenantID, IsSystem: true}, nil }
		userRepo.findPaginatedFn = func(f UserRepositoryGetFilter) (*PaginationResult[User], error) {
			*listed = true
			require.NotNil(t, f.TenantID)
			assert.Equal(t, systemTenantID, *f.TenantID)
			return &PaginationResult[User]{Data: []User{{Username: "op"}}, Total: 1}, nil
		}
		_, svc := fullUserSvc(t, userRepo, uiRepo, urRepo, roleRepo, tenantRepo, idpRepo, clientRepo)
		return svc
	}

	t.Run("caller in a regular tenant is forbidden", func(t *testing.T) {
		listed := false
		_, _, err := newSvc(&listed).ListMembershipCandidates(callerIn(42), nil, 1, 10)
		require.Error(t, err)
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
		assert.False(t, listed, "the system tenant's users must not be queried for a regular-tenant caller")
	})

	t.Run("caller in the system tenant gets the candidates", func(t *testing.T) {
		listed := false
		out, total, err := newSvc(&listed).ListMembershipCandidates(callerIn(systemTenantID), nil, 1, 10)
		require.NoError(t, err)
		assert.True(t, listed)
		assert.Equal(t, int64(1), total)
		require.Len(t, out, 1)
		assert.Equal(t, "op", out[0].Username)
	})
}
