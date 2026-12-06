package setup

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// EnsureRole's assignment to a user runs inside its transaction: the user
// lookup and the user_roles write commit with the role, or not at all.
func TestEnsureRole_AssignToUser(t *testing.T) {
	userUUID := uuid.New()
	newSvc := func(t *testing.T, users *mockUserRepo, links *mockUserRoleRepo, commit bool) SetupService {
		t.Helper()
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		if commit {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}
		t.Cleanup(func() { assert.NoError(t, mock.ExpectationsWereMet()) })
		return NewSetupService(db, users,
			&mockTenantRepo{findSystemFn: func() (*Tenant, error) {
				return &Tenant{TenantID: 1, Status: shared.StatusPending}, nil
			}},
			&mockTenantMemberRepo{}, &mockClientRepo{},
			&mockRoleRepo{findByNameAndTenantIDFn: func(string, int64) (*Role, error) {
				return &Role{RoleID: 4, RoleUUID: uuid.New(), Name: "ops"}, nil
			}},
			links, &mockUserIdentityRepo{}, &mockProfileRepo{},
			ControlRegistrationDeps{
				ServiceRepo: &mockServiceRepo{}, PolicyRepo: &mockPolicyRepo{}, ServicePolicyRepo: &mockServicePolicyRepo{},
				APIRepo: &mockAPIRepo{}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{},
				ClientURIRepo: &mockClientURIRepo{},
			},
		)
	}
	inSystem := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) {
		return &User{UserID: 9, TenantID: 1}, nil
	}}
	req := EnsureRoleRequestDTO{Name: "ops", AssignToUserUUID: userUUID.String()}

	t.Run("a new link is created", func(t *testing.T) {
		var created *UserRole
		svc := newSvc(t, inSystem, &mockUserRoleRepo{createFn: func(ur *UserRole) (*UserRole, error) {
			created = ur
			return ur, nil
		}}, true)
		out, err := svc.EnsureRole(context.Background(), req)
		require.NoError(t, err)
		assert.True(t, out.Assigned)
		require.NotNil(t, created)
		assert.Equal(t, int64(9), created.UserID)
		assert.Equal(t, int64(4), created.RoleID)
	})

	t.Run("an existing link is kept", func(t *testing.T) {
		svc := newSvc(t, inSystem, &mockUserRoleRepo{
			findByUserIDAndRoleIDFn: func(int64, int64) (*UserRole, error) { return &UserRole{}, nil },
			createFn: func(*UserRole) (*UserRole, error) {
				t.Fatal("an existing link must not be created again")
				return nil, nil
			},
		}, true)
		out, err := svc.EnsureRole(context.Background(), req)
		require.NoError(t, err)
		assert.True(t, out.Assigned)
	})

	t.Run("a failed link write rolls back", func(t *testing.T) {
		svc := newSvc(t, inSystem, &mockUserRoleRepo{createFn: func(*UserRole) (*UserRole, error) {
			return nil, errors.New("db down")
		}}, false)
		_, err := svc.EnsureRole(context.Background(), req)
		require.Error(t, err)
	})

	t.Run("a failed link read rolls back", func(t *testing.T) {
		svc := newSvc(t, inSystem, &mockUserRoleRepo{findByUserIDAndRoleIDFn: func(int64, int64) (*UserRole, error) {
			return nil, errors.New("db down")
		}}, false)
		_, err := svc.EnsureRole(context.Background(), req)
		require.Error(t, err)
	})

	t.Run("a failed user read rolls back", func(t *testing.T) {
		svc := newSvc(t, &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) {
			return nil, errors.New("db down")
		}}, &mockUserRoleRepo{}, false)
		_, err := svc.EnsureRole(context.Background(), req)
		require.Error(t, err)
	})

	t.Run("an unknown user is not found", func(t *testing.T) {
		svc := newSvc(t, &mockUserRepo{}, &mockUserRoleRepo{}, false)
		_, err := svc.EnsureRole(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("a user of another tenant is refused", func(t *testing.T) {
		svc := newSvc(t, &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) {
			return &User{UserID: 9, TenantID: 2}, nil
		}}, &mockUserRoleRepo{}, false)
		_, err := svc.EnsureRole(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system tenant")
	})
}
