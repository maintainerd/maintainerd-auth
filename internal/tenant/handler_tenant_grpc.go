package tenant

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type TenantGRPCHandler struct {
	authv1.UnimplementedTenantServiceServer
	tenantService       TenantService
	tenantMemberService TenantMemberService
}

func NewTenantGRPCHandler(tenantService TenantService, tenantMemberService TenantMemberService) *TenantGRPCHandler {
	return &TenantGRPCHandler{tenantService: tenantService, tenantMemberService: tenantMemberService}
}

// requireSystemTenantActor authorizes an operation only the root tenant may
// perform (creating tenants): the caller's own tenant must be root.
func (h *TenantGRPCHandler) requireSystemTenantActor(ctx context.Context) error {
	if root, err := middleware.IsRootActor(ctx); err != nil || !root {
		return apperror.ToGRPCError(apperror.NewForbidden("only members of the system tenant can create tenants"))
	}
	return nil
}

// authorizeTenantManagement applies the one tenant-management gate to the
// target and returns the context carrying its scope.
func (h *TenantGRPCHandler) authorizeTenantManagement(ctx context.Context, tenantUUID uuid.UUID) (context.Context, *TenantServiceDataResult, error) {
	return grpcAuthorizeTenantManagement(ctx, h.tenantService, h.tenantMemberService, tenantUUID)
}

// authorizeLifecycleChange applies the owner-only rename/status rule (TEN-003)
// after authorizeTenantManagement: a system-tenant principal passes, a user must
// be the target tenant's owner. name "" means the name is not being changed.
func (h *TenantGRPCHandler) authorizeLifecycleChange(ctx context.Context, tenantUUID uuid.UUID, name, status string) error {
	current, err := h.tenantService.GetByUUID(ctx, tenantUUID)
	if err != nil {
		return apperror.ToGRPCError(err)
	}
	if current != nil && ((name != "" && name != current.Name) || (status != "" && status != current.Status)) {
		if err := grpcRefuseUserWhenControlled(ctx); err != nil {
			return err
		}
	}
	isSystem := current != nil && middleware.RootITOn(ctx, current.TenantID)
	var actorUserID int64
	if !isSystem {
		actorUserID, err = h.tenantMemberService.ResolveUserID(ctx, middleware.JWTClaimsFromContext(ctx).UserUUID)
		if err != nil {
			return apperror.ToGRPCError(err)
		}
	}
	return apperror.ToGRPCError(authorizeTenantLifecycleChange(ctx, h.tenantMemberService, isSystem, actorUserID, current, name, status))
}

// grpcRefuseUserWhenControlled is refuseWhenControlled for gRPC (TEN-017). On
// a controlled instance (CONTROL_PLANE_ENABLED) core owns tenant lifecycle, so
// only a service principal, the controller, may create, rename, re-status or
// delete; a user principal, direct or delegated, is refused. The service still
// passes the cross-tenant rule (root tenant, permission, PDP grant).
func grpcRefuseUserWhenControlled(ctx context.Context) error {
	if !config.ControlPlaneEnabled {
		return nil
	}
	if auth := middleware.AuthFromContext(ctx); auth != nil && auth.User == nil {
		return nil
	}
	return apperror.ToGRPCError(apperror.NewForbidden("tenant_managed_by_controller: " + controlledLifecycleMessage))
}

// grpcAuthorizeTenantManagement resolves the target tenant and applies the
// one tenant-management gate (authorizeTenantManagement) for this call's
// permission. Shared by the tenant and tenant-setting gRPC handlers.
func grpcAuthorizeTenantManagement(ctx context.Context, ts TenantService, ms TenantMemberService, tenantUUID uuid.UUID) (context.Context, *TenantServiceDataResult, error) {
	claims := middleware.JWTClaimsFromContext(ctx)
	if claims == nil || claims.TenantID == 0 {
		return ctx, nil, apperror.ToGRPCError(apperror.NewUnauthorized("authenticated actor is required"))
	}
	target, err := ts.GetByUUID(ctx, tenantUUID)
	if err != nil {
		return ctx, nil, apperror.ToGRPCError(err)
	}
	if target == nil {
		return ctx, nil, apperror.ToGRPCError(apperror.NewNotFound("tenant"))
	}
	var actorUserID int64
	if auth := middleware.AuthFromContext(ctx); auth.User != nil {
		actorUserID = auth.User.UserID
	}
	ctx, err = authorizeTenantManagement(ctx, ms, middleware.GRPCCallAction(ctx), target, actorUserID)
	if err != nil {
		return ctx, nil, apperror.ToGRPCError(err)
	}
	return ctx, target, nil
}

// grpcActorUserID returns the acting user taken from the VERIFIED token, never
// from the request body. A body-supplied actor_user_uuid let a caller name any
// user and have the membership/escalation guards (service_member.go
// authorizeManager) evaluated against THAT user's standing — a tenant-B token
// naming a tenant-A owner was granted tenant-A management.
//
// This gRPC surface authenticates SERVICE principals, which carry no user
// identity, so these operations fail closed rather than running as an
// unattributable actor. Re-enabling them for services means deciding what bounds
// a service principal's grants, not dropping this check.
// grpcActorUserID resolves the acting user for a mutating tenant RPC.
//
// Delegates to the one shared definition so this surface cannot drift from the
// client and iam surfaces again.
func grpcActorUserID(ctx context.Context, operation string) (int64, error) {
	actor, err := middleware.GRPCActor(ctx, operation)
	if err != nil {
		return 0, err
	}
	return actor.UserID, nil
}

func (h *TenantGRPCHandler) GetDefaultTenant(ctx context.Context, _ *authv1.GetDefaultTenantRequest) (*authv1.GetDefaultTenantResponse, error) {
	tenant, err := h.tenantService.GetSystem(ctx)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.GetDefaultTenantResponse{Tenant: tenantProto(tenant)}, nil
}

func (h *TenantGRPCHandler) ListTenants(ctx context.Context, req *authv1.ListTenantsRequest) (*authv1.ListTenantsResponse, error) {
	dto := TenantFilterDTO{
		Name:                 optionalString(req.GetName()),
		DisplayName:          optionalString(req.GetDisplayName()),
		Description:          optionalString(req.GetDescription()),
		Status:               req.GetStatus(),
		IsSystem:             optionalBool(req.IsSystem),
		PaginationRequestDTO: paginationDTO(req.GetPagination()),
	}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}

	scope := tenancy.FromContext(ctx)
	if scope == nil {
		return nil, apperror.ToGRPCError(apperror.NewUnauthorized("authenticated actor is required"))
	}
	isSystem, err := middleware.IsRootActor(ctx)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}

	filter := TenantServiceGetFilter{
		Name:        dto.Name,
		DisplayName: dto.DisplayName,
		Description: dto.Description,
		Status:      dto.Status,
		IsSystem:    dto.IsSystem,
		Page:        dto.Page,
		Limit:       dto.Limit,
		SortBy:      dto.SortBy,
		SortOrder:   dto.SortOrder,
	}
	// Scope parity with the HTTP handler (handler_tenant.go Get): only
	// system-tenant principals may enumerate every tenant. Unscoped, any
	// tenant-bound token read every tenant record over gRPC.
	if !isSystem {
		filter.TenantIDs = []int64{scope.ActorTenant}
	}

	result, err := h.tenantService.Get(ctx, filter)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}

	rows := make([]*authv1.Tenant, len(result.Data))
	for i := range result.Data {
		rows[i] = tenantProto(&result.Data[i])
	}
	return &authv1.ListTenantsResponse{Tenants: rows, Page: tenantPageProto(result.Total, result.Page, result.Limit, result.TotalPages)}, nil
}

func (h *TenantGRPCHandler) GetTenant(ctx context.Context, req *authv1.GetTenantRequest) (*authv1.GetTenantResponse, error) {
	tenantUUID, err := parseGRPCUUID(req.GetTenantId(), "Tenant UUID")
	if err != nil {
		return nil, err
	}
	scope := tenancy.FromContext(ctx)
	if scope == nil {
		return nil, apperror.ToGRPCError(apperror.NewUnauthorized("authenticated actor is required"))
	}
	isSystem, err := middleware.IsRootActor(ctx)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	tenant, err := h.tenantService.GetByUUID(ctx, tenantUUID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	if tenant == nil {
		return nil, apperror.ToGRPCError(apperror.NewNotFound("tenant"))
	}
	// Scope parity with the HTTP handler (handler_tenant.go GetByUUID): a
	// tenant-bound principal may read only its own tenant record.
	if !isSystem && tenant.TenantID != scope.ActorTenant {
		return nil, apperror.ToGRPCError(apperror.NewForbidden("you can only view your own tenant"))
	}
	if _, err := middleware.AuthorizeCrossTenant(ctx, middleware.GRPCCallAction(ctx), tenant.TenantID); err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.GetTenantResponse{Tenant: tenantProto(tenant)}, nil
}

func (h *TenantGRPCHandler) CreateTenant(ctx context.Context, req *authv1.TenantServiceCreateTenantRequest) (*authv1.TenantServiceCreateTenantResponse, error) {
	// Boundary parity with the HTTP handler: only system-tenant principals may
	// create tenants. Without this the gRPC surface let any tenant's principal
	// (every tenant's super-admin is seeded with tenant:create) create tenants,
	// bypassing the rule enforced on HTTP.
	if err := grpcRefuseUserWhenControlled(ctx); err != nil {
		return nil, err
	}
	if err := h.requireSystemTenantActor(ctx); err != nil {
		return nil, err
	}
	// Authorization runs BEFORE the ledger claim so a caller that may not create
	// tenants cannot consume — or occupy — a key it has no right to spend.
	dto := TenantCreateRequestDTO{
		Name:        req.GetName(),
		DisplayName: req.GetDisplayName(),
		Description: req.GetDescription(),
		Status:      req.GetStatus(),
	}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	tenant, err := h.tenantService.Create(ctx, dto.Name, dto.DisplayName, dto.Description)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.TenantServiceCreateTenantResponse{Tenant: tenantProto(tenant)}, nil
}

func (h *TenantGRPCHandler) UpdateTenant(ctx context.Context, req *authv1.TenantServiceUpdateTenantRequest) (*authv1.TenantServiceUpdateTenantResponse, error) {
	tenantUUID, err := parseGRPCUUID(req.GetTenantId(), "Tenant UUID")
	if err != nil {
		return nil, err
	}
	// Boundary parity with the HTTP handler: the target tenant must be one the
	// caller may manage. Without this a principal from tenant A could rewrite
	// tenant B's name (the DNS subdomain slug) or status over gRPC.
	ctx, _, err = h.authorizeTenantManagement(ctx, tenantUUID)
	if err != nil {
		return nil, err
	}
	dto := TenantUpdateRequestDTO{
		Name:        req.GetName(),
		DisplayName: req.GetDisplayName(),
		Description: req.GetDescription(),
		Status:      req.GetStatus(),
	}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	if err := h.authorizeLifecycleChange(ctx, tenantUUID, dto.Name, dto.Status); err != nil {
		return nil, err
	}
	tenant, err := h.tenantService.Update(ctx, tenantUUID, dto.Name, dto.DisplayName, dto.Description, dto.Status)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.TenantServiceUpdateTenantResponse{Tenant: tenantProto(tenant)}, nil
}

func (h *TenantGRPCHandler) SetTenantStatus(ctx context.Context, req *authv1.SetTenantStatusRequest) (*authv1.SetTenantStatusResponse, error) {
	tenantUUID, err := parseGRPCUUID(req.GetTenantId(), "Tenant UUID")
	if err != nil {
		return nil, err
	}
	ctx, _, err = h.authorizeTenantManagement(ctx, tenantUUID)
	if err != nil {
		return nil, err
	}
	dto := TenantSetStatusRequestDTO{Status: req.GetStatus()}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	if err := h.authorizeLifecycleChange(ctx, tenantUUID, "", dto.Status); err != nil {
		return nil, err
	}
	tenant, err := h.tenantService.SetStatusByUUID(ctx, tenantUUID, dto.Status)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.SetTenantStatusResponse{Tenant: tenantProto(tenant)}, nil
}

func (h *TenantGRPCHandler) DeleteTenant(ctx context.Context, req *authv1.DeleteTenantRequest) (*authv1.DeleteTenantResponse, error) {
	tenantUUID, err := parseGRPCUUID(req.GetTenantId(), "Tenant UUID")
	if err != nil {
		return nil, err
	}
	// Parity with the HTTP handler (handler_tenant.go Delete).
	target, err := h.tenantService.GetByUUID(ctx, tenantUUID)
	if err == nil && target == nil {
		err = apperror.NewNotFound("tenant not found")
	}
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	// Standalone, a delete is a person's act. Controlled, it is the
	// controller's: core deletes the tenants it owns (TEN-017).
	var actorUserID int64
	if config.ControlPlaneEnabled {
		err = grpcRefuseUserWhenControlled(ctx)
	} else {
		actorUserID, err = grpcActorUserID(ctx, "tenant deletion")
	}
	if err != nil {
		return nil, err
	}
	if ctx, err = authorizeTenantDelete(ctx, h.tenantMemberService, middleware.GRPCCallAction(ctx), target, actorUserID, req.GetConfirmName()); err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	tenant, err := h.tenantService.DeleteByUUID(ctx, tenantUUID, actorUserID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.DeleteTenantResponse{Tenant: tenantProto(tenant)}, nil
}

func (h *TenantGRPCHandler) ListTenantMembers(ctx context.Context, req *authv1.ListTenantMembersRequest) (*authv1.ListTenantMembersResponse, error) {
	ctx, tenant, err := h.resolveManagedTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}
	dto := TenantMemberFilterDTO{
		Role:                 optionalString(req.GetRole()),
		PaginationRequestDTO: paginationDTO(req.GetPagination()),
	}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	members, err := h.tenantMemberService.ListByTenant(ctx, TenantMemberServiceListFilter{
		TenantID:  tenant.TenantID,
		Role:      dto.Role,
		Page:      dto.Page,
		Limit:     dto.Limit,
		SortBy:    dto.SortBy,
		SortOrder: dto.SortOrder,
	})
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	rows := make([]*authv1.TenantMember, len(members.Data))
	for i := range members.Data {
		rows[i] = tenantMemberProto(&members.Data[i])
	}
	return &authv1.ListTenantMembersResponse{Members: rows, Page: tenantPageProto(members.Total, members.Page, members.Limit, members.TotalPages)}, nil
}

func (h *TenantGRPCHandler) AddTenantMember(ctx context.Context, req *authv1.AddTenantMemberRequest) (*authv1.AddTenantMemberResponse, error) {
	ctx, tenant, err := h.resolveManagedTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}
	userUUID, err := parseGRPCUUID(req.GetUserId(), "User UUID")
	if err != nil {
		return nil, err
	}
	dto := TenantMemberAddMemberRequestDTO{UserUUID: userUUID, Role: req.GetRole()}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	actorUserID, err := grpcActorUserID(ctx, "tenant member management")
	if err != nil {
		return nil, err
	}
	member, err := h.tenantMemberService.CreateByUserUUID(ctx, tenant.TenantID, dto.UserUUID, dto.Role, actorUserID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.AddTenantMemberResponse{Member: tenantMemberProto(member)}, nil
}

func (h *TenantGRPCHandler) UpdateTenantMemberRole(ctx context.Context, req *authv1.UpdateTenantMemberRoleRequest) (*authv1.UpdateTenantMemberRoleResponse, error) {
	ctx, tenant, err := h.resolveManagedTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}
	memberUUID, err := parseGRPCUUID(req.GetTenantMemberId(), "Tenant member UUID")
	if err != nil {
		return nil, err
	}
	dto := TenantMemberUpdateRoleRequestDTO{Role: req.GetRole()}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	actorUserID, err := grpcActorUserID(ctx, "tenant member management")
	if err != nil {
		return nil, err
	}
	member, err := h.tenantMemberService.UpdateRole(ctx, tenant.TenantID, memberUUID, dto.Role, req.GetReason(), actorUserID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.UpdateTenantMemberRoleResponse{Member: tenantMemberProto(member)}, nil
}

func (h *TenantGRPCHandler) RemoveTenantMember(ctx context.Context, req *authv1.RemoveTenantMemberRequest) (*authv1.RemoveTenantMemberResponse, error) {
	ctx, tenant, err := h.resolveManagedTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}
	memberUUID, err := parseGRPCUUID(req.GetTenantMemberId(), "Tenant member UUID")
	if err != nil {
		return nil, err
	}
	actorUserID, err := grpcActorUserID(ctx, "tenant member management")
	if err != nil {
		return nil, err
	}
	if err := h.tenantMemberService.DeleteByUUID(ctx, tenant.TenantID, memberUUID, actorUserID); err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.RemoveTenantMemberResponse{Removed: true}, nil
}

// resolveManagedTenant parses the target tenant UUID, enforces the
// tenant-management boundary, and returns the tenant. Every member RPC goes
// through it: the previous bare lookup did no boundary check at all, so a
// principal bound to tenant A could list, add, re-role, and remove tenant B's
// members — the same gate authorizeTenantManagement already applied to
// UpdateTenant/SetTenantStatus.
func (h *TenantGRPCHandler) resolveManagedTenant(ctx context.Context, tenantUUID string) (context.Context, *TenantServiceDataResult, error) {
	parsed, err := parseGRPCUUID(tenantUUID, "Tenant UUID")
	if err != nil {
		return ctx, nil, err
	}
	return h.authorizeTenantManagement(ctx, parsed)
}

func parseGRPCUUID(value string, label string) (uuid.UUID, error) {
	if value == "" {
		return uuid.Nil, apperror.ToGRPCError(apperror.NewValidation(label + " is required"))
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, apperror.ToGRPCError(apperror.NewValidation("Invalid " + label))
	}
	return parsed, nil
}

func paginationDTO(req *authv1.Pagination) PaginationRequestDTO {
	if req == nil {
		return PaginationRequestDTO{Page: 1, Limit: pagination.DefaultPageSize}
	}
	page := int(req.GetPage())
	limit := int(req.GetLimit())
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = pagination.DefaultPageSize
	}
	return PaginationRequestDTO{Page: page, Limit: limit, SortBy: req.GetSortBy(), SortOrder: req.GetSortOrder()}
}

func tenantPageProto(total int64, page int, limit int, totalPages int) *authv1.PageMetadata {
	return &authv1.PageMetadata{Total: total, Page: int32(page), Limit: int32(limit), TotalPages: int32(totalPages)}
}

func tenantProto(tenant *TenantServiceDataResult) *authv1.Tenant {
	if tenant == nil {
		return nil
	}
	return &authv1.Tenant{
		TenantId:    tenant.TenantUUID.String(),
		Name:        tenant.Name,
		DisplayName: tenant.DisplayName,
		Description: tenant.Description,
		Status:      tenant.Status,
		IsSystem:    tenant.IsSystem,
		Metadata:    jsonStruct(tenant.Metadata),
		CreatedAt:   timestamppb.New(tenant.CreatedAt),
		UpdatedAt:   timestamppb.New(tenant.UpdatedAt),
	}
}

func tenantMemberProto(member *TenantMemberServiceDataResult) *authv1.TenantMember {
	if member == nil {
		return nil
	}
	return &authv1.TenantMember{
		TenantMemberId: member.TenantMemberUUID.String(),
		Role:           member.Role,
		User:           tenantMemberUserProto(member.User),
		CreatedAt:      timestamppb.New(member.CreatedAt),
		UpdatedAt:      timestamppb.New(member.UpdatedAt),
	}
}

func tenantMemberUserProto(user *MemberUser) *authv1.TenantMemberUser {
	if user == nil {
		return nil
	}
	return &authv1.TenantMemberUser{
		UserId:          user.UserUUID.String(),
		Username:        user.Username,
		Fullname:        user.Fullname,
		Email:           user.Email,
		Phone:           user.Phone,
		IsEmailVerified: user.IsEmailVerified,
		IsPhoneVerified: user.IsPhoneVerified,
		Status:          user.Status,
		Metadata:        jsonStruct(user.Metadata),
		CreatedAt:       timestamppb.New(user.CreatedAt),
		UpdatedAt:       timestamppb.New(user.UpdatedAt),
	}
}

func jsonStruct(raw []byte) *structpb.Struct {
	if len(raw) == 0 {
		return nil
	}
	var values map[string]any
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil
	}
	result, _ := structpb.NewStruct(values)
	return result
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func optionalBool(value *bool) *bool {
	return value
}
