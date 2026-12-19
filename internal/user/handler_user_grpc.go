package user

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/grpcutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/datatypes"
)

type TenantResolver interface {
	GetByUUID(ctx context.Context, tenantUUID uuid.UUID) (*TenantServiceDataResult, error)
}

type UserGRPCHandler struct {
	authv1.UnimplementedUserServiceServer
	tenantResolver TenantResolver
	userService    UserService
}

func NewUserGRPCHandler(tenantResolver TenantResolver, userService UserService) *UserGRPCHandler {
	return &UserGRPCHandler{tenantResolver: tenantResolver, userService: userService}
}

func (h *UserGRPCHandler) ListUsers(ctx context.Context, req *authv1.ListUsersRequest) (*authv1.ListUsersResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	dto := grpcutil.Pagination(req.GetPagination())
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.userService.Get(ctx, UserServiceGetFilter{
		TenantID:  tenant.TenantID,
		Username:  grpcutil.OptionalString(req.GetUsername()),
		Email:     grpcutil.OptionalString(req.GetEmail()),
		Phone:     grpcutil.OptionalString(req.GetPhone()),
		Status:    req.GetStatus(),
		Deleted:   req.GetDeleted(),
		Page:      dto.Page,
		Limit:     dto.Limit,
		SortBy:    dto.SortBy,
		SortOrder: dto.SortOrder,
	})
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	rows := make([]*authv1.User, len(result.Data))
	for i := range result.Data {
		rows[i] = toUserProto(&result.Data[i])
	}
	page := grpcutil.PageProto(result.Total, result.Page, result.Limit, result.TotalPages)
	page.TotalIsEstimate = result.TotalIsEstimate
	return &authv1.ListUsersResponse{Users: rows, Page: page}, nil
}

func (h *UserGRPCHandler) GetUser(ctx context.Context, req *authv1.GetUserRequest) (*authv1.GetUserResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	result, err := h.userService.GetByUUID(ctx, userUUID, tenant.TenantID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.GetUserResponse{User: toUserProto(result)}, nil
}

// CreateUser is replay-guarded. The unique index on (tenant_id, username) means
// a retry cannot mint a second user, but it answers that retry with a conflict —
// indistinguishable from "another caller took this name" — so core cannot tell
// its own duplicate from a race. The ledger returns the original response.
func (h *UserGRPCHandler) CreateUser(ctx context.Context, req *authv1.CreateUserRequest) (*authv1.CreateUserResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	dto := UserCreateRequestDTO{Username: req.GetUsername(), Email: grpcutil.OptionalString(req.GetEmail()), Phone: grpcutil.OptionalString(req.GetPhone()), Password: req.GetPassword(), Status: req.GetStatus()}
	check := dto
	check.Status = grpcStatusToValidate(dto.Status)
	if err := check.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	metadata := structToJSON(req.GetMetadata())
	result, err := h.userService.Create(ctx, dto.Username, dto.Email, dto.Phone, dto.Password, dto.Status, metadata, tenant.TenantUUID.String(), actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.CreateUserResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) UpdateUser(ctx context.Context, req *authv1.UpdateUserRequest) (*authv1.UpdateUserResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	dto := UserUpdateRequestDTO{Username: req.GetUsername(), Email: grpcutil.OptionalString(req.GetEmail()), Phone: grpcutil.OptionalString(req.GetPhone()), Status: req.GetStatus()}
	check := dto
	check.Status = grpcStatusToValidate(dto.Status)
	if err := check.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	metadata := structToJSON(req.GetMetadata())
	result, err := h.userService.Update(ctx, userUUID, tenant.TenantID, dto.Username, dto.Email, dto.Phone, dto.Status, metadata, actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.UpdateUserResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) SetUserStatus(ctx context.Context, req *authv1.SetUserStatusRequest) (*authv1.SetUserStatusResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := (UserSetStatusRequestDTO{Status: req.GetStatus()}).Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.userService.SetStatus(ctx, userUUID, tenant.TenantID, req.GetStatus(), actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.SetUserStatusResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) VerifyUserEmail(ctx context.Context, req *authv1.VerifyUserEmailRequest) (*authv1.VerifyUserEmailResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.userService.VerifyEmail(ctx, userUUID, tenant.TenantID, actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.VerifyUserEmailResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) VerifyUserPhone(ctx context.Context, req *authv1.VerifyUserPhoneRequest) (*authv1.VerifyUserPhoneResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.userService.VerifyPhone(ctx, userUUID, tenant.TenantID, actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.VerifyUserPhoneResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) CompleteUserAccount(ctx context.Context, req *authv1.CompleteUserAccountRequest) (*authv1.CompleteUserAccountResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	result, err := h.userService.CompleteAccount(ctx, userUUID, tenant.TenantID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.CompleteUserAccountResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) DeleteUser(ctx context.Context, req *authv1.DeleteUserRequest) (*authv1.DeleteUserResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.userService.DeleteByUUID(ctx, userUUID, tenant.TenantID, actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.DeleteUserResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) ForceUserPasswordChange(ctx context.Context, req *authv1.ForceUserPasswordChangeRequest) (*authv1.ForceUserPasswordChangeResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.userService.ForcePasswordChange(ctx, userUUID, tenant.TenantID, req.GetForce(), actorUUID); err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.ForceUserPasswordChangeResponse{Success: true}, nil
}

func (h *UserGRPCHandler) ListUserRoles(ctx context.Context, req *authv1.ListUserRolesRequest) (*authv1.ListUserRolesResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	dto := grpcutil.Pagination(req.GetPagination())
	roles, total, err := h.userService.GetUserRoles(ctx, userUUID, tenant.TenantID, GetUserRolesFilter{Page: dto.Page, Limit: dto.Limit, SortBy: dto.SortBy, SortOrder: dto.SortOrder})
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	rows := make([]*authv1.UserRole, len(roles))
	for i := range roles {
		rows[i] = toUserRoleProto(&roles[i])
	}
	totalPages := 0
	if dto.Limit > 0 {
		totalPages = int(total) / dto.Limit
		if int(total)%dto.Limit > 0 {
			totalPages++
		}
	}
	return &authv1.ListUserRolesResponse{Roles: rows, Page: grpcutil.PageProto(total, dto.Page, dto.Limit, totalPages)}, nil
}

func (h *UserGRPCHandler) ListUserIdentities(ctx context.Context, req *authv1.ListUserIdentitiesRequest) (*authv1.ListUserIdentitiesResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	dto := grpcutil.Pagination(req.GetPagination())
	identities, total, err := h.userService.GetUserIdentities(ctx, userUUID, tenant.TenantID, GetUserIdentitiesFilter{Page: dto.Page, Limit: dto.Limit, SortBy: dto.SortBy, SortOrder: dto.SortOrder})
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	rows := make([]*authv1.UserIdentity, len(identities))
	for i := range identities {
		rows[i] = toUserIdentityProto(&identities[i])
	}
	totalPages := 0
	if dto.Limit > 0 {
		totalPages = int(total) / dto.Limit
		if int(total)%dto.Limit > 0 {
			totalPages++
		}
	}
	return &authv1.ListUserIdentitiesResponse{Identities: rows, Page: grpcutil.PageProto(total, dto.Page, dto.Limit, totalPages)}, nil
}

func (h *UserGRPCHandler) AssignUserRoles(ctx context.Context, req *authv1.AssignUserRolesRequest) (*authv1.AssignUserRolesResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	roleUUIDs := make([]uuid.UUID, len(req.GetRoleIds()))
	for i, r := range req.GetRoleIds() {
		parsed, err := grpcutil.ParseUUID(r, "Role UUID")
		if err != nil {
			return nil, err
		}
		roleUUIDs[i] = parsed
	}
	// The actor is taken from the verified token, never from the request body.
	// A body-supplied actor_user_uuid would let a caller name someone else and
	// have the escalation guard evaluated against THEIR permissions.
	//
	// This gRPC surface authenticates SERVICE principals, which carry no user
	// identity, so role assignment is currently unavailable over gRPC and fails
	// closed. Re-enabling it means deciding what bounds a service principal's
	// grants — its own policy is the natural answer — rather than removing the
	// check.
	actor := middleware.AuthFromContext(ctx).User
	if actor == nil {
		return nil, apperror.ToGRPCError(apperror.NewForbidden(
			"role assignment requires a user principal; service tokens cannot assign roles"))
	}
	result, err := h.userService.AssignUserRoles(ctx, userUUID, roleUUIDs, tenant.TenantID, actor.UserUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.AssignUserRolesResponse{User: toUserProto(result)}, nil
}

func (h *UserGRPCHandler) RemoveUserRole(ctx context.Context, req *authv1.RemoveUserRoleRequest) (*authv1.RemoveUserRoleResponse, error) {
	tenant, err := grpcutil.ResolveTenant(ctx, req.GetTenantId(), h.tenantResolver.GetByUUID, tenantIDOf)
	if err != nil {
		return nil, err
	}
	userUUID, err := grpcutil.ParseUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	roleUUID, err := grpcutil.ParseUUID(req.GetRoleId(), "Role UUID")
	if err != nil {
		return nil, err
	}
	actorUUID, err := userGRPCActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.userService.RemoveUserRole(ctx, userUUID, roleUUID, tenant.TenantID, actorUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.RemoveUserRoleResponse{User: toUserProto(result)}, nil
}

// tenantIDOf is the tenant id grpcutil.ResolveTenant checks the boundary on.
func tenantIDOf(t *TenantServiceDataResult) int64 { return t.TenantID }

// grpcStatusToValidate lets gRPC create/update omit status as it always could
// (the service keeps today's behaviour), while a sent status must be in the
// same enum REST requires.
func grpcStatusToValidate(status string) string {
	if status == "" {
		return shared.StatusActive
	}
	return status
}

func structToJSON(s *structpb.Struct) datatypes.JSON {
	if s == nil {
		return nil
	}
	payload, _ := json.Marshal(s.AsMap())
	return datatypes.JSON(payload)
}

func toUserProto(result *UserServiceDataResult) *authv1.User {
	if result == nil {
		return nil
	}
	user := &authv1.User{
		UserId:          result.UserUUID.String(),
		Username:        result.Username,
		Fullname:        result.Fullname,
		Email:           result.Email,
		Phone:           result.Phone,
		IsEmailVerified: result.IsEmailVerified,
		IsPhoneVerified: result.IsPhoneVerified,
		Status:          result.Status,
		CreatedAt:       timestamppb.New(result.CreatedAt),
		UpdatedAt:       timestamppb.New(result.UpdatedAt),
	}
	if result.DeletedAt != nil {
		user.DeletedAt = timestamppb.New(*result.DeletedAt)
	}
	return user
}

func toUserRoleProto(result *RoleServiceDataResult) *authv1.UserRole {
	if result == nil {
		return nil
	}
	return &authv1.UserRole{
		RoleId:      result.RoleUUID.String(),
		Name:        result.Name,
		Description: result.Description,
		IsDefault:   result.IsDefault,
		IsSystem:    result.IsSystem,
		Status:      result.Status,
		CreatedAt:   timestamppb.New(result.CreatedAt),
		UpdatedAt:   timestamppb.New(result.UpdatedAt),
	}
}

func toUserIdentityProto(result *UserIdentityServiceDataResult) *authv1.UserIdentity {
	if result == nil {
		return nil
	}
	return &authv1.UserIdentity{
		UserIdentityId: result.UserIdentityUUID.String(),
		Provider:       result.Provider,
		Sub:            result.Sub,
		CreatedAt:      timestamppb.New(result.CreatedAt),
		UpdatedAt:      timestamppb.New(result.UpdatedAt),
	}
}

// userGRPCActor resolves the acting user for a mutating user RPC.
//
// These RPCs used to read req.actor_user_uuid. That value is NOT merely audit
// attribution — service_user.go passes it to ValidateTenantAccess — so a caller
// could name an admin in another tenant and have the tenant check evaluated
// against that admin's identity instead of their own, mutating, suspending or
// deleting that tenant's users while the audit log blamed the impersonated
// admin. The iam and client lanes were hardened against exactly this; this lane
// was missed.
//
// Delegates to the one shared definition, so all four gRPC surfaces agree.
func userGRPCActor(ctx context.Context) (uuid.UUID, error) {
	return middleware.GRPCActorUUID(ctx, "user changes")
}
