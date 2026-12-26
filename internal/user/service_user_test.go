package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// helper: build a full UserService with all repos wired
// ---------------------------------------------------------------------------

func fullUserSvc(
	t *testing.T,
	userRepo *mockUserRepo,
	uiRepo *mockUserIdentityRepo,
	urRepo *mockUserRoleRepo,
	roleRepo *mockRoleRepo,
	tenantRepo *mockTenantIDs,
	idpRepo *mockProviders,
	clientRepo *mockClientRepo,
) (*gorm.DB, UserService) {
	t.Helper()
	db, _ := newMockGormDB(t)
	svc := mustUserService(UserServiceDeps{DB: db, UserRepo: userRepo, UserIdentityRepo: uiRepo, UserRoleRepo: urRepo, RoleRepo: roleRepo, Tenants: tenantRepo, Providers: idpRepo, ClientRepo: clientRepo, CacheInvalidator: cache.NopInvalidator{}})
	return db, svc
}

func fullUserSvcWithMock(
	t *testing.T,
	userRepo *mockUserRepo,
	uiRepo *mockUserIdentityRepo,
	urRepo *mockUserRoleRepo,
	roleRepo *mockRoleRepo,
	tenantRepo *mockTenantIDs,
	idpRepo *mockProviders,
	clientRepo *mockClientRepo,
) (*gorm.DB, sqlmock.Sqlmock, UserService) {
	t.Helper()
	db, mock := newMockGormDB(t)
	svc := mustUserService(UserServiceDeps{DB: db, UserRepo: userRepo, UserIdentityRepo: uiRepo, UserRoleRepo: urRepo, RoleRepo: roleRepo, Tenants: tenantRepo, Providers: idpRepo, ClientRepo: clientRepo, CacheInvalidator: cache.NopInvalidator{}})
	return db, mock, svc
}

func defaultMocks() (*mockUserRepo, *mockUserIdentityRepo, *mockUserRoleRepo, *mockRoleRepo, *mockTenantIDs, *mockProviders, *mockClientRepo) {
	return &mockUserRepo{}, &mockUserIdentityRepo{}, &mockUserRoleRepo{}, &mockRoleRepo{},
		&mockTenantIDs{}, &mockProviders{}, &mockClientRepo{}
}

// expectCredentialRevocation pins the UPDATE revokeLiveCredentials issues on the
// legacy user_tokens session rows; sessions and refresh tokens go through the
// owners' ports (recordingCredentialRevoker). Ordered expectations inside
// Begin/Commit are how the tests prove the eviction commits or rolls back WITH
// the status change, rather than on its own connection.
func expectCredentialRevocation(mock sqlmock.Sqlmock) {
	mock.ExpectExec(`UPDATE "user_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
}

// User with tenant access (tenantID=1) and default-tenant identity for ValidateTenantAccess
func userWithAccess(userID int64, tenantID int64) *User {
	return &User{
		UserID:   userID,
		UserUUID: uuid.New(),
		UserIdentities: []UserIdentity{{
			TenantID: tenantID,
			Tenant:   &Tenant{TenantID: tenantID, IsSystem: true},
		}},
	}
}

// ---------------------------------------------------------------------------
// Get
// ---------------------------------------------------------------------------

func TestUserService_Get(t *testing.T) {
	t.Run("invalid role UUID", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		bad := "not-a-uuid"
		_, err := svc.Get(context.Background(), UserServiceGetFilter{RoleUUID: &bad, TenantID: 1})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid role UUID")
	})

	t.Run("role not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		rid := uuid.New().String()
		_, err := svc.Get(context.Background(), UserServiceGetFilter{RoleUUID: &rid, TenantID: 1})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("FindPaginated error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findPaginatedFn = func(_ UserRepositoryGetFilter) (*PaginationResult[User], error) {
			return nil, errors.New("db error")
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.Get(context.Background(), UserServiceGetFilter{TenantID: 1})
		require.Error(t, err)
	})

	t.Run("success with role filter", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5}, nil
		}
		ur.findPaginatedFn = func(f UserRepositoryGetFilter) (*PaginationResult[User], error) {
			assert.NotNil(t, f.RoleID)
			return &PaginationResult[User]{Data: []User{{UserUUID: uuid.New()}}, Total: 1, Page: 1, Limit: 10, TotalPages: 1}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		rid := uuid.New().String()
		res, err := svc.Get(context.Background(), UserServiceGetFilter{RoleUUID: &rid, TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, int64(1), res.Total)
	})

	t.Run("success without role filter", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, err := svc.Get(context.Background(), UserServiceGetFilter{TenantID: 1})
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

	t.Run("invalid client UUID", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		bad := "not-a-uuid"
		_, err := svc.Get(context.Background(), UserServiceGetFilter{ClientUUID: &bad, TenantID: 1})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid client UUID")
	})

	t.Run("client not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		cr.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*Client, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		cid := uuid.New().String()
		_, err := svc.Get(context.Background(), UserServiceGetFilter{ClientUUID: &cid, TenantID: 1})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "client not found")
	})

	t.Run("with client filter success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		cr.findByUUIDAndTenantIDFn = func(_ uuid.UUID, _ int64) (*Client, error) {
			return &Client{ClientID: 5}, nil
		}
		ur.findPaginatedFn = func(f UserRepositoryGetFilter) (*PaginationResult[User], error) {
			assert.NotNil(t, f.ClientID)
			return &PaginationResult[User]{Data: []User{}, Total: 0, Page: 1, Limit: 10, TotalPages: 0}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		cid := uuid.New().String()
		res, err := svc.Get(context.Background(), UserServiceGetFilter{ClientUUID: &cid, TenantID: 1})
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ---------------------------------------------------------------------------
// GetByUUID
// ---------------------------------------------------------------------------

func TestUserService_GetByUUID(t *testing.T) {
	uid := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.GetByUUID(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("FindByUUID db error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, errors.New("db error") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.GetByUUID(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup failed")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.GetByUUID(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, err := svc.GetByUUID(context.Background(), uid, 1)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// The one admin-route tenant-isolation lookup used by the consent, trusted
// device and profile handlers (ARC-001 row 19).
func TestFindTenantUser(t *testing.T) {
	inTenant := func(id int64) func(any, ...string) (*User, error) {
		return func(any, ...string) (*User, error) {
			return &User{UserID: 7, UserIdentities: []UserIdentity{{TenantID: id}}}, nil
		}
	}
	for _, tc := range []struct {
		name string
		find func(any, ...string) (*User, error)
		want bool
	}{
		{"same tenant", inTenant(1), true},
		{"another tenant", inTenant(2), false},
		{"missing", func(any, ...string) (*User, error) { return nil, nil }, false},
		{"store error", func(any, ...string) (*User, error) { return nil, errors.New("db") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, err := findTenantUser(context.Background(), &mockUserRepo{findByUUIDFn: tc.find}, uuid.NewString(), 1)
			assert.Equal(t, tc.want, err == nil)
			assert.Equal(t, tc.want, u != nil)
			if err != nil {
				want := apperror.KindNotFound
				if tc.name == "store error" {
					want = apperror.KindInternal
				}
				assert.Equal(t, want, apperror.Classify(err).Kind)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func TestUserService_Create(t *testing.T) {
	creatorUUID := uuid.New()
	tenantUUID := uuid.New().String()
	email := "test@test.com"

	t.Run("invalid tenant UUID", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, "bad-uuid", creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid tenant UUID")
	})

	t.Run("tenant not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 0, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "tenant not found")
	})

	t.Run("creator user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 { // creator lookup
				return nil, nil
			}
			return nil, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "creator user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 2, UserIdentities: []UserIdentity{}}, nil // no identities → error
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user has no identities")
	})

	t.Run("FindByUsername error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		ur.findByUsernameFn = func(_ string) (*User, error) { return nil, errors.New("username err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "username err")
	})

	t.Run("username already exists", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		ur.findByUsernameFn = func(_ string) (*User, error) { return &User{}, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "username already exists")
	})

	t.Run("FindByEmail error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		ur.findByEmailFn = func(_ string) (*User, error) { return nil, errors.New("email err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", &email, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email err")
	})

	t.Run("email already exists", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		ur.findByEmailFn = func(_ string) (*User, error) { return &User{}, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", &email, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email already exists")
	})

	t.Run("Create user error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		ur.createFn = func(_ *User) (*User, error) { return nil, errors.New("create user err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create user err")
	})

	t.Run("FindDefaultByTenantID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return nil, errors.New("no client") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup failed")
	})

	t.Run("Create identity error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		ui.createFn = func(_ *UserIdentity) (*UserIdentity, error) { return nil, errors.New("ident err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ident err")
	})
	t.Run("findDefaultRole error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return nil, errors.New("role paginate err")
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role paginate err")
	})

	t.Run("findDefaultRole fallback — no default or registered", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{Data: []Role{}}, nil
		}
		// FindByNameAndTenantID returns nil → no default role found
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no default role found")
	})

	t.Run("findDefaultRole fallback — FindByNameAndTenantID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{Data: []Role{}}, nil
		}
		rr.findByNameAndTenantIDFn = func(_ string, _ int64) (*Role, error) { return nil, errors.New("name err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "name err")
	})

	t.Run("password validation failure", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "short", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "password must")
	})

	t.Run("hash password error", func(t *testing.T) {
		original := userHashPasswordWithPolicy
		userHashPasswordWithPolicy = func(context.Context, []byte, security.PasswordPolicy) ([]byte, error) {
			return nil, errors.New("hash error")
		}
		t.Cleanup(func() { userHashPasswordWithPolicy = original })
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()

		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "hash error")
	})

	t.Run("Create user role error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(2, 1), nil }
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{Data: []Role{{RoleID: 1}}}, nil
		}
		urr.createFn = func(_ *UserRole) (*UserRole, error) { return nil, errors.New("ur create err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ur create err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount <= 1 {
				return userWithAccess(2, 1), nil // creator
			}
			return nil, errors.New("fetch err") // final fetch
		}
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{Data: []Role{{RoleID: 1}}}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success with email and phone", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		phone := "+1 (202) 555-0143"
		var createdUser *User
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount <= 1 {
				return userWithAccess(2, 1), nil // creator
			}
			return &User{UserUUID: uuid.New(), Username: "user"}, nil // fetch result
		}
		ur.createFn = func(u *User) (*User, error) {
			u.UserID = 10
			createdUser = u
			return u, nil
		}
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{Data: []Role{{RoleID: 1}}}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.Create(context.Background(), "user", &email, &phone, "P@ssW0rd1Long", "active", datatypes.JSON([]byte("{}")), tenantUUID, creatorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
		require.NotNil(t, createdUser)
		assert.Equal(t, "+12025550143", createdUser.Phone, "every entry path stores E.164 (UIX-212)")
		assert.True(t, createdUser.ForcePasswordChange)
		require.NotNil(t, createdUser.TemporaryPasswordExpiresAt)
		require.NotNil(t, createdUser.PasswordChangedAt)
		assert.WithinDuration(t, createdUser.PasswordChangedAt.Add(72*time.Hour), *createdUser.TemporaryPasswordExpiresAt, time.Minute)
	})

	t.Run("findDefaultRole — fallback to registered role success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		tr.idByUUIDFn = func(uuid.UUID) (int64, error) { return 1, nil }
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount <= 1 {
				return userWithAccess(2, 1), nil
			}
			return &User{UserUUID: uuid.New()}, nil
		}
		cr.findDefaultByTenantIDFn = func(_ int64) (*Client, error) { return &Client{ClientID: 1}, nil }
		rr.findPaginatedFn = func(_ RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{Data: []Role{}}, nil // no default
		}
		rr.findByNameAndTenantIDFn = func(_ string, _ int64) (*Role, error) {
			return &Role{RoleID: 5}, nil // fallback registered
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.Create(context.Background(), "user", nil, nil, "P@ssW0rd1Long", "active", nil, tenantUUID, creatorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func TestUserService_Update(t *testing.T) {
	uid := uuid.New()
	updaterUUID := uuid.New()
	tenantID := int64(1)

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("updater user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "old", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return nil, nil // updater not found
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "old", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "updater user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "old", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return &User{UserID: 2, UserIdentities: []UserIdentity{}}, nil // updater with no identities
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "old", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user has no identities")
	})

	t.Run("username change → FindByUsername error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "old", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.findByUsernameFn = func(_ string) (*User, error) { return nil, errors.New("uname err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "new-name", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "uname err")
	})

	t.Run("username conflict", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "old", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.findByUsernameFn = func(_ string) (*User, error) { return &User{UserID: 999}, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "new-name", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "username already exists")
	})

	t.Run("email change → FindByEmail error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", Email: "old@t.com", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		newEmail := "new@t.com"
		ur.findByEmailFn = func(_ string) (*User, error) { return nil, errors.New("email err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", &newEmail, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email err")
	})

	t.Run("email conflict", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", Email: "old@t.com", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		newEmail := "new@t.com"
		ur.findByEmailFn = func(_ string) (*User, error) { return &User{UserID: 999}, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", &newEmail, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email already exists")
	})

	t.Run("UpdateByUUID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.updateByUUIDFn = func(_, _ any) (*User, error) { return nil, errors.New("update err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return nil, errors.New("fetch err")
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", nil, nil, "active", nil, updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success with all fields", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", Email: "old@t.com", UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return &User{UserUUID: uid, Username: "u"}, nil // fetch after update
		}
		newEmail := "new@t.com"
		phone := "+1 (202) 555-0143"
		var written map[string]any
		ur.updateByUUIDFn = func(_ any, data any) (*User, error) {
			written, _ = data.(map[string]any)
			return &User{UserUUID: uid, Username: "u"}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		// Rewriting the sign-in address is a credential change, so the eviction runs.
		expectCredentialRevocation(mock)
		mock.ExpectCommit()
		res, err := svc.Update(context.Background(), uid, tenantID, "u", &newEmail, &phone, "active", datatypes.JSON([]byte("{}")), updaterUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)

		// An admin rewriting the email inherited the OLD address's verification.
		// That turned user:update into an account-takeover primitive: point the
		// account at an attacker inbox and the still-set flag let the recovery
		// flows treat it as proven. The write must clear both halves.
		require.NotNil(t, written, "the update must be a map, not a struct: GORM drops false/nil from Updates(struct)")
		assert.Equal(t, false, written["is_email_verified"])
		assert.Nil(t, written["email_verified_at"])
		assert.Equal(t, false, written["is_phone_verified"])
		assert.Nil(t, written["phone_verified_at"])
		assert.Equal(t, "+12025550143", *written["phone"].(*string), "the phone is stored as E.164 (UIX-212)")
	})

	t.Run("an unchanged email leaves the verified flag alone", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", Email: "same@t.com", IsEmailVerified: true, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return &User{UserUUID: uid, Username: "u"}, nil
		}
		sameEmail := "same@t.com"
		var written map[string]any
		ur.updateByUUIDFn = func(_ any, data any) (*User, error) {
			written, _ = data.(map[string]any)
			return &User{UserUUID: uid, Username: "u"}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", &sameEmail, nil, "active", nil, updaterUUID)
		require.NoError(t, err)
		_, cleared := written["is_email_verified"]
		assert.False(t, cleared, "a no-op email write must not un-verify an address the user really does control")
	})

	t.Run("deactivating through the general update evicts too", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, Username: "u", Status: shared.StatusActive, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return &User{UserUUID: uid, Username: "u"}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		expectCredentialRevocation(mock)
		mock.ExpectCommit()
		_, err := svc.Update(context.Background(), uid, tenantID, "u", nil, nil, shared.StatusSuspended, nil, updaterUUID)
		require.NoError(t, err)
		// Routing round PATCH /status must not be a way to keep a disabled user
		// signed in.
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// ---------------------------------------------------------------------------
// SetStatus
// ---------------------------------------------------------------------------

func TestUserService_SetStatus(t *testing.T) {
	uid := uuid.New()
	updaterUUID := uuid.New()
	tenantID := int64(1)

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("updater not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return nil, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "updater user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return &User{UserID: 2, UserIdentities: []UserIdentity{}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user has no identities")
	})

	t.Run("SetStatus error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.setStatusFn = func(_ uuid.UUID, _ string) error { return errors.New("status err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "status err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return nil, errors.New("fetch err")
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		expectCredentialRevocation(mock)
		mock.ExpectRollback()
		_, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return &User{UserUUID: uid, Status: "inactive"}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		// Deactivation used to write the column, emit an event, drop the cache —
		// and leave every session and refresh token live, so the user stayed
		// signed in and could refresh indefinitely. It must evict.
		expectCredentialRevocation(mock)
		mock.ExpectCommit()
		res, err := svc.SetStatus(context.Background(), uid, tenantID, "inactive", updaterUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("reactivating does not evict", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			if callCount == 2 {
				return userWithAccess(2, 1), nil
			}
			return &User{UserUUID: uid, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		_, err := svc.SetStatus(context.Background(), uid, tenantID, shared.StatusActive, updaterUUID)
		require.NoError(t, err)
		// Re-enabling an account is not a reason to sign anyone out.
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a failed revoke aborts the status change", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		svc.(*userService).sessions = &recordingCredentialRevoker{sessionErr: errors.New("revoke boom")}
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.SetStatus(context.Background(), uid, tenantID, shared.StatusSuspended, updaterUUID)
		// Fail CLOSED: reporting a user as suspended while they still hold live
		// credentials is the exact failure this prevents, so the whole change rolls
		// back and the operator is told.
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to revoke sessions")
	})
}

// ---------------------------------------------------------------------------
// VerifyEmail
// ---------------------------------------------------------------------------

func TestUserService_VerifyEmail(t *testing.T) {
	uid := uuid.New()
	actorUUID := uuid.New()
	actor := &User{UserID: 2, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.VerifyEmail(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.VerifyEmail(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("UpdateByUUID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return actor, nil
			}
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
		}
		ur.updateByUUIDFn = func(_, _ any) (*User, error) { return nil, errors.New("upd err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.VerifyEmail(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "upd err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return actor, nil
			}
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return nil, errors.New("fetch err")
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.VerifyEmail(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return actor, nil
			}
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return &User{UserUUID: uid, IsEmailVerified: true}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.VerifyEmail(context.Background(), uid, 1, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ---------------------------------------------------------------------------
// VerifyPhone
// ---------------------------------------------------------------------------

func TestUserService_VerifyPhone(t *testing.T) {
	uid := uuid.New()
	actorUUID := uuid.New()
	actor := &User{UserID: 2, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.VerifyPhone(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.VerifyPhone(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("UpdateByUUID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return actor, nil
			}
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
		}
		ur.updateByUUIDFn = func(_, _ any) (*User, error) { return nil, errors.New("upd err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.VerifyPhone(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "upd err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return actor, nil
			}
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return nil, errors.New("fetch err")
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.VerifyPhone(context.Background(), uid, 1, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(id any, _ ...string) (*User, error) {
			if id == actorUUID {
				return actor, nil
			}
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return &User{UserUUID: uid}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.VerifyPhone(context.Background(), uid, 1, actorUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ---------------------------------------------------------------------------
// CompleteAccount
// ---------------------------------------------------------------------------

func TestUserService_CompleteAccount(t *testing.T) {
	uid := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.CompleteAccount(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.CompleteAccount(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("UpdateByUUID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		ur.updateByUUIDFn = func(_, _ any) (*User, error) { return nil, errors.New("upd err") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.CompleteAccount(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "upd err")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return nil, errors.New("fetch err")
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.CompleteAccount(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return &User{UserUUID: uid}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, err := svc.CompleteAccount(context.Background(), uid, 1)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ---------------------------------------------------------------------------
// DeleteByUUID
// ---------------------------------------------------------------------------

func TestUserService_DeleteByUUID(t *testing.T) {
	uid := uuid.New()
	deleterUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("deleter not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return nil, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deleter user not found")
	})

	t.Run("ValidateTenantAccess error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return &User{UserID: 2, UserIdentities: []UserIdentity{}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "actor user has no identities")
	})

	t.Run("an admin cannot delete their own account (IDP-037)", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			t.Fatal("the refusal must come before any lookup")
			return nil, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "your own account")
	})

	t.Run("a failed super-admin count is an internal error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{
					UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}},
					Roles: []Role{{Name: shared.RoleSuperAdmin, TenantID: 1}},
				}, nil
			}
			return userWithAccess(2, 1), nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
		mock.ExpectQuery(`SELECT count\(\*\) FROM "user_roles"`).WillReturnError(errors.New("db down"))
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "check remaining super-admins")
	})

	for _, tc := range []struct {
		name         string
		otherHolders int64
		wantErr      bool
	}{
		{name: "the last super-admin cannot be deleted (IDP-037)", otherHolders: 0, wantErr: true},
		{name: "a super-admin can be deleted while another remains", otherHolders: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ur, ui, urr, rr, tr, idp, cr := defaultMocks()
			callCount := 0
			ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
				callCount++
				if callCount == 1 {
					return &User{
						UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}},
						Roles: []Role{{Name: shared.RoleSuperAdmin, TenantID: 1}},
					}, nil
				}
				return userWithAccess(2, 1), nil
			}
			_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
			mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
			mock.ExpectQuery(`SELECT count\(\*\) FROM "user_roles"`).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.otherHolders))
			if !tc.wantErr {
				mock.ExpectBegin()
				mock.ExpectExec(`DELETE FROM user_identities`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "last active super-admin")
			} else {
				require.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}

	for _, tc := range []struct {
		name        string
		isSystem    bool
		errContains string
	}{
		{name: "regular tenant owner cannot be deleted", errContains: "remove their ownership first"},
		{name: "system tenant owner cannot be deleted", isSystem: true, errContains: "cannot delete the owner of the system tenant"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ur, ui, urr, rr, tr, idp, cr := defaultMocks()
			callCount := 0
			ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
				callCount++
				if callCount == 1 {
					return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
				}
				return userWithAccess(2, 1), nil
			}
			_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
			mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).
				WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}).AddRow(1, tc.isSystem))

			_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.errContains)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}

	t.Run("DeleteByUUID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		ur.deleteByUUIDFn = func(_ any) error { return errors.New("del err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
		mock.ExpectBegin()
		// The delete cascade hard-deletes identities and revokes sessions/refresh
		// tokens inside the tx, before the (mocked) user soft-delete returns its error.
		mock.ExpectExec(`DELETE FROM user_identities`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectRollback()
		_, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "del err")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
		mock.ExpectBegin()
		// Delete cascade: hard-delete identities, revoke sessions + refresh tokens,
		// then soft-delete the user (mocked), then commit.
		mock.ExpectExec(`DELETE FROM user_identities`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		res, err := svc.DeleteByUUID(context.Background(), uid, 1, deleterUUID)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

// ---------------------------------------------------------------------------
// AssignUserRoles
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// RemoveUserRole
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GetUserRoles
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GetUserIdentities
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// toUserServiceDataResult
// ---------------------------------------------------------------------------

func TestToUserServiceDataResult(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		assert.Nil(t, toUserServiceDataResult(nil))
	})

	t.Run("empty user", func(t *testing.T) {
		res := toUserServiceDataResult(&User{UserUUID: uuid.New()})
		assert.NotNil(t, res)
		assert.Nil(t, res.Tenant)
		assert.Nil(t, res.UserIdentities)
		assert.Nil(t, res.Roles)
	})

	t.Run("with tenant from first identity", func(t *testing.T) {
		tUUID := uuid.New()
		res := toUserServiceDataResult(&User{
			UserUUID: uuid.New(),
			UserIdentities: []UserIdentity{{
				TenantID: 1,
				Tenant:   &Tenant{TenantUUID: tUUID, Name: "main"},
			}},
		})
		assert.NotNil(t, res.Tenant)
		assert.Equal(t, tUUID, res.Tenant.TenantUUID)
	})

	t.Run("with identities and identity provider", func(t *testing.T) {
		idpUUID := uuid.New()
		res := toUserServiceDataResult(&User{
			UserUUID: uuid.New(),
			UserIdentities: []UserIdentity{{
				UserIdentityUUID: uuid.New(),
				Provider:         "google",
				IdentityProvider: &IdentityProvider{IdentityProviderUUID: idpUUID, Name: "Google Workspace"},
			}},
		})
		require.NotNil(t, res.UserIdentities)
		assert.Len(t, *res.UserIdentities, 1)
		require.NotNil(t, (*res.UserIdentities)[0].IdentityProviderUUID)
		assert.Equal(t, idpUUID, *(*res.UserIdentities)[0].IdentityProviderUUID)
		assert.Equal(t, "Google Workspace", (*res.UserIdentities)[0].IdentityProviderName)
	})

	t.Run("with identities and no preloaded provider", func(t *testing.T) {
		res := toUserServiceDataResult(&User{
			UserUUID: uuid.New(),
			UserIdentities: []UserIdentity{{
				UserIdentityUUID: uuid.New(),
				Provider:         "default",
			}},
		})
		require.NotNil(t, res.UserIdentities)
		assert.Nil(t, (*res.UserIdentities)[0].IdentityProviderUUID)
	})

	t.Run("with roles", func(t *testing.T) {
		res := toUserServiceDataResult(&User{
			UserUUID: uuid.New(),
			Roles:    []Role{{RoleUUID: uuid.New(), Name: "admin"}},
		})
		require.NotNil(t, res.Roles)
		assert.Len(t, *res.Roles, 1)
	})

	t.Run("identity with nil tenant", func(t *testing.T) {
		res := toUserServiceDataResult(&User{
			UserUUID: uuid.New(),
			UserIdentities: []UserIdentity{{
				UserIdentityUUID: uuid.New(),
				Tenant:           nil,
			}},
		})
		assert.Nil(t, res.Tenant)
	})
}

func TestToTenantServiceDataResult(t *testing.T) {
	t.Run("nil returns nil", func(t *testing.T) {
		assert.Nil(t, toTenantServiceDataResult(nil))
	})

	t.Run("non-nil returns populated result", func(t *testing.T) {
		tnt := &Tenant{Name: "acme", TenantID: 1}
		res := toTenantServiceDataResult(tnt)
		require.NotNil(t, res)
		assert.Equal(t, "acme", res.Name)
	})
}

func TestToRoleServiceDataResult(t *testing.T) {
	t.Run("nil returns nil", func(t *testing.T) {
		assert.Nil(t, toRoleServiceDataResult(nil))
	})

	t.Run("non-nil returns populated result", func(t *testing.T) {
		role := &Role{Name: "admin", RoleID: 1}
		res := toRoleServiceDataResult(role)
		require.NotNil(t, res)
		assert.Equal(t, "admin", res.Name)
	})
}

type recordingLogoutNotifier struct{ users []int64 }

func (r *recordingLogoutNotifier) UserSessionsEnded(_ context.Context, userID int64) {
	r.users = append(r.users, userID)
}

// OAU-021: an admin disable revokes with SQL in its own transaction, so it
// must tell the relying parties (back-channel logout) itself.
func TestUserService_SetStatus_DisableSendsBackchannelLogout(t *testing.T) {
	uid, updaterUUID := uuid.New(), uuid.New()
	ur, ui, urr, rr, tr, idp, cr := defaultMocks()
	callCount := 0
	ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
		callCount++
		if callCount == 1 {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
		}
		if callCount == 2 {
			return userWithAccess(2, 1), nil
		}
		return &User{UserUUID: uid, Status: "inactive"}, nil
	}
	_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
	notifier := &recordingLogoutNotifier{}
	svc.SetLogoutNotifier(notifier)
	mock.ExpectBegin()
	expectCredentialRevocation(mock)
	mock.ExpectCommit()

	_, err := svc.SetStatus(context.Background(), uid, 1, "inactive", updaterUUID)

	require.NoError(t, err)
	assert.Equal(t, []int64{1}, notifier.users)
}

func TestUserService_CountByStatus_AsksTheRepository(t *testing.T) {
	repo := &mockUserRepo{countByStatusFn: func(tenantID int64, status string) (int64, error) {
		assert.Equal(t, int64(9), tenantID)
		assert.Equal(t, "active", status)
		return 4, nil
	}}
	n, err := (&userService{userRepo: repo}).CountByStatus(context.Background(), 9, "active")
	require.NoError(t, err)
	assert.Equal(t, int64(4), n)
}

// DAT-024: the service forwards the cursor and returns the repository's estimate flag and next cursor.
func TestUserService_Get_CursorAndEstimate(t *testing.T) {
	ur, ui, urr, rr, tr, idp, cr := defaultMocks()
	var got UserRepositoryGetFilter
	ur.findPaginatedFn = func(f UserRepositoryGetFilter) (*PaginationResult[User], error) {
		got = f
		return &PaginationResult[User]{Total: 10000, TotalIsEstimate: true, Cursor: "next"}, nil
	}
	_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
	res, err := svc.Get(context.Background(), UserServiceGetFilter{TenantID: 1, Cursor: "abc"})
	require.NoError(t, err)
	assert.Equal(t, "abc", got.Cursor)
	assert.True(t, res.TotalIsEstimate)
	assert.Equal(t, "next", res.NextCursor)
}
