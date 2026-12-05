package iam

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/grpcutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type ServiceGRPCHandler struct {
	authv1.UnimplementedServiceServiceServer
	tenantService        TenantResolver
	serviceService       ServiceService
	authorizationService ServiceAuthorizationService
}

func NewServiceGRPCHandler(tenantService TenantResolver, serviceService ServiceService, authorizationService ServiceAuthorizationService) *ServiceGRPCHandler {
	return &ServiceGRPCHandler{tenantService: tenantService, serviceService: serviceService, authorizationService: authorizationService}
}

func (h *ServiceGRPCHandler) GetMyPolicyBundle(ctx context.Context, req *authv1.GetMyPolicyBundleRequest) (*authv1.GetMyPolicyBundleResponse, error) {
	identity, ok := serviceIdentityFromContext(ctx)
	if !ok {
		return nil, apperror.ToGRPCError(apperror.NewUnauthorized("service token required"))
	}
	if h.authorizationService == nil {
		return nil, apperror.ToGRPCError(apperror.NewInternal("authorization service unavailable", nil))
	}

	bundle, etag, err := h.authorizationService.PolicyBundle(ctx, identity)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	if req.GetIfNoneMatch() == etag {
		return &authv1.GetMyPolicyBundleResponse{Etag: etag, NotModified: true}, nil
	}
	protoBundle := servicePolicyBundleProto(bundle)
	return &authv1.GetMyPolicyBundleResponse{Bundle: protoBundle, Etag: etag}, nil
}

func (h *ServiceGRPCHandler) ListServices(ctx context.Context, req *authv1.ListServicesRequest) (*authv1.ListServicesResponse, error) {
	scope, err := h.resolveTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}
	dto := ServiceFilterDTO{
		Name:                 grpcutil.OptionalString(req.GetName()),
		DisplayName:          grpcutil.OptionalString(req.GetDisplayName()),
		Description:          grpcutil.OptionalString(req.GetDescription()),
		Version:              grpcutil.OptionalString(req.GetVersion()),
		Status:               req.GetStatus(),
		IsSystem:             req.IsSystem,
		PaginationRequestDTO: grpcutil.Pagination(req.GetPagination()),
	}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.serviceService.Get(ctx, ServiceServiceGetFilter{
		Name:        dto.Name,
		DisplayName: dto.DisplayName,
		Description: dto.Description,
		Version:     dto.Version,
		Status:      dto.Status,
		IsSystem:    dto.IsSystem,
		TenantID:    &scope.TenantID,
		Page:        dto.Page,
		Limit:       dto.Limit,
		SortBy:      dto.SortBy,
		SortOrder:   dto.SortOrder,
	})
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	rows := make([]*authv1.Service, len(result.Data))
	for i := range result.Data {
		rows[i] = serviceProto(&result.Data[i])
	}
	return &authv1.ListServicesResponse{Services: rows, Page: grpcutil.PageProto(result.Total, result.Page, result.Limit, result.TotalPages)}, nil
}

func serviceIdentityFromContext(ctx context.Context) (ServiceIdentity, bool) {
	claims := middleware.JWTClaimsFromContext(ctx)
	// A delegated token (act) is not the service's own identity: its authority is
	// the service's policies bounded by the user, which a bundle cannot express.
	if claims == nil || claims.Actor != "" {
		return ServiceIdentity{}, false
	}
	serviceName := authorizationPrincipal(claims)
	if serviceName == "" {
		return ServiceIdentity{}, false
	}
	// TenantID is REQUIRED by PolicyBundle: a service name is unique per tenant, so
	// resolving without one used to fall back to a global lookup that returned the
	// system tenant's service. This path builds the identity by hand (the REST twin
	// is in handler_authorization.go), so the claim has to be mapped here too.
	return ServiceIdentity{
		ServiceName: serviceName,
		ClientID:    claims.ClientID,
		TenantID:    claims.TenantID,
	}, true
}

func servicePolicyBundleProto(bundle *PolicyBundle) *authv1.ServicePolicyBundle {
	if bundle == nil {
		return nil
	}
	policies := make([]*structpb.Struct, 0, len(bundle.Policies))
	for _, policy := range bundle.Policies {
		policies = append(policies, policyDocumentStruct(policy))
	}
	return &authv1.ServicePolicyBundle{
		Service:     bundle.Service,
		Version:     bundle.Version,
		Policies:    policies,
		GeneratedAt: timestamppb.New(bundle.GeneratedAt),
	}
}

func policyDocumentStruct(policy PolicyDocument) *structpb.Struct {
	statements := make([]any, 0, len(policy.Statement))
	for _, statement := range policy.Statement {
		statements = append(statements, map[string]any{
			"effect":   statement.Effect,
			"action":   stringValues(statement.Action),
			"resource": stringValues(statement.Resource),
		})
	}
	result, _ := structpb.NewStruct(map[string]any{
		"version":   policy.Version,
		"statement": statements,
	})
	return result
}

func stringValues(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func (h *ServiceGRPCHandler) GetService(ctx context.Context, req *authv1.GetServiceRequest) (*authv1.GetServiceResponse, error) {
	scope, id, err := h.resolveTenantAndUUID(ctx, req.GetTenantId(), req.GetServiceId(), "Service UUID")
	if err != nil {
		return nil, err
	}
	result, err := h.serviceService.GetByUUID(ctx, id, scope.TenantID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.GetServiceResponse{Service: serviceProto(result)}, nil
}

func (h *ServiceGRPCHandler) CreateService(ctx context.Context, req *authv1.CreateServiceRequest) (*authv1.CreateServiceResponse, error) {
	scope, err := h.resolveTenant(ctx, req.GetTenantId())
	if err != nil {
		return nil, err
	}
	// The tenant boundary is enforced BEFORE the ledger claim so a caller that may
	// not act on this tenant cannot consume — or occupy — a key it may not spend.
	dto := ServiceCreateOrUpdateRequestDTO{Name: req.GetName(), DisplayName: req.GetDisplayName(), Description: req.GetDescription(), Version: req.GetVersion(), Status: req.GetStatus()}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.serviceService.Create(ctx, dto.Name, dto.DisplayName, dto.Description, dto.Version, false, dto.Status, scope.TenantID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.CreateServiceResponse{Service: serviceProto(result)}, nil
}

func (h *ServiceGRPCHandler) UpdateService(ctx context.Context, req *authv1.UpdateServiceRequest) (*authv1.UpdateServiceResponse, error) {
	scope, id, err := h.resolveTenantAndUUID(ctx, req.GetTenantId(), req.GetServiceId(), "Service UUID")
	if err != nil {
		return nil, err
	}
	dto := ServiceCreateOrUpdateRequestDTO{Name: req.GetName(), DisplayName: req.GetDisplayName(), Description: req.GetDescription(), Version: req.GetVersion(), Status: req.GetStatus()}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.serviceService.Update(ctx, id, scope.TenantID, dto.Name, dto.DisplayName, dto.Description, dto.Version, false, dto.Status)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.UpdateServiceResponse{Service: serviceProto(result)}, nil
}

func (h *ServiceGRPCHandler) SetServiceStatus(ctx context.Context, req *authv1.SetServiceStatusRequest) (*authv1.SetServiceStatusResponse, error) {
	scope, id, err := h.resolveTenantAndUUID(ctx, req.GetTenantId(), req.GetServiceId(), "Service UUID")
	if err != nil {
		return nil, err
	}
	dto := ServiceStatusUpdateRequestDTO{Status: req.GetStatus()}
	if err := dto.Validate(); err != nil {
		return nil, apperror.ToGRPCError(apperror.NewValidation(err.Error()))
	}
	result, err := h.serviceService.SetStatusByUUID(ctx, id, scope.TenantID, dto.Status)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.SetServiceStatusResponse{Service: serviceProto(result)}, nil
}

func (h *ServiceGRPCHandler) DeleteService(ctx context.Context, req *authv1.DeleteServiceRequest) (*authv1.DeleteServiceResponse, error) {
	scope, id, err := h.resolveTenantAndUUID(ctx, req.GetTenantId(), req.GetServiceId(), "Service UUID")
	if err != nil {
		return nil, err
	}
	result, err := h.serviceService.DeleteByUUID(ctx, id, scope.TenantID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.DeleteServiceResponse{Service: serviceProto(result)}, nil
}

func (h *ServiceGRPCHandler) AssignServicePolicy(ctx context.Context, req *authv1.AssignServicePolicyRequest) (*authv1.AssignServicePolicyResponse, error) {
	scope, serviceUUID, policyUUID, err := h.resolveServicePolicyScope(ctx, req.GetTenantId(), req.GetServiceId(), req.GetPolicyId())
	if err != nil {
		return nil, err
	}
	principal, err := middleware.GRPCActorOrService(ctx, "attaching a policy")
	if err != nil {
		return nil, err
	}
	// A human is held to containment; a service principal's grant is the PDP
	// decision on this RPC (core's steward wires catalog policies this way).
	var actorUserID *int64
	if principal.User != nil {
		actorUserID = &principal.User.UserID
	}
	if err := h.serviceService.AssignPolicy(ctx, serviceUUID, policyUUID, scope.TenantID, actorUserID); err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.AssignServicePolicyResponse{Assigned: true}, nil
}

func (h *ServiceGRPCHandler) RemoveServicePolicy(ctx context.Context, req *authv1.RemoveServicePolicyRequest) (*authv1.RemoveServicePolicyResponse, error) {
	scope, serviceUUID, policyUUID, err := h.resolveServicePolicyScope(ctx, req.GetTenantId(), req.GetServiceId(), req.GetPolicyId())
	if err != nil {
		return nil, err
	}
	principal, err := middleware.GRPCActorOrService(ctx, "detaching a policy")
	if err != nil {
		return nil, err
	}
	// A human may not detach from a system service; a service principal (core)
	// is gated by the PDP on this RPC.
	var actorUserID *int64
	if principal.User != nil {
		actorUserID = &principal.User.UserID
	}
	if err := h.serviceService.RemovePolicy(ctx, serviceUUID, policyUUID, scope.TenantID, actorUserID); err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	return &authv1.RemoveServicePolicyResponse{Removed: true}, nil
}

func (h *ServiceGRPCHandler) resolveTenant(ctx context.Context, tenantUUID string) (*tenant.TenantServiceDataResult, error) {
	parsed, err := grpcutil.ParseUUID(tenantUUID, "Tenant UUID")
	if err != nil {
		return nil, err
	}
	result, err := h.tenantService.GetByUUID(ctx, parsed)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}
	// This handler resolves the tenant itself rather than through resolveIAMTenant,
	// so the boundary check has to be applied here too — otherwise the service RPCs
	// would be the one IAM surface where a caller can still name any tenant.
	if err := assertCallerMayActOnTenant(ctx, result.TenantID); err != nil {
		return nil, err
	}
	return result, nil
}

func (h *ServiceGRPCHandler) resolveTenantAndUUID(ctx context.Context, tenantUUID string, value string, label string) (*tenant.TenantServiceDataResult, uuid.UUID, error) {
	scope, err := h.resolveTenant(ctx, tenantUUID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	parsed, err := grpcutil.ParseUUID(value, label)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return scope, parsed, nil
}

func (h *ServiceGRPCHandler) resolveServicePolicyScope(ctx context.Context, tenantUUID string, serviceValue string, policyValue string) (*tenant.TenantServiceDataResult, uuid.UUID, uuid.UUID, error) {
	scope, serviceUUID, err := h.resolveTenantAndUUID(ctx, tenantUUID, serviceValue, "Service UUID")
	if err != nil {
		return nil, uuid.Nil, uuid.Nil, err
	}
	policyUUID, err := grpcutil.ParseUUID(policyValue, "Policy UUID")
	if err != nil {
		return nil, uuid.Nil, uuid.Nil, err
	}
	return scope, serviceUUID, policyUUID, nil
}
