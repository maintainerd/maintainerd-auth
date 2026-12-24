package auditlog

import (
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// ManagementAuditLogHandler handles HTTP requests for the management audit log.
type ManagementAuditLogHandler struct {
	service ManagementAuditLogReader
}

// NewManagementAuditLogHandler creates a ManagementAuditLogHandler backed by service.
func NewManagementAuditLogHandler(service ManagementAuditLogReader) *ManagementAuditLogHandler {
	return &ManagementAuditLogHandler{service: service}
}

// List retrieves management audit log entries with pagination and filtering.
//
// GET /management-audit-log
//
// Query params: search (action or resource type, max 100 characters),
// resource_type, action, outcome, actor_user_id, page, limit (max 100).
func (h *ManagementAuditLogHandler) List(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	const maxLimit = 100
	filter := ManagementAuditLogFilter{
		Page:  1,
		Limit: 20,
	}

	if v := r.URL.Query().Get("resource_type"); v != "" {
		filter.ResourceType = v
	}
	if v := r.URL.Query().Get("action"); v != "" {
		filter.Action = v
	}
	if v := r.URL.Query().Get("outcome"); v != "" {
		filter.Outcome = v
	}
	if v := r.URL.Query().Get("search"); v != "" {
		if utf8.RuneCountInString(v) > database.MaxSearchLength {
			resp.Error(w, http.StatusBadRequest, "Search must be at most 100 characters")
			return
		}
		filter.Search = &v
	}
	if v := r.URL.Query().Get("sort_by"); v != "" {
		filter.SortBy = v
	}
	if v := r.URL.Query().Get("sort_order"); v != "" {
		filter.SortOrder = v
	}
	if v := r.URL.Query().Get("actor_user_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			filter.ActorUserID = &n
		}
	}
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			filter.Page = n
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			filter.Limit = n
		}
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > maxLimit {
		filter.Limit = maxLimit
	}

	logs, total, estimate, err := h.service.List(r.Context(), tenant.TenantID, filter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to retrieve audit log", err)
		return
	}

	dtos := make([]ManagementAuditLogResponseDTO, 0, len(logs))
	for _, l := range logs {
		dtos = append(dtos, toManagementAuditLogResponseDTO(l))
	}

	resp.Success(w, PaginatedResponseDTO[ManagementAuditLogResponseDTO]{
		Rows:            dtos,
		Total:           total,
		Page:            filter.Page,
		Limit:           filter.Limit,
		TotalPages:      totalPages(total, filter.Limit),
		TotalIsEstimate: estimate,
	}, "Management audit log retrieved successfully")
}

// ResourceTypes lists the distinct resource types in the tenant's log, so the
// console's Resource filter offers every value the list can hold.
//
// GET /management-audit-log/resource-types
func (h *ManagementAuditLogHandler) ResourceTypes(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	types, err := h.service.ResourceTypes(r.Context(), tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to retrieve audit log resource types", err)
		return
	}
	if types == nil {
		types = []string{}
	}

	resp.Success(w, types, "Audit log resource types retrieved successfully")
}

// Get retrieves one management audit log entry by UUID.
//
// GET /management-audit-log/{audit_log_uuid}
func (h *ManagementAuditLogHandler) Get(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	auditLogUUID, err := uuid.Parse(chi.URLParam(r, "audit_log_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid audit log UUID")
		return
	}

	log, err := h.service.Get(r.Context(), tenant.TenantID, auditLogUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to retrieve audit log entry", err)
		return
	}
	if log == nil {
		resp.Error(w, http.StatusNotFound, "Audit log entry not found")
		return
	}

	resp.Success(w, toManagementAuditLogResponseDTO(*log), "Management audit log entry retrieved successfully")
}

func toManagementAuditLogResponseDTO(l ManagementAuditLog) ManagementAuditLogResponseDTO {
	dto := ManagementAuditLogResponseDTO{
		UUID:            l.ManagementAuditLogUUID.String(),
		Action:          l.Action,
		ResourceType:    l.ResourceType,
		ResourceID:      l.ResourceID,
		Outcome:         l.Outcome,
		CreatedAt:       l.CreatedAt.UTC().Format(time.RFC3339),
		ActorUserName:   l.ActorUserName,
		ActorClientName: l.ActorClientName,
		Changes:         string(l.Changes),
		ErrorMessage:    l.ErrorMessage,
		TraceID:         l.TraceID,
	}
	if l.IPAddress != nil {
		dto.IPAddress = *l.IPAddress
	}
	return dto
}

func totalPages(total int64, limit int) int {
	if total <= 0 || limit <= 0 {
		return 0
	}
	return int((total + int64(limit) - 1) / int64(limit))
}
