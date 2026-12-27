package user

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserService_AssignUserRoles(t *testing.T) {
	uid := uuid.New()
	roleUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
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
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("authevent.FindByUUID role error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) { return nil, errors.New("role err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role err")
	})

	t.Run("role not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) { return nil, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	// IAM-035: a deactivated role cannot be assigned, and a batch that contains
	// one assigns nothing.
	t.Run("inactive role is refused and nothing is assigned", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		other := uuid.New()
		rr.findByUUIDFn = func(id any, _ ...string) (*Role, error) {
			if id == other.String() {
				return &Role{RoleID: 6, TenantID: 1, Name: "retired", Status: shared.StatusInactive}, nil
			}
			return &Role{RoleID: 5, TenantID: 1, Name: "editor", Status: shared.StatusActive}, nil
		}
		created := 0
		urr.createFn = func(r *UserRole) (*UserRole, error) { created++; return r, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID, other}, int64(1), uuid.New())
		require.Error(t, err)
		var verr *apperror.ValidationError
		require.ErrorAs(t, err, &verr)
		assert.Contains(t, err.Error(), "inactive")
		assert.Zero(t, created)
	})

	t.Run("FindByUserIDAndRoleID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		urr.findByUserIDAndRoleIDFn = func(_, _ int64) (*UserRole, error) { return nil, errors.New("ur find err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ur find err")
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
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("role already assigned → skip", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return &User{UserUUID: uid}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		urr.findByUserIDAndRoleIDFn = func(_, _ int64) (*UserRole, error) { return &UserRole{}, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

	t.Run("with token repo revocation", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		mockTokenRepo := &mockUserTokenRepo{}
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return &User{UserUUID: uid}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		// Inject token repo manually since fullUserSvc passes nil
		svcImpl := svc.(*userService)
		svcImpl.userTokenRepo = mockTokenRepo
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

	t.Run("Create user role error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		urr.createFn = func(_ *UserRole) (*UserRole, error) { return nil, errors.New("ur create err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ur create err")
	})

	t.Run("success with dedup identities", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return &User{UserUUID: uid, UserIdentities: []UserIdentity{
				{TenantID: 1, Sub: "same-sub"},
				{TenantID: 1, Sub: "same-sub"},
			}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.AssignUserRoles(context.Background(), uid, []uuid.UUID{roleUUID}, int64(1), uuid.New())
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

func TestUserService_RemoveUserRole(t *testing.T) {
	uid := uuid.New()
	roleUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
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
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("authevent.FindByUUID role error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) { return nil, errors.New("role err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role err")
	})

	t.Run("role not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) { return nil, nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("final fetch error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount <= 2 { // target, then actor
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return nil, errors.New("fetch err")
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetch err")
	})

	t.Run("cannot revoke super-admin from the tenant owner", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		// "super-admin" == shared.RoleSuperAdmin — the role whose removal from an
		// owner is forbidden (ownership must be transferred first).
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Name: "super-admin"}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		// The guard queries tenant_members; this user IS the tenant owner (count 1),
		// so the revoke is refused and the tx rolled back with no DELETE. A
		// soft-deleted membership must not count (DAT-004).
		mock.ExpectQuery(`tenant_members.*deleted_at IS NULL`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectRollback()
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "transfer ownership first")
	})

	t.Run("DeleteByUserIDAndRoleID error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		urr.deleteByUserIDAndRoleIDFn = func(_, _ int64) error { return errors.New("del ur err") }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "del ur err")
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
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})

	t.Run("with token repo revocation", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		mockTokenRepo := &mockUserTokenRepo{}
		callCount := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			callCount++
			if callCount == 1 {
				return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
			}
			return &User{UserUUID: uid}, nil
		}
		rr.findByUUIDFn = func(_ any, _ ...string) (*Role, error) {
			return &Role{RoleID: 5, TenantID: 1, Status: shared.StatusActive}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		svcImpl := svc.(*userService)
		svcImpl.userTokenRepo = mockTokenRepo
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := svc.RemoveUserRole(context.Background(), uid, roleUUID, 1, uid)
		require.NoError(t, err)
		assert.NotNil(t, res)
	})
}

func TestUserService_GetUserRoles(t *testing.T) {
	uid := uuid.New()
	tenantID := int64(1)
	filter := GetUserRolesFilter{Page: 1, Limit: 10}

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserRoles(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("FindByUUID db error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, errors.New("db error") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserRoles(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup failed")
	})

	t.Run("no tenant access", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: 1, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserRoles(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("FindRolesPaginated error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(1, tenantID), nil }
		ur.findRolesPaginatedFn = func(_ GetUserRolesFilter) (*PaginationResult[Role], error) { return nil, errors.New("roles err") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, _, err := svc.GetUserRoles(context.Background(), uid, tenantID, filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "roles err")
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return userWithAccess(1, tenantID), nil }
		ur.findRolesPaginatedFn = func(_ GetUserRolesFilter) (*PaginationResult[Role], error) {
			return &PaginationResult[Role]{
				Data:  []Role{{RoleUUID: uuid.New(), Name: "editor"}},
				Total: 1,
			}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		res, total, err := svc.GetUserRoles(context.Background(), uid, tenantID, filter)
		require.NoError(t, err)
		assert.Len(t, res, 1)
		assert.Equal(t, int64(1), total)
	})
}

// recordingInvalidator captures the subs whose cached user context was dropped.
type recordingInvalidator struct{ subs []string }

func (r *recordingInvalidator) InvalidateUser(context.Context, string, string) {}
func (r *recordingInvalidator) InvalidateUserAll(_ context.Context, sub string) {
	r.subs = append(r.subs, sub)
}
func (r *recordingInvalidator) InvalidateAllUsers(context.Context)      {}
func (r *recordingInvalidator) InvalidateTenant(context.Context, int64) {}

// recordingTokenRepo captures the users whose sessions were revoked.
type recordingTokenRepo struct {
	mockUserTokenRepo
	revoked []int64
}

func (r *recordingTokenRepo) RevokeAllSessionsByUserID(_ context.Context, userID int64) error {
	r.revoked = append(r.revoked, userID)
	return nil
}

// GrantRoleByName is reached from tenant ownership transfer, where it grants
// super-admin. It used to skip the cache invalidation and session revocation
// that AssignUserRoles and RemoveUserRole both perform, so the new role sat
// behind the cached user context and existing access tokens — the transfer took
// up to the cache TTL (~10 minutes) to actually apply.
func TestUserService_GrantRoleByName_PropagatesTheGrant(t *testing.T) {
	const tenantID = int64(1)
	const targetUserID = int64(7)
	sourceUUID := uuid.New()
	targetUUID := uuid.New()

	newSvc := func(t *testing.T, roleAlreadyHeld bool) (*userService, *recordingInvalidator, *recordingTokenRepo) {
		t.Helper()
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		inv := &recordingInvalidator{}
		tokens := &recordingTokenRepo{}

		var existing *UserRole
		if roleAlreadyHeld {
			existing = &UserRole{UserID: targetUserID, RoleID: 3}
		}

		return &userService{
			audit: discardAudit(),
			db:    db,
			userRepo: &mockUserRepo{
				findByUUIDFn: func(any, ...string) (*User, error) {
					return &User{
						UserID: targetUserID, UserUUID: targetUUID, Email: "owner@example.com",
						UserIdentities: []UserIdentity{{Sub: "sub-1"}, {Sub: "sub-1"}, {Sub: "sub-2"}},
					}, nil
				},
				findByEmailFn: func(string) (*User, error) {
					return &User{UserID: targetUserID, UserUUID: targetUUID, Email: "owner@example.com"}, nil
				},
			},
			roleRepo: &mockRoleRepo{
				findByNameAndTenantIDFn: func(string, int64) (*Role, error) {
					return &Role{RoleID: 3, TenantID: tenantID, Name: "super-admin"}, nil
				},
			},
			userRoleRepo: &mockUserRoleRepo{
				findByUserIDAndRoleIDFn: func(int64, int64) (*UserRole, error) { return existing, nil },
			},
			cacheInvalidator: inv,
			userTokenRepo:    tokens,
			authEventService: authevent.NoopService(),
		}, inv, tokens
	}

	t.Run("a new grant invalidates the cache and revokes sessions", func(t *testing.T) {
		svc, inv, tokens := newSvc(t, false)

		require.NoError(t, svc.GrantRoleByName(context.Background(), sourceUUID, tenantID, "super-admin"))

		// Deduplicated per sub, exactly as invalidateUserCache does elsewhere.
		assert.Equal(t, []string{"sub-1", "sub-2"}, inv.subs)
		assert.Equal(t, []int64{targetUserID}, tokens.revoked)
	})

	t.Run("an already-held role stays a no-op", func(t *testing.T) {
		// The early return must not sign the user out for nothing.
		svc, inv, tokens := newSvc(t, true)

		require.NoError(t, svc.GrantRoleByName(context.Background(), sourceUUID, tenantID, "super-admin"))

		assert.Empty(t, inv.subs)
		assert.Empty(t, tokens.revoked)
	})
}

// An invitation or a registration flow confers no more than its author could
// (IAM-047).
func TestUserService_MayGrantRole(t *testing.T) {
	orders := Permission{Name: "orders:refund"}
	const update, refund = "user:update", "orders:refund"
	cases := map[string]struct {
		row                      *UserRole
		held                     []string
		role                     *Role
		rowErr, heldErr, roleErr error
		want                     bool
	}{
		"holds the role":                 {row: &UserRole{}, want: true},
		"may assign it to a user":        {held: []string{update, refund}, role: &Role{RolePermissions: []RolePermission{{Permission: orders}}}, want: true},
		"a role without permissions":     {held: []string{update}, role: &Role{}, want: true},
		"lacks one of its permissions":   {held: []string{update}, role: &Role{RolePermissions: []RolePermission{{Permission: orders}}}},
		"may not assign roles":           {held: []string{refund}, role: &Role{}},
		"no such role":                   {held: []string{update}},
		"the row cannot be read":         {rowErr: assert.AnError},
		"own permissions cannot be read": {heldErr: assert.AnError},
		"the role cannot be read":        {held: []string{update}, roleErr: assert.AnError},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &userService{
				userRoleRepo: &mockUserRoleRepo{findByUserIDAndRoleIDFn: func(userID, roleID int64) (*UserRole, error) {
					assert.Equal(t, []int64{2, 11}, []int64{userID, roleID})
					return tc.row, tc.rowErr
				}},
				userRepo: &mockUserRepo{effectivePermissionNamesFn: func(int64, int64) ([]string, error) { return tc.held, tc.heldErr }},
				roleRepo: &mockRoleRepo{findByIDFn: func(any, ...string) (*Role, error) { return tc.role, tc.roleErr }},
			}
			got, err := svc.MayGrantRole(context.Background(), 2, 1, 11)
			if tc.rowErr != nil || tc.heldErr != nil || tc.roleErr != nil {
				require.ErrorIs(t, err, assert.AnError)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// IDP-040: the invite service asks whether an address already has an account.
func TestUserService_EmailTaken(t *testing.T) {
	t.Run("taken", func(t *testing.T) {
		repo := &mockUserRepo{findByEmailAndTenantIDFn: func(string, int64) (*User, error) { return &User{UserID: 1}, nil }}
		taken, err := (&userService{userRepo: repo}).EmailTaken(context.Background(), 1, "a@x.test")
		require.NoError(t, err)
		assert.True(t, taken)
	})
	t.Run("free", func(t *testing.T) {
		taken, err := (&userService{userRepo: &mockUserRepo{}}).EmailTaken(context.Background(), 1, "a@x.test")
		require.NoError(t, err)
		assert.False(t, taken)
	})
}
