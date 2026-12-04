package event

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// ManagementHandler handles event route and replay admin HTTP requests.
type ManagementHandler struct {
	eventRouteService EventRouteService
}

// NewManagementHandler creates a new ManagementHandler.
func NewManagementHandler(eventRouteService EventRouteService) *ManagementHandler {
	return &ManagementHandler{eventRouteService: eventRouteService}
}

// ListEventRoutes returns all broker routes for the current tenant.
//
// GET /event-routes
func (h *ManagementHandler) ListEventRoutes(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	routes, err := h.eventRouteService.ListByTenant(r.Context(), tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to list event routes", err)
		return
	}

	result := make([]eventRouteResponseDTO, len(routes))
	for i, rt := range routes {
		result[i] = eventRouteResponseDTO{
			UUID:          rt.EventRouteUUID,
			EventTypeUUID: rt.EventTypeUUID,
			EventTypeKey:  rt.EventTypeKey,
			Channel:       rt.Channel,
			Enabled:       rt.Enabled,
			CreatedAt:     rt.CreatedAt,
			UpdatedAt:     rt.UpdatedAt,
		}
	}

	resp.Success(w, result, "Event routes retrieved successfully")
}

// GetEventRoute returns a single event route by UUID.
//
// GET /event-routes/{event_route_uuid}
func (h *ManagementHandler) GetEventRoute(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	eventRouteUUID, err := uuid.Parse(chi.URLParam(r, "event_route_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid event route UUID")
		return
	}

	route, err := h.eventRouteService.GetByUUID(r.Context(), tenant.TenantID, eventRouteUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to get event route", err)
		return
	}

	response := eventRouteResponseDTO{
		UUID:          route.EventRouteUUID,
		EventTypeUUID: route.EventTypeUUID,
		EventTypeKey:  route.EventTypeKey,
		Channel:       route.Channel,
		Enabled:       route.Enabled,
		CreatedAt:     route.CreatedAt,
		UpdatedAt:     route.UpdatedAt,
	}
	resp.Success(w, response, "Event route retrieved successfully")
}

// CreateEventRoute creates a new broker route for the tenant.
//
// POST /event-routes
func (h *ManagementHandler) CreateEventRoute(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	var req eventRouteRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if req.EventTypeUUID == "" {
		resp.Error(w, http.StatusBadRequest, "event_type_id is required")
		return
	}

	result, err := h.eventRouteService.Create(r.Context(), tenant.TenantID, req.EventTypeUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create event route", err)
		return
	}

	resp.Created(w, eventRouteResponseDTO{
		UUID:          result.EventRouteUUID,
		EventTypeUUID: result.EventTypeUUID,
		EventTypeKey:  result.EventTypeKey,
		Channel:       result.Channel,
		Enabled:       result.Enabled,
		CreatedAt:     result.CreatedAt,
		UpdatedAt:     result.UpdatedAt,
	}, "Event route created successfully")
}

// UpdateEventRoute updates an existing broker route.
//
// PUT /event-routes/{event_route_uuid}
func (h *ManagementHandler) UpdateEventRoute(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	routeUUIDStr := chi.URLParam(r, "event_route_uuid")
	routeUUID, err := uuid.Parse(routeUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid event route UUID")
		return
	}

	var req eventRouteRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	result, err := h.eventRouteService.Update(r.Context(), tenant.TenantID, routeUUID, enabled)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update event route", err)
		return
	}

	resp.Success(w, eventRouteResponseDTO{
		UUID:          result.EventRouteUUID,
		EventTypeUUID: result.EventTypeUUID,
		EventTypeKey:  result.EventTypeKey,
		Channel:       result.Channel,
		Enabled:       result.Enabled,
		CreatedAt:     result.CreatedAt,
		UpdatedAt:     result.UpdatedAt,
	}, "Event route updated successfully")
}

// DeleteEventRoute deletes a broker route.
//
// DELETE /event-routes/{event_route_uuid}
func (h *ManagementHandler) DeleteEventRoute(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	routeUUIDStr := chi.URLParam(r, "event_route_uuid")
	routeUUID, err := uuid.Parse(routeUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid event route UUID")
		return
	}

	if err := h.eventRouteService.Delete(r.Context(), tenant.TenantID, routeUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to delete event route", err)
		return
	}

	resp.Success(w, nil, "Event route deleted successfully")
}
