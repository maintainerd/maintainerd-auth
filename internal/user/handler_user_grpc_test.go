package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/grpcutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/datatypes"
)

type testUserTenantResolver struct {
	getByUUIDFn func(ctx context.Context, tenantUUID uuid.UUID) (*TenantServiceDataResult, error)
}

func (m *testUserTenantResolver) GetByUUID(ctx context.Context, tenantUUID uuid.UUID) (*TenantServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(ctx, tenantUUID)
	}
	return &TenantServiceDataResult{TenantID: 1, TenantUUID: tenantUUID}, nil
}

type testUserService struct {
	getFn               func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error)
	getByUUIDFn         func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	createFn            func(ctx context.Context, username string, email, phone *string, password, status string, metadata datatypes.JSON, tenantUUID string, creatorUserUUID uuid.UUID) (*UserServiceDataResult, error)
	updateFn            func(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error)
	setStatusFn         func(ctx context.Context, userUUID uuid.UUID, tenantID int64, status string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error)
	verifyEmailFn       func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	verifyPhoneFn       func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	completeAccountFn   func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	deleteByUUIDFn      func(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error)
	assignUserRolesFn   func(ctx context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	removeUserRoleFn    func(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error)
	getUserRolesFn      func(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error)
	getUserIdentitiesFn func(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error)

	forcePasswordChangeFn func(ctx context.Context, userUUID uuid.UUID, force bool) error
	getUserMFAFn          func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserMFAResponseDTO, error)
	grantRoleByNameFn     func(ctx context.Context, userUUID uuid.UUID, tenantID int64, roleName string) error
}

// ListMembershipCandidates is exercised via the HTTP handler test, not here.
func (m *testUserService) ListMembershipCandidates(context.Context, *string, int, int) ([]MembershipCandidateDTO, int64, error) {
	return nil, 0, nil
}

func (m *testUserService) Get(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
	return m.getFn(ctx, filter)
}
func (m *testUserService) GetByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
	return m.getByUUIDFn(ctx, userUUID, tenantID)
}
func (m *testUserService) Create(ctx context.Context, username string, email, phone *string, password, status string, metadata datatypes.JSON, tenantUUID string, creatorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	return m.createFn(ctx, username, email, phone, password, status, metadata, tenantUUID, creatorUserUUID)
}
func (m *testUserService) Update(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	return m.updateFn(ctx, userUUID, tenantID, username, email, phone, status, metadata, updaterUserUUID)
}
func (m *testUserService) SetStatus(ctx context.Context, userUUID uuid.UUID, tenantID int64, status string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	return m.setStatusFn(ctx, userUUID, tenantID, status, updaterUserUUID)
}
func (m *testUserService) VerifyEmail(ctx context.Context, userUUID uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	return m.verifyEmailFn(ctx, userUUID, tenantID)
}
func (m *testUserService) VerifyPhone(ctx context.Context, userUUID uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	return m.verifyPhoneFn(ctx, userUUID, tenantID)
}
func (m *testUserService) CompleteAccount(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
	return m.completeAccountFn(ctx, userUUID, tenantID)
}
func (m *testUserService) DeleteByUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	return m.deleteByUUIDFn(ctx, userUUID, tenantID, deleterUserUUID)
}
func (m *testUserService) SetLogoutNotifier(LogoutNotifier) {}

func (m *testUserService) AnonymizeUser(_ context.Context, _ int64) error {
	return nil
}
func (m *testUserService) AssignUserRoles(ctx context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	return m.assignUserRolesFn(ctx, userUUID, roleUUIDs, tenantID)
}
func (m *testUserService) RemoveUserRole(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, _ uuid.UUID) (*UserServiceDataResult, error) {
	return m.removeUserRoleFn(ctx, userUUID, roleUUID, tenantID)
}
func (m *testUserService) GetUserRoles(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
	return m.getUserRolesFn(ctx, userUUID, tenantID, filter)
}
func (m *testUserService) GetUserIdentities(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
	return m.getUserIdentitiesFn(ctx, userUUID, tenantID, filter)
}
func (m *testUserService) GetUserSessions(_ context.Context, _ uuid.UUID, _ int64) ([]*SessionDataResult, error) {
	return nil, nil
}
func (m *testUserService) RevokeUserSession(_ context.Context, _ uuid.UUID, _ int64, _ uuid.UUID) error {
	return nil
}
func (m *testUserService) RevokeAllUserSessions(_ context.Context, _ uuid.UUID, _ int64) error {
	return nil
}
func (m *testUserService) AdminUnlinkIdentity(context.Context, uuid.UUID, int64, uuid.UUID, int64, uuid.UUID) error {
	return nil
}
func (m *testUserService) UnlockUser(context.Context, uuid.UUID, int64) error { return nil }
func (m *testUserService) AssertCanManage(_ context.Context, _ uuid.UUID, _ int64, _ uuid.UUID) error {
	return nil
}
func (m *testUserService) FindBySubAndClientID(ctx context.Context, sub string, clientID string) (*User, error) {
	return nil, nil
}
func (m *testUserService) FindClientByIdentifier(ctx context.Context, identifier string) (*Client, error) {
	return nil, nil
}
func (m *testUserService) FindByUserID(ctx context.Context, userID int64) (*User, error) {
	return nil, nil
}
func (m *testUserService) ForcePasswordChange(ctx context.Context, userUUID uuid.UUID, tenantID int64, force bool, _ uuid.UUID) error {
	return m.forcePasswordChangeFn(ctx, userUUID, force)
}
func (m *testUserService) SetPassword(_ context.Context, _ uuid.UUID, _ int64, _ string, _ bool, _ uuid.UUID) error {
	return nil
}
func (m *testUserService) AdminLinkIdentity(_ context.Context, _ uuid.UUID, _ int64, _ uuid.UUID, sub string, _ uuid.UUID) (*UserIdentityServiceDataResult, error) {
	return &UserIdentityServiceDataResult{Sub: sub}, nil
}
func (m *testUserService) GetUserMFA(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserMFAResponseDTO, error) {
	if m.getUserMFAFn != nil {
		return m.getUserMFAFn(ctx, userUUID, tenantID)
	}
	return &UserMFAResponseDTO{}, nil
}

func (m *testUserService) EnsureUserInTenant(ctx context.Context, userUUID uuid.UUID, tenantID int64) (int64, error) {
	return 0, nil
}

func (m *testUserService) GrantRoleByName(ctx context.Context, userUUID uuid.UUID, tenantID int64, roleName string) error {
	if m.grantRoleByNameFn != nil {
		return m.grantRoleByNameFn(ctx, userUUID, tenantID, roleName)
	}
	return nil
}

func TestUserGRPCHandler_RPCS(t *testing.T) {
	// Role assignment reads the acting principal from the token-derived auth
	// context, so the test context has to carry one.
	ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{
		User:   &authctx.AuthUser{UserID: 1, UserUUID: uuid.New()},
		Tenant: &authctx.AuthTenant{TenantID: 1},
	})
	tenantUUID := uuid.New()
	userUUID := uuid.New()
	roleUUID := uuid.New()
	now := time.Now()
	resolver := &testUserTenantResolver{}

	userResult := UserServiceDataResult{
		UserUUID: userUUID, Username: "testuser", Fullname: "Test User", Email: "test@example.com",
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	roleResult := RoleServiceDataResult{
		RoleUUID: roleUUID, Name: "admin", Description: "Admin role", Status: "active",
		CreatedAt: now, UpdatedAt: now,
	}

	t.Run("list success", func(t *testing.T) {
		svc := &testUserService{
			getFn: func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
				return &UserServiceGetResult{Data: []UserServiceDataResult{userResult}, Total: 1, Page: 1, Limit: 10, TotalPages: 1}, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		res, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Users) != 1 {
			t.Fatalf("expected 1 user, got %d", len(res.Users))
		}
	})

	t.Run("list reports a capped total as an estimate", func(t *testing.T) {
		svc := &testUserService{
			getFn: func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
				return &UserServiceGetResult{Data: []UserServiceDataResult{userResult}, Total: 10000, Page: 1, Limit: 10, TotalPages: 1000, TotalIsEstimate: true}, nil
			},
		}
		res, err := NewUserGRPCHandler(resolver, svc).ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Page.TotalIsEstimate || res.Page.Total != 10000 {
			t.Fatalf("page = %+v, want total 10000 and total_is_estimate", res.Page)
		}
	})

	t.Run("get success", func(t *testing.T) {
		svc := &testUserService{
			getByUUIDFn: func(ctx context.Context, id uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.GetUser(ctx, &authv1.GetUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("create success", func(t *testing.T) {
		svc := &testUserService{
			createFn: func(ctx context.Context, username string, email, phone *string, password, status string, metadata datatypes.JSON, tUUID string, cu uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.CreateUser(ctx, &authv1.CreateUserRequest{TenantId: tenantUUID.String(), Username: "testuser", Password: "pass", Status: "active"})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("listRoles success", func(t *testing.T) {
		svc := &testUserService{
			getUserRolesFn: func(ctx context.Context, id uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
				return []RoleServiceDataResult{roleResult}, 1, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		res, err := h.ListUserRoles(ctx, &authv1.ListUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Roles) != 1 {
			t.Fatalf("expected 1 role, got %d", len(res.Roles))
		}
	})

	t.Run("assignRoles success", func(t *testing.T) {
		svc := &testUserService{
			assignUserRolesFn: func(ctx context.Context, id uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.AssignUserRoles(ctx, &authv1.AssignUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleIds: []string{roleUUID.String()}})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		svc := &testUserService{
			getFn: func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
				return &UserServiceGetResult{}, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("service errors", func(t *testing.T) {
		svcErr := errors.New("db error")
		svc := &testUserService{
			getFn: func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
				return nil, svcErr
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("update success", func(t *testing.T) {
		svc := &testUserService{
			updateFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.UpdateUser(ctx, &authv1.UpdateUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Username: "alice"})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("update service error", func(t *testing.T) {
		svc := &testUserService{
			updateFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.UpdateUser(ctx, &authv1.UpdateUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Username: "alice"})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("setUserStatus success", func(t *testing.T) {
		svc := &testUserService{
			setStatusFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, rStatus string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Status: "inactive"})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("setUserStatus service error", func(t *testing.T) {
		svc := &testUserService{
			setStatusFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, rStatus string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Status: "inactive"})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("verifyEmail success", func(t *testing.T) {
		svc := &testUserService{
			verifyEmailFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.VerifyUserEmail(ctx, &authv1.VerifyUserEmailRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("verifyEmail service error", func(t *testing.T) {
		svc := &testUserService{
			verifyEmailFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.VerifyUserEmail(ctx, &authv1.VerifyUserEmailRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("verifyPhone success", func(t *testing.T) {
		svc := &testUserService{
			verifyPhoneFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.VerifyUserPhone(ctx, &authv1.VerifyUserPhoneRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("verifyPhone service error", func(t *testing.T) {
		svc := &testUserService{
			verifyPhoneFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.VerifyUserPhone(ctx, &authv1.VerifyUserPhoneRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("completeAccount success", func(t *testing.T) {
		svc := &testUserService{
			completeAccountFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.CompleteUserAccount(ctx, &authv1.CompleteUserAccountRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("completeAccount service error", func(t *testing.T) {
		svc := &testUserService{
			completeAccountFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.CompleteUserAccount(ctx, &authv1.CompleteUserAccountRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("delete success", func(t *testing.T) {
		svc := &testUserService{
			deleteByUUIDFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.DeleteUser(ctx, &authv1.DeleteUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("delete service error", func(t *testing.T) {
		svc := &testUserService{
			deleteByUUIDFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.DeleteUser(ctx, &authv1.DeleteUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("forcePasswordChange success", func(t *testing.T) {
		svc := &testUserService{
			forcePasswordChangeFn: func(ctx context.Context, userUUID uuid.UUID, force bool) error {
				return nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		res, err := h.ForceUserPasswordChange(ctx, &authv1.ForceUserPasswordChangeRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Force: true})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Success {
			t.Error("expected success")
		}
	})

	t.Run("forcePasswordChange service error", func(t *testing.T) {
		svc := &testUserService{
			forcePasswordChangeFn: func(ctx context.Context, userUUID uuid.UUID, force bool) error {
				return errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ForceUserPasswordChange(ctx, &authv1.ForceUserPasswordChangeRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Force: true})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("listIdentities success", func(t *testing.T) {
		svc := &testUserService{
			getUserIdentitiesFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
				return []UserIdentityServiceDataResult{{UserIdentityUUID: uuid.New(), Provider: "google"}}, 1, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		res, err := h.ListUserIdentities(ctx, &authv1.ListUserIdentitiesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Identities) != 1 {
			t.Errorf("expected 1 identity, got %d", len(res.Identities))
		}
	})

	t.Run("listIdentities service error", func(t *testing.T) {
		svc := &testUserService{
			getUserIdentitiesFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserIdentitiesFilter) ([]UserIdentityServiceDataResult, int64, error) {
				return nil, 0, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUserIdentities(ctx, &authv1.ListUserIdentitiesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("removeUserRole success", func(t *testing.T) {
		svc := &testUserService{
			removeUserRoleFn: func(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.RemoveUserRole(ctx, &authv1.RemoveUserRoleRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleId: roleUUID.String()})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("removeUserRole service error", func(t *testing.T) {
		svc := &testUserService{
			removeUserRoleFn: func(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.RemoveUserRole(ctx, &authv1.RemoveUserRoleRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleId: roleUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("get service error", func(t *testing.T) {
		svc := &testUserService{
			getByUUIDFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.GetUser(ctx, &authv1.GetUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("create service error", func(t *testing.T) {
		svc := &testUserService{
			createFn: func(ctx context.Context, username string, email, phone *string, password, rStatus string, metadata datatypes.JSON, tUUID string, cu uuid.UUID) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.CreateUser(ctx, &authv1.CreateUserRequest{TenantId: tenantUUID.String(), Username: "test", Password: "pass"})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("listRoles service error", func(t *testing.T) {
		svc := &testUserService{
			getUserRolesFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
				return nil, 0, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUserRoles(ctx, &authv1.ListUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("assignRoles service error", func(t *testing.T) {
		svc := &testUserService{
			assignUserRolesFn: func(ctx context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64) (*UserServiceDataResult, error) {
				return nil, errors.New("db")
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.AssignUserRoles(ctx, &authv1.AssignUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleIds: []string{roleUUID.String()}})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("grpcPagination nil", func(t *testing.T) {
		dto := grpcutil.Pagination(nil)
		if dto.Page != 1 || dto.Limit != pagination.DefaultPageSize {
			t.Errorf("expected defaults, got %+v", dto)
		}
	})

	t.Run("toUserProto nil", func(t *testing.T) {
		v := toUserProto(nil)
		if v != nil {
			t.Error("expected nil")
		}
	})

	t.Run("toUserRoleProto nil", func(t *testing.T) {
		v := toUserRoleProto(nil)
		if v != nil {
			t.Error("expected nil")
		}
	})

	t.Run("toUserIdentityProto nil", func(t *testing.T) {
		v := toUserIdentityProto(nil)
		if v != nil {
			t.Error("expected nil")
		}
	})

	t.Run("toUserIdentityProto success", func(t *testing.T) {
		id := uuid.New()
		v := toUserIdentityProto(&UserIdentityServiceDataResult{UserIdentityUUID: id, Provider: "google"})
		if v == nil {
			t.Error("expected non-nil")
		}
	})

	t.Run("structToJSON nil", func(t *testing.T) {
		v := structToJSON(nil)
		if v != nil {
			t.Error("expected nil")
		}
	})

	t.Run("structToJSON non-nil", func(t *testing.T) {
		s, _ := structpb.NewStruct(map[string]any{"key": "val"})
		v := structToJSON(s)
		if v == nil {
			t.Error("expected non-nil")
		}
	})

	t.Run("optionalStr non-empty", func(t *testing.T) {
		v := grpcutil.OptionalString("hello")
		if v == nil || *v != "hello" {
			t.Error("expected non-nil")
		}
	})

	t.Run("optionalEmail non-empty", func(t *testing.T) {
		v := grpcutil.OptionalString("test@example.com")
		if v == nil || *v != "test@example.com" {
			t.Error("expected non-nil")
		}
	})

	t.Run("optionalPhone non-empty", func(t *testing.T) {
		v := grpcutil.OptionalString("+123")
		if v == nil || *v != "+123" {
			t.Error("expected non-nil")
		}
	})

	t.Run("assignRoles invalid role UUID", func(t *testing.T) {
		svc := &testUserService{}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.AssignUserRoles(ctx, &authv1.AssignUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleIds: []string{"bad"}})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("resolveTenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		svc := &testUserService{}
		h := NewUserGRPCHandler(errResolver, svc)
		_, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("get tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.GetUser(ctx, &authv1.GetUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("create tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.CreateUser(ctx, &authv1.CreateUserRequest{TenantId: tenantUUID.String(), Username: "test", Password: "pass"})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("create ignores a body-supplied actor_user_uuid", func(t *testing.T) {
		svc := &testUserService{
			createFn: func(ctx context.Context, username string, email, phone *string, password, rStatus string, metadata datatypes.JSON, tUUID string, cu uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.CreateUser(ctx, &authv1.CreateUserRequest{TenantId: tenantUUID.String(), Username: "test", Password: "pass", ActorUserId: "bad"})
		// INVERTED: the body field is no longer read, so garbage in it changes
		// nothing — the actor comes from the verified token.
		if err != nil {
			t.Errorf("a malformed body actor must not affect the call: %v", err)
		}
	})

	t.Run("update tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.UpdateUser(ctx, &authv1.UpdateUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("update ignores a body-supplied actor_user_uuid", func(t *testing.T) {
		svc := &testUserService{
			updateFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, username string, email, phone *string, status string, metadata datatypes.JSON, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.UpdateUser(ctx, &authv1.UpdateUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), ActorUserId: "bad", Username: "alice"})
		// INVERTED: the body field is no longer read, so garbage in it changes
		// nothing — the actor comes from the verified token.
		if err != nil {
			t.Errorf("a malformed body actor must not affect the call: %v", err)
		}
	})

	t.Run("setStatus tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Status: "inactive"})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("setStatus ignores a body-supplied actor_user_uuid", func(t *testing.T) {
		svc := &testUserService{
			setStatusFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, rStatus string, updaterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Status: "inactive", ActorUserId: "bad"})
		// INVERTED: the body field is no longer read, so garbage in it changes
		// nothing — the actor comes from the verified token.
		if err != nil {
			t.Errorf("a malformed body actor must not affect the call: %v", err)
		}
	})

	t.Run("verifyEmail tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.VerifyUserEmail(ctx, &authv1.VerifyUserEmailRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("verifyPhone tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.VerifyUserPhone(ctx, &authv1.VerifyUserPhoneRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("completeAccount tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.CompleteUserAccount(ctx, &authv1.CompleteUserAccountRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("delete tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.DeleteUser(ctx, &authv1.DeleteUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("delete ignores a body-supplied actor_user_uuid", func(t *testing.T) {
		svc := &testUserService{
			deleteByUUIDFn: func(ctx context.Context, userUUID uuid.UUID, tenantID int64, deleterUserUUID uuid.UUID) (*UserServiceDataResult, error) {
				return &userResult, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.DeleteUser(ctx, &authv1.DeleteUserRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), ActorUserId: "bad"})
		// INVERTED: the body field is no longer read, so garbage in it changes
		// nothing — the actor comes from the verified token.
		if err != nil {
			t.Errorf("a malformed body actor must not affect the call: %v", err)
		}
	})

	t.Run("forcePasswordChange tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.ForceUserPasswordChange(ctx, &authv1.ForceUserPasswordChangeRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), Force: true})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("forcePasswordChange invalid user UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.ForceUserPasswordChange(ctx, &authv1.ForceUserPasswordChangeRequest{TenantId: tenantUUID.String(), UserId: "bad", Force: true})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("assignRoles tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.AssignUserRoles(ctx, &authv1.AssignUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleIds: []string{roleUUID.String()}})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("removeUserRole tenant resolver error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.RemoveUserRole(ctx, &authv1.RemoveUserRoleRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleId: roleUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("grpcPagination zero", func(t *testing.T) {
		dto := grpcutil.Pagination(&authv1.Pagination{Page: 0, Limit: 0})
		if dto.Page != 1 || dto.Limit != pagination.DefaultPageSize {
			t.Errorf("expected defaults, got %+v", dto)
		}
	})

	t.Run("grpcUUID empty", func(t *testing.T) {
		_, err := grpcutil.ParseUUID("", "test")
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("listUsers with email filter", func(t *testing.T) {
		svc := &testUserService{
			getFn: func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
				if filter.Email == nil || *filter.Email != "test@example.com" {
					t.Error("expected email filter")
				}
				return &UserServiceGetResult{Data: []UserServiceDataResult{userResult}, Total: 1, Page: 1, Limit: 10, TotalPages: 1}, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String(), Email: "test@example.com"})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("listUsers with phone filter", func(t *testing.T) {
		svc := &testUserService{
			getFn: func(ctx context.Context, filter UserServiceGetFilter) (*UserServiceGetResult, error) {
				if filter.Phone == nil || *filter.Phone != "+123" {
					t.Error("expected phone filter")
				}
				return &UserServiceGetResult{Data: []UserServiceDataResult{userResult}, Total: 1, Page: 1, Limit: 10, TotalPages: 1}, nil
			},
		}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String(), Phone: "+123"})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("listUsers pagination validation error", func(t *testing.T) {
		svc := &testUserService{}
		h := NewUserGRPCHandler(resolver, svc)
		_, err := h.ListUsers(ctx, &authv1.ListUsersRequest{TenantId: tenantUUID.String(), Pagination: &authv1.Pagination{Page: -1}})
		if err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("getUser invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.GetUser(ctx, &authv1.GetUserRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("updateUser invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.UpdateUser(ctx, &authv1.UpdateUserRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("setUserStatus invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantUUID.String(), UserId: "bad", Status: "inactive"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("verifyEmail invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.VerifyUserEmail(ctx, &authv1.VerifyUserEmailRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("verifyPhone invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.VerifyUserPhone(ctx, &authv1.VerifyUserPhoneRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("completeAccount invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.CompleteUserAccount(ctx, &authv1.CompleteUserAccountRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("deleteUser invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.DeleteUser(ctx, &authv1.DeleteUserRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("listUserRoles invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.ListUserRoles(ctx, &authv1.ListUserRolesRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("listUserRoles tenant error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.ListUserRoles(ctx, &authv1.ListUserRolesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("listUserIdentities invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.ListUserIdentities(ctx, &authv1.ListUserIdentitiesRequest{TenantId: tenantUUID.String(), UserId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("listUserIdentities tenant error", func(t *testing.T) {
		errResolver := &testUserTenantResolver{getByUUIDFn: func(ctx context.Context, tuuid uuid.UUID) (*TenantServiceDataResult, error) {
			return nil, errors.New("tenant")
		}}
		h := NewUserGRPCHandler(errResolver, &testUserService{})
		_, err := h.ListUserIdentities(ctx, &authv1.ListUserIdentitiesRequest{TenantId: tenantUUID.String(), UserId: userUUID.String()})
		if code := status.Code(err); code != codes.Internal {
			t.Errorf("expected Internal, got %v", code)
		}
	})

	t.Run("assignUserRoles invalid UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.AssignUserRoles(ctx, &authv1.AssignUserRolesRequest{TenantId: tenantUUID.String(), UserId: "bad", RoleIds: []string{roleUUID.String()}})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("removeUserRole invalid user UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.RemoveUserRole(ctx, &authv1.RemoveUserRoleRequest{TenantId: tenantUUID.String(), UserId: "bad", RoleId: roleUUID.String()})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})

	t.Run("removeUserRole invalid role UUID", func(t *testing.T) {
		h := NewUserGRPCHandler(resolver, &testUserService{})
		_, err := h.RemoveUserRole(ctx, &authv1.RemoveUserRoleRequest{TenantId: tenantUUID.String(), UserId: userUUID.String(), RoleId: "bad"})
		if code := status.Code(err); code != codes.InvalidArgument {
			t.Errorf("expected InvalidArgument, got %v", code)
		}
	})
}

// gRPC create/update/set-status apply the REST DTO rules before the service
// (ARC-006). An omitted status on create/update stays allowed.
func TestUserGRPCHandler_ValidatesLikeREST(t *testing.T) {
	ctx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{
		User:   &authctx.AuthUser{UserID: 1, UserUUID: uuid.New()},
		Tenant: &authctx.AuthTenant{TenantID: 1},
	})
	tenantID := uuid.New().String()
	userID := uuid.New().String()
	called := false
	svc := &testUserService{
		createFn: func(context.Context, string, *string, *string, string, string, datatypes.JSON, string, uuid.UUID) (*UserServiceDataResult, error) {
			called = true
			return &UserServiceDataResult{}, nil
		},
		updateFn: func(context.Context, uuid.UUID, int64, string, *string, *string, string, datatypes.JSON, uuid.UUID) (*UserServiceDataResult, error) {
			called = true
			return &UserServiceDataResult{}, nil
		},
		setStatusFn: func(context.Context, uuid.UUID, int64, string, uuid.UUID) (*UserServiceDataResult, error) {
			called = true
			return &UserServiceDataResult{}, nil
		},
	}
	h := NewUserGRPCHandler(&testUserTenantResolver{}, svc)

	create := func(r *authv1.CreateUserRequest) error {
		r.TenantId = tenantID
		_, err := h.CreateUser(ctx, r)
		return err
	}
	update := func(r *authv1.UpdateUserRequest) error {
		r.TenantId, r.UserId = tenantID, userID
		_, err := h.UpdateUser(ctx, r)
		return err
	}
	rejected := []struct {
		name string
		call func() error
	}{
		{"create short username", func() error { return create(&authv1.CreateUserRequest{Username: "ab", Password: "pw"}) }},
		{"create bad email", func() error {
			return create(&authv1.CreateUserRequest{Username: "alice", Password: "pw", Email: "not-an-email"})
		}},
		{"create bad phone", func() error {
			return create(&authv1.CreateUserRequest{Username: "alice", Password: "pw", Phone: "call me"})
		}},
		{"create unknown status", func() error {
			return create(&authv1.CreateUserRequest{Username: "alice", Password: "pw", Status: "superuser"})
		}},
		{"create no password", func() error { return create(&authv1.CreateUserRequest{Username: "alice"}) }},
		{"update blank username", func() error { return update(&authv1.UpdateUserRequest{}) }},
		{"update bad email", func() error { return update(&authv1.UpdateUserRequest{Username: "alice", Email: "x@"}) }},
		{"update unknown status", func() error { return update(&authv1.UpdateUserRequest{Username: "alice", Status: "root"}) }},
		{"set status unknown", func() error {
			_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantID, UserId: userID, Status: "root"})
			return err
		}},
		{"set status empty", func() error {
			_, err := h.SetUserStatus(ctx, &authv1.SetUserStatusRequest{TenantId: tenantID, UserId: userID})
			return err
		}},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			if code := status.Code(tc.call()); code != codes.InvalidArgument {
				t.Fatalf("expected InvalidArgument, got %v", code)
			}
			if called {
				t.Fatal("service called with invalid input")
			}
		})
	}

	t.Run("omitted status still accepted", func(t *testing.T) {
		if err := create(&authv1.CreateUserRequest{Username: "alice", Password: "pw", Phone: "+1 (555) 000-1111"}); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := update(&authv1.UpdateUserRequest{Username: "alice", Email: "a@example.com"}); err != nil {
			t.Fatalf("update: %v", err)
		}
	})
}

func (m *testUserService) CountByStatus(context.Context, int64, string) (int64, error) { return 0, nil }

func (m *testUserService) MayGrantRole(context.Context, int64, int64, int64) (bool, error) {
	return false, nil
}
func (m *testUserService) EmailTaken(context.Context, int64, string) (bool, error) { return false, nil }

func (s *testUserService) FindInTenant(context.Context, uuid.UUID, int64) (*TenantUser, error) {
	return &TenantUser{}, nil
}

func (s *testUserService) FindManageable(context.Context, uuid.UUID, int64, uuid.UUID) (*TenantUser, error) {
	return &TenantUser{}, nil
}
