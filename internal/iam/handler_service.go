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
)

// ServiceHandler handles service management operations.
//
// This handler manages services (external applications/systems) that integrate with
// the authentication system. Services can be public (available to all tenants) or
// tenant-specific. The handler supports CRUD operations, status management, and
// policy assignment for access control.
type ServiceHandler struct {
	service     ServiceService
	auditLogger auditlog.ManagementAuditLogger
}

// NewServiceHandler creates a new service handler instance.
func NewServiceHandler(service ServiceService) *ServiceHandler {
	return &ServiceHandler{service: service}
}

// SetAuditLogger wires the management audit logger into the handler.
func (h *ServiceHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

func (h *ServiceHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	if h.auditLogger == nil {
		return
	}
	_ = h.auditLogger.Log(r.Context(), auditlog.LogEntry{
		TenantID:     tenantID,
		ActorUserID:  actorUserID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		ResourceUUID: resourceUUID,
		Changes:      changes,
		Outcome:      outcome,
	})
}

// Get retrieves all services with pagination and filters.
//
// GET /services
//
// Returns a paginated list of services. Supports filtering by name, display name,
// description, version, status, and flags (is_public, is_default, is_system).
// Public services are available to all tenants, while non-public services are tenant-specific.
func (h *ServiceHandler) Get(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse query parameters
	q := r.URL.Query()

	// Parse pagination parameters

	// Parse filter flags
	var isSystem *bool
	var status []string
	if v := q.Get("is_system"); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			isSystem = &parsed
		}
	}
	if v := q.Get("status"); v != "" {
		// Parse comma-separated status values
		status = strings.Split(strings.ReplaceAll(v, " ", ""), ",")
	}

	// Build request DTO for validation
	reqParams := ServiceFilterDTO{
		Name:                 ptr.PtrOrNil(q.Get("name")),
		DisplayName:          ptr.PtrOrNil(q.Get("display_name")),
		Description:          ptr.PtrOrNil(q.Get("description")),
		Version:              ptr.PtrOrNil(q.Get("version")),
		Status:               status,
		IsSystem:             isSystem,
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	// Validate request parameters
	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Build service filter for query
	filter := ServiceServiceGetFilter{
		Name:        reqParams.Name,
		DisplayName: reqParams.DisplayName,
		Description: reqParams.Description,
		Version:     reqParams.Version,
		Status:      reqParams.Status,
		IsSystem:    reqParams.IsSystem,
		TenantID:    &tenant.TenantID,
		Page:        reqParams.Page,
		Limit:       reqParams.Limit,
		SortBy:      reqParams.SortBy,
		SortOrder:   reqParams.SortOrder,
	}

	// Fetch services from service layer
	result, err := h.service.Get(r.Context(), filter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch services", err)
		return
	}

	// Map service results to DTOs
	rows := make([]ServiceResponseDTO, len(result.Data))
	for i, s := range result.Data {
		rows[i] = toServiceResponseDTO(s)
	}

	// Build paginated response
	response := PaginatedResponseDTO[ServiceResponseDTO]{
		Rows:       rows,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}

	resp.Success(w, response, "Services fetched successfully")
}

// GetByUUID retrieves a specific service by its UUID.
//
// GET /services/{service_uuid}
//
// Returns detailed information about a single  Services can be public
// (available to all tenants) or tenant-specific.
func (h *ServiceHandler) GetByUUID(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate service UUID from URL parameter
	serviceUUID, err := uuid.Parse(chi.URLParam(r, "service_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid service UUID")
		return
	}

	// Fetch service by UUID
	svc, err := h.service.GetByUUID(r.Context(), serviceUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Service not found", err)
		return
	}

	// Build response
	dtoRes := toServiceResponseDTO(*svc)

	resp.Success(w, dtoRes, "Service fetched successfully")
}

// Create creates a new
//
// POST /services
//
// Creates a new service (external application/system). Services can be marked as public
// to make them available to all tenants, or kept tenant-specific. System and default
// flags are reserved for seeded services only.
func (h *ServiceHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Decode and validate request body
	var req ServiceCreateOrUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Create service
	svc, err := h.service.Create(
		r.Context(),
		req.Name,
		req.DisplayName,
		req.Description,
		req.Version,
		false, // isSystem - only set by seeders
		req.Status,
		tenant.TenantID,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create service", err)
		return
	}

	// Build response
	dtoRes := toServiceResponseDTO(*svc)
	var actorUserID *int64
	if authCtx := middleware.AuthFromRequest(r); authCtx.User != nil {
		actorUserID = &authCtx.User.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"after": dtoRes})
	h.logAudit(r, tenant.TenantID, actorUserID, "service.create", "service", svc.ServiceUUID.String(), &svc.ServiceUUID, string(changesJSON), "success")
	resp.Created(w, dtoRes, "Service created successfully")
}

// Update updates an existing
//
// PUT /services/{service_uuid}
//
// Updates service information including name, display name, description, version,
// status, and public visibility. System and default flags cannot be modified
// (reserved for seeded services).
func (h *ServiceHandler) Update(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate service UUID from URL parameter
	serviceUUID, err := uuid.Parse(chi.URLParam(r, "service_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid service UUID")
		return
	}

	// Decode and validate request body
	var req ServiceCreateOrUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Update service
	svc, err := h.service.Update(
		r.Context(),
		serviceUUID,
		tenant.TenantID,
		req.Name,
		req.DisplayName,
		req.Description,
		req.Version,
		false, // isSystem - only set by seeders
		req.Status,
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update service", err)
		return
	}

	// Build response
	dtoRes := toServiceResponseDTO(*svc)
	var actorUserID *int64
	if authCtx := middleware.AuthFromRequest(r); authCtx.User != nil {
		actorUserID = &authCtx.User.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"update": req, "after": dtoRes})
	h.logAudit(r, tenant.TenantID, actorUserID, "service.update", "service", svc.ServiceUUID.String(), &svc.ServiceUUID, string(changesJSON), "success")
	resp.Success(w, dtoRes, "Service updated successfully")
}

// SetStatus updates the status of a
//
// PATCH /services/{service_uuid}/status
//
// Updates only the status field of a service (e.g., active, inactive).
// This is a convenience endpoint for status-only updates.
func (h *ServiceHandler) SetStatus(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate service UUID from URL parameter
	serviceUUID, err := uuid.Parse(chi.URLParam(r, "service_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid service UUID")
		return
	}

	// Decode and validate request body
	var req ServiceStatusUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Update service status
	service, err := h.service.SetStatusByUUID(r.Context(), serviceUUID, tenant.TenantID, req.Status)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update service", err)
		return
	}

	// Build response
	dtoRes := toServiceResponseDTO(*service)
	var actorUserID *int64
	if authCtx := middleware.AuthFromRequest(r); authCtx.User != nil {
		actorUserID = &authCtx.User.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"status": req.Status}})
	h.logAudit(r, tenant.TenantID, actorUserID, "service.set_status", "service", service.ServiceUUID.String(), &service.ServiceUUID, string(changesJSON), "success")
	resp.Success(w, dtoRes, "Service updated successfully")
}

// Delete deletes a
//
// DELETE /services/{service_uuid}
//
// Permanently deletes a service from the system. This will also remove any
// associated policies and API relationships. System services cannot be deleted.
func (h *ServiceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate service UUID from URL parameter
	serviceUUID, err := uuid.Parse(chi.URLParam(r, "service_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid service UUID")
		return
	}

	// Delete service
	svc, err := h.service.DeleteByUUID(r.Context(), serviceUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to delete service", err)
		return
	}

	// Build response
	dtoRes := toServiceResponseDTO(*svc)
	var actorUserID *int64
	if authCtx := middleware.AuthFromRequest(r); authCtx.User != nil {
		actorUserID = &authCtx.User.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"before": map[string]any{"id": serviceUUID.String()}})
	h.logAudit(r, tenant.TenantID, actorUserID, "service.delete", "service", serviceUUID.String(), &serviceUUID, string(changesJSON), "success")
	resp.Success(w, dtoRes, "Service deleted successfully")
}

// Helper function for converting service data to response DTO

// toServiceResponseDTO converts a service result to a service response DTO.
func toServiceResponseDTO(s ServiceServiceDataResult) ServiceResponseDTO {
	return ServiceResponseDTO{
		ServiceUUID: s.ServiceUUID,
		Name:        s.Name,
		DisplayName: s.DisplayName,
		Description: s.Description,
		Version:     s.Version,
		Status:      s.Status,
		IsSystem:    s.IsSystem,
		APICount:    s.APICount,
		PolicyCount: s.PolicyCount,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.UpdatedAt,
	}
}

// AssignPolicy assigns a policy to a service for the tenant.
//
// POST /services/{service_uuid}/policies/{policy_uuid}
//
// Associates a policy with a service for access control. The policy and service
// must both belong to the same tenant. This enables fine-grained permission
// management for service access.
func (h *ServiceHandler) AssignPolicy(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate service UUID from URL parameter
	serviceUUID, err := uuid.Parse(chi.URLParam(r, "service_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid service UUID")
		return
	}

	// Parse and validate policy UUID from URL parameter
	policyUUID, err := uuid.Parse(chi.URLParam(r, "policy_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid policy UUID")
		return
	}

	// The acting human must hold what the policy grants (IAM-002).
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	// Assign policy to service (service validates tenant ownership)
	err = h.service.AssignPolicy(r.Context(), serviceUUID, policyUUID, tenant.TenantID, &user.UserID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to assign policy to service", err)
		return
	}

	var actorUserID *int64
	if authCtx := middleware.AuthFromRequest(r); authCtx.User != nil {
		actorUserID = &authCtx.User.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"service_id": serviceUUID.String(), "policy_id": policyUUID.String()}})
	h.logAudit(r, tenant.TenantID, actorUserID, "service.assign_policy", "service", serviceUUID.String(), &serviceUUID, string(changesJSON), "success")
	resp.Success(w, nil, "Policy assigned to service successfully")
}

// RemovePolicy removes a policy from a service for the tenant.
//
// DELETE /services/{service_uuid}/policies/{policy_uuid}
//
// Removes the association between a policy and a  This revokes the
// access control rules defined by that policy for the  The policy
// and service must belong to the tenant.
func (h *ServiceHandler) RemovePolicy(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context (middleware already validated access)
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse and validate service UUID from URL parameter
	serviceUUID, err := uuid.Parse(chi.URLParam(r, "service_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid service UUID")
		return
	}

	// Parse and validate policy UUID from URL parameter
	policyUUID, err := uuid.Parse(chi.URLParam(r, "policy_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid policy UUID")
		return
	}

	// Remove policy from service (service validates tenant ownership)
	err = h.service.RemovePolicy(r.Context(), serviceUUID, policyUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to remove policy from service", err)
		return
	}

	var actorUserID *int64
	if authCtx := middleware.AuthFromRequest(r); authCtx.User != nil {
		actorUserID = &authCtx.User.UserID
	}
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"service_id": serviceUUID.String(), "policy_id": policyUUID.String()}})
	h.logAudit(r, tenant.TenantID, actorUserID, "service.remove_policy", "service", serviceUUID.String(), &serviceUUID, string(changesJSON), "success")
	resp.Success(w, nil, "Policy removed from service successfully")
}
