package iam

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// RoleHandler handles HTTP requests for role management.
// All endpoints are tenant-scoped - the middleware validates user access to the tenant
// and sets it in the request context. The service layer ensures roles belong to the tenant.
type RoleHandler struct {
	service     RoleService
	auditLogger auditlog.ManagementAuditLogger
}

// NewRoleHandler creates a new instance of RoleHandler.
func NewRoleHandler(service RoleService) *RoleHandler {
	return &RoleHandler{service: service}
}

// SetAuditLogger wires the management audit logger into the handler.
func (h *RoleHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

func (h *RoleHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	auditlog.Record(r, h.auditLogger, tenantID, actorUserID, action, resourceType, resourceID, resourceUUID, changes, outcome)
}

// Get retrieves all roles for the tenant with optional filtering and pagination.
// Tenant access is validated by middleware; this handler only needs to extract tenant from context.
// The service layer filters roles by tenant_id to ensure data isolation.
func (h *RoleHandler) Get(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract query parameters
	q := r.URL.Query()

	// Parse pagination parameters

	// Parse boolean filters for default and system roles
	var isDefault, isSystem *bool
	if v := q.Get("is_default"); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err == nil {
			isDefault = &parsed
		}
	}
	if v := q.Get("is_system"); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err == nil {
			isSystem = &parsed
		}
	}

	// Parse status filter
	var status []string
	if v := q.Get("status"); v != "" {
		status = strings.Split(v, ",")
	}

	// Build filter DTO with all query parameters
	reqParams := RoleFilterDTO{
		Search:               ptr.PtrOrNil(q.Get("search")),
		Name:                 ptr.PtrOrNil(q.Get("name")),
		Description:          ptr.PtrOrNil(q.Get("description")),
		IsDefault:            isDefault,
		IsSystem:             isSystem,
		Status:               status,
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	// Validate filter parameters
	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Build service filter
	roleFilter := RoleServiceGetFilter{
		Search:      reqParams.Search,
		Name:        reqParams.Name,
		Description: reqParams.Description,
		IsDefault:   reqParams.IsDefault,
		IsSystem:    reqParams.IsSystem,
		Status:      reqParams.Status,
		TenantID:    tenant.TenantID,
		Page:        reqParams.Page,
		Limit:       reqParams.Limit,
		SortBy:      reqParams.SortBy,
		SortOrder:   reqParams.SortOrder,
	}

	// Fetch roles from service - service filters by tenant_id
	result, err := h.service.Get(r.Context(), roleFilter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch roles", err)
		return
	}

	// Convert service results to DTOs
	rows := make([]RoleResponseDTO, len(result.Data))
	for i, r := range result.Data {
		rows[i] = toRoleResponseDTO(r)
	}

	// Build paginated response
	response := PaginatedResponseDTO[RoleResponseDTO]{
		Rows:       rows,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}

	resp.Success(w, response, "Roles fetched successfully")
}

// GetByUUID retrieves a specific role by UUID.
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant.
func (h *RoleHandler) GetByUUID(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Fetch role - service validates it belongs to tenant
	role, err := h.service.GetByUUID(r.Context(), roleUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Role not found", err)
		return
	}

	resp.Success(w, toRoleResponseDTO(*role), "Role fetched successfully")
}

// Create creates a new role for the tenant.
// Tenant access is validated by middleware.
// The role is automatically associated with the tenant from context.
func (h *RoleHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract authenticated user from context (needed for audit tracking)
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Decode request body
	var req RoleCreateOrUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	// Validate request data
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Create role associated with tenant
	role, err := h.service.Create(r.Context(), req.Name, req.Description, false, false, req.Status, tenant.TenantUUID.String(), UserActor(user.UserUUID))
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create role", err)
		return
	}

	dto := toRoleResponseDTO(*role)
	changesJSON, _ := json.Marshal(map[string]any{"after": dto})
	h.logAudit(r, tenant.TenantID, &user.UserID, "role.create", "role", role.RoleUUID.String(), &role.RoleUUID, string(changesJSON), "success")
	resp.Created(w, dto, "Role created successfully")
}

// Update updates an existing role.
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant before updating.
func (h *RoleHandler) Update(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract authenticated user from context (needed for audit tracking)
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Decode request body
	var req RoleCreateOrUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	// Validate request data
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Update role - service validates it belongs to tenant
	role, err := h.service.Update(r.Context(), roleUUID, tenant.TenantID, req.Name, req.Description, false, false, req.Status, UserActor(user.UserUUID))
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update role", err)
		return
	}

	dto := toRoleResponseDTO(*role)
	changesJSON, _ := json.Marshal(map[string]any{"update": req, "after": dto})
	h.logAudit(r, tenant.TenantID, &user.UserID, "role.update", "role", role.RoleUUID.String(), &role.RoleUUID, string(changesJSON), "success")
	resp.Success(w, dto, "Role updated successfully")
}

// SetStatus updates the status of a role (active/inactive).
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant before updating status.
func (h *RoleHandler) SetStatus(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract authenticated user from context (needed for audit tracking)
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Decode request body
	var req RoleSetStatusRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Update role status - service validates it belongs to tenant
	role, err := h.service.SetStatusByUUID(r.Context(), roleUUID, tenant.TenantID, req.Status, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update role", err)
		return
	}

	dto := toRoleResponseDTO(*role)
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"status": req.Status}})
	h.logAudit(r, tenant.TenantID, &user.UserID, "role.set_status", "role", role.RoleUUID.String(), &role.RoleUUID, string(changesJSON), "success")
	resp.Success(w, dto, "Role updated successfully")
}

// Delete soft-deletes a role.
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant before deletion.
func (h *RoleHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract authenticated user from context (needed for audit tracking)
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Delete role - service validates it belongs to tenant
	role, err := h.service.DeleteByUUID(r.Context(), roleUUID, tenant.TenantID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to delete role", err)
		return
	}

	dto := toRoleResponseDTO(*role)
	changesJSON, _ := json.Marshal(map[string]any{"before": map[string]any{"id": roleUUID.String()}})
	h.logAudit(r, tenant.TenantID, &user.UserID, "role.delete", "role", roleUUID.String(), &roleUUID, string(changesJSON), "success")
	resp.Success(w, dto, "Role deleted successfully")
}

// GetPermissions retrieves all permissions assigned to a role with optional filtering and pagination.
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant.
func (h *RoleHandler) GetPermissions(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Extract query parameters
	q := r.URL.Query()

	// Parse pagination parameters

	// Parse status filter
	var status *string
	if v := q.Get("status"); v != "" {
		status = &v
	}

	// Build pagination DTO
	reqParams := pagination.ParseQuery(r)

	// Validate pagination parameters
	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Build service filter
	filter := RoleServiceGetPermissionsFilter{
		RoleUUID:  roleUUID,
		Status:    status,
		TenantID:  tenant.TenantID,
		Page:      reqParams.Page,
		Limit:     reqParams.Limit,
		SortBy:    reqParams.SortBy,
		SortOrder: reqParams.SortOrder,
	}

	// Fetch permissions from service - service validates role belongs to tenant
	result, err := h.service.GetRolePermissions(r.Context(), filter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch role permissions", err)
		return
	}

	// Convert service results to DTOs
	rows := make([]PermissionResponseDTO, len(result.Data))
	for i, p := range result.Data {
		permDTO := PermissionResponseDTO{
			PermissionUUID: p.PermissionUUID,
			Name:           p.Name,
			Description:    p.Description,
			Status:         p.Status,
			IsSystem:       p.IsSystem,
			CreatedAt:      p.CreatedAt,
			UpdatedAt:      p.UpdatedAt,
		}
		// Include API details if available
		if p.API != nil {
			permDTO.API = &APIResponseDTO{
				APIUUID:     p.API.APIUUID,
				Name:        p.API.Name,
				DisplayName: p.API.DisplayName,
				Description: p.API.Description,
				Identifier:  p.API.Identifier,
				Status:      p.API.Status,
				CreatedAt:   p.API.CreatedAt,
				UpdatedAt:   p.API.UpdatedAt,
			}
		}
		rows[i] = permDTO
	}

	// Build paginated response
	response := PaginatedResponseDTO[PermissionResponseDTO]{
		Rows:       rows,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}

	resp.Success(w, response, "Role permissions fetched successfully")
}

// AddPermissions adds one or more permissions to a role.
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant before adding permissions.
func (h *RoleHandler) AddPermissions(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract authenticated user from context (needed for audit tracking)
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Decode request body
	var req RoleAddPermissionsRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	// Validate request data
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Add permissions to role - service validates role belongs to tenant
	role, err := h.service.AddRolePermissions(r.Context(), roleUUID, tenant.TenantID, req.Permissions, UserActor(user.UserUUID))
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to add permissions to role", err)
		return
	}

	dto := toRoleResponseDTO(*role)
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"permissions": req.Permissions}})
	h.logAudit(r, tenant.TenantID, &user.UserID, "role.add_permissions", "role", roleUUID.String(), &roleUUID, string(changesJSON), "success")
	resp.Success(w, dto, "Permissions added to role successfully")
}

// RemovePermission removes a specific permission from a role.
// Tenant access is validated by middleware.
// The service layer verifies the role belongs to the tenant before removing the permission.
func (h *RoleHandler) RemovePermission(w http.ResponseWriter, r *http.Request) {
	// Tenant is already validated by middleware - just extract from context
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Extract authenticated user from context (needed for audit tracking)
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Extract and validate role UUID from URL parameter
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}

	// Extract and validate permission UUID from URL parameter
	permissionUUID, err := uuid.Parse(chi.URLParam(r, "permission_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid permission UUID")
		return
	}

	// Remove permission from role - service validates role belongs to tenant
	role, err := h.service.RemoveRolePermissions(r.Context(), roleUUID, tenant.TenantID, permissionUUID, UserActor(user.UserUUID))
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to remove permission from role", err)
		return
	}

	dto := toRoleResponseDTO(*role)
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"removed_permission": permissionUUID.String()}})
	h.logAudit(r, tenant.TenantID, &user.UserID, "role.remove_permission", "role", roleUUID.String(), &roleUUID, string(changesJSON), "success")
	resp.Success(w, dto, "Permission removed from role successfully")
}

// AttachPolicy attaches a policy to a role (IAM-008): every user holding the
// role becomes a principal of it for PDP decisions.
func (h *RoleHandler) AttachPolicy(w http.ResponseWriter, r *http.Request) {
	h.changePolicy(w, r, true)
}

// DetachPolicy removes a policy from a role.
func (h *RoleHandler) DetachPolicy(w http.ResponseWriter, r *http.Request) {
	h.changePolicy(w, r, false)
}

func (h *RoleHandler) changePolicy(w http.ResponseWriter, r *http.Request, attach bool) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth == nil || tenant == nil || auth.User == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant or user not found in context")
		return
	}
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}
	policyUUID, err := uuid.Parse(chi.URLParam(r, "policy_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid policy UUID")
		return
	}

	action, change, msg := "role.attach_policy", h.service.AttachPolicy, "Policy attached to role successfully"
	if !attach {
		action, change, msg = "role.detach_policy", h.service.DetachPolicy, "Policy detached from role successfully"
	}
	if err := change(r.Context(), roleUUID, policyUUID, tenant.TenantID, auth.User.UserID); err != nil {
		resp.HandleServiceError(w, r, "Failed to change role policy", err)
		return
	}
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"role_id": roleUUID.String(), "policy_id": policyUUID.String()}})
	h.logAudit(r, tenant.TenantID, &auth.User.UserID, action, "role", roleUUID.String(), &roleUUID, string(changesJSON), "success")
	resp.Success(w, nil, msg)
}

// ListPolicies lists the policies attached to a role (UIX-007).
//
// GET /roles/{role_uuid}/policies
func (h *RoleHandler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}
	roleUUID, err := uuid.Parse(chi.URLParam(r, "role_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid role UUID")
		return
	}
	policies, err := h.service.ListPolicies(r.Context(), roleUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to list role policies", err)
		return
	}
	out := make([]PolicyResponseDTO, 0, len(policies))
	for _, p := range policies {
		out = append(out, toPolicyResponseDTO(p))
	}
	resp.Success(w, out, "Role policies fetched successfully")
}

// ListRolesByPolicy lists the roles a policy is attached to (UIX-007).
//
// GET /policies/{policy_uuid}/roles
func (h *RoleHandler) ListRolesByPolicy(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}
	policyUUID, err := uuid.Parse(chi.URLParam(r, "policy_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid policy UUID")
		return
	}
	roles, err := h.service.ListRolesByPolicy(r.Context(), policyUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to list policy roles", err)
		return
	}
	out := make([]RoleResponseDTO, 0, len(roles))
	for _, role := range roles {
		out = append(out, toRoleResponseDTO(role))
	}
	resp.Success(w, out, "Policy roles fetched successfully")
}

// toRoleResponseDTO converts a service result to a role response DTO.
func toRoleResponseDTO(r RoleServiceDataResult) RoleResponseDTO {
	result := RoleResponseDTO{
		RoleUUID:    r.RoleUUID,
		Name:        r.Name,
		Description: r.Description,
		IsDefault:   r.IsDefault,
		IsSystem:    r.IsSystem,
		Status:      r.Status,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
	// Map permissions if present
	if r.Permissions != nil {
		permissions := make([]PermissionResponseDTO, len(*r.Permissions))
		for i, permission := range *r.Permissions {
			permissions[i] = PermissionResponseDTO{
				PermissionUUID: permission.PermissionUUID,
				Name:           permission.Name,
				Description:    permission.Description,
				Status:         permission.Status,
				IsSystem:       permission.IsSystem,
				CreatedAt:      permission.CreatedAt,
				UpdatedAt:      permission.UpdatedAt,
			}
		}
		result.Permissions = &permissions
	}
	return result
}
