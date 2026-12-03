package event

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Event Route Service (broker routing)
// ---------------------------------------------------------------------------

// EventRouteService manages per-tenant broker route configurations.
type EventRouteService interface {
	ListByTenant(ctx context.Context, tenantID int64) ([]EventRouteServiceResult, error)
	GetByUUID(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID) (*EventRouteServiceResult, error)
	Create(ctx context.Context, tenantID int64, eventTypeUUID string) (*EventRouteServiceResult, error)
	Update(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID, enabled bool) (*EventRouteServiceResult, error)
	Delete(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID) error
}

type EventRouteServiceResult struct {
	EventRouteUUID string
	EventTypeUUID  string
	EventTypeKey   string
	Channel        string
	Enabled        bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type eventRouteServiceImpl struct {
	eventRouteRepo EventRouteRepository
	eventTypeRepo  EventTypeRepository
	writeGate      *WriteGate
	db             *gorm.DB
}

func NewEventRouteService(db *gorm.DB, eventRouteRepo EventRouteRepository, eventTypeRepo EventTypeRepository, writeGate *WriteGate) EventRouteService {
	return &eventRouteServiceImpl{eventRouteRepo: eventRouteRepo, eventTypeRepo: eventTypeRepo, writeGate: writeGate, db: db}
}

func (s *eventRouteServiceImpl) ListByTenant(ctx context.Context, tenantID int64) ([]EventRouteServiceResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "eventRoute.list")
	defer span.End()

	routes, err := s.eventRouteRepo.FindByTenantID(tenantID)
	if err != nil {
		return nil, err
	}

	result := make([]EventRouteServiceResult, len(routes))
	for i, r := range routes {
		key := ""
		eventTypeUUID := ""
		if et, _ := s.eventTypeRepo.FindByID(r.EventTypeID); et != nil {
			key = et.Key
			eventTypeUUID = et.EventTypeUUID.String()
		}
		result[i] = EventRouteServiceResult{
			EventRouteUUID: r.EventRouteUUID.String(),
			EventTypeUUID:  eventTypeUUID,
			EventTypeKey:   key,
			Channel:        r.Channel,
			Enabled:        r.Enabled,
			CreatedAt:      r.CreatedAt,
			UpdatedAt:      r.UpdatedAt,
		}
	}
	return result, nil
}

func (s *eventRouteServiceImpl) GetByUUID(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID) (*EventRouteServiceResult, error) {
	route, err := s.eventRouteRepo.FindByUUID(eventRouteUUID)
	if err != nil {
		return nil, err
	}
	if route == nil {
		return nil, apperror.NewNotFound("event route not found")
	}
	if route.TenantID != tenantID {
		return nil, apperror.NewNotFound("event route not found")
	}
	key := ""
	eventTypeUUIDStr := ""
	if et, _ := s.eventTypeRepo.FindByID(route.EventTypeID); et != nil {
		key = et.Key
		eventTypeUUIDStr = et.EventTypeUUID.String()
	}
	return &EventRouteServiceResult{
		EventRouteUUID: route.EventRouteUUID.String(),
		EventTypeUUID:  eventTypeUUIDStr,
		EventTypeKey:   key,
		Channel:        route.Channel,
		Enabled:        route.Enabled,
		CreatedAt:      route.CreatedAt,
		UpdatedAt:      route.UpdatedAt,
	}, nil
}

func (s *eventRouteServiceImpl) Create(ctx context.Context, tenantID int64, eventTypeUUID string) (*EventRouteServiceResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "eventRoute.create")
	defer span.End()

	et, err := s.eventTypeRepo.FindByUUID(eventTypeUUID)
	if err != nil || et == nil {
		span.SetStatus(codes.Error, "event type not found")
		return nil, apperror.NewNotFound("event type")
	}
	if et.TenantID != tenantID {
		span.SetStatus(codes.Error, "event type tenant mismatch")
		// Same answer as a missing event type, so no cross-tenant existence
		// oracle (MTN-020).
		return nil, apperror.NewNotFound("event type")
	}
	if !et.IsActive {
		span.SetStatus(codes.Error, "event type is not active")
		return nil, apperror.NewValidation("event type is not active and cannot be routed")
	}
	eventTypeID := et.EventTypeID

	route := &EventRoute{
		TenantID:    tenantID,
		EventTypeID: eventTypeID,
		Channel:     "rabbitmq",
		Enabled:     true,
	}

	created, err := s.eventRouteRepo.Create(route)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create event route failed")
		return nil, err
	}

	s.writeGate.InvalidateTenant(ctx, tenantID)
	span.SetStatus(codes.Ok, "")
	return &EventRouteServiceResult{
		EventRouteUUID: created.EventRouteUUID.String(),
		EventTypeUUID:  et.EventTypeUUID.String(),
		EventTypeKey:   et.Key,
		Channel:        created.Channel,
		Enabled:        created.Enabled,
		CreatedAt:      created.CreatedAt,
		UpdatedAt:      created.UpdatedAt,
	}, nil
}

func (s *eventRouteServiceImpl) Update(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID, enabled bool) (*EventRouteServiceResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "eventRoute.update")
	defer span.End()

	route, err := s.eventRouteRepo.FindByUUID(eventRouteUUID)
	if err != nil || route == nil {
		span.SetStatus(codes.Error, "event route not found")
		return nil, apperror.NewNotFound("event route")
	}
	if route.TenantID != tenantID {
		return nil, apperror.NewNotFound("event route")
	}

	updated, err := s.eventRouteRepo.UpdateByUUID(eventRouteUUID, map[string]any{
		"enabled": enabled,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update event route failed")
		return nil, err
	}

	s.writeGate.InvalidateTenant(ctx, tenantID)
	span.SetStatus(codes.Ok, "")

	key := ""
	eventTypeUUID := ""
	if et, _ := s.eventTypeRepo.FindByID(updated.EventTypeID); et != nil {
		key = et.Key
		eventTypeUUID = et.EventTypeUUID.String()
	}
	return &EventRouteServiceResult{
		EventRouteUUID: updated.EventRouteUUID.String(),
		EventTypeUUID:  eventTypeUUID,
		EventTypeKey:   key,
		Channel:        updated.Channel,
		Enabled:        updated.Enabled,
		CreatedAt:      updated.CreatedAt,
		UpdatedAt:      updated.UpdatedAt,
	}, nil
}

func (s *eventRouteServiceImpl) Delete(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID) error {
	_, span := otel.Tracer("service").Start(ctx, "eventRoute.delete")
	defer span.End()

	route, err := s.eventRouteRepo.FindByUUID(eventRouteUUID)
	if err != nil || route == nil {
		span.SetStatus(codes.Error, "event route not found")
		return apperror.NewNotFound("event route")
	}
	if route.TenantID != tenantID {
		return apperror.NewNotFound("event route")
	}

	if err := s.eventRouteRepo.DeleteByUUID(eventRouteUUID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete event route failed")
		return err
	}

	s.writeGate.InvalidateTenant(ctx, tenantID)
	span.SetStatus(codes.Ok, "")
	return nil
}

// ---------------------------------------------------------------------------
// Management HTTP handler
// ---------------------------------------------------------------------------

// ManagementHandler handles event route and replay admin HTTP requests.
type ManagementHandler struct {
	eventRouteService EventRouteService
}

// NewManagementHandler creates a new ManagementHandler.
func NewManagementHandler(eventRouteService EventRouteService) *ManagementHandler {
	return &ManagementHandler{eventRouteService: eventRouteService}
}

// eventRouteRequestDTO is the request body for creating/updating an event route.
type eventRouteRequestDTO struct {
	EventTypeUUID string `json:"event_type_id"`
	Enabled       *bool  `json:"enabled"`
}

type eventRouteResponseDTO struct {
	UUID          string    `json:"uuid"`
	EventTypeUUID string    `json:"event_type_id"`
	EventTypeKey  string    `json:"event_type_key"`
	Channel       string    `json:"channel"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ListEventRoutes returns all broker routes for the current tenant.
//
// GET /event-routes
func (h *ManagementHandler) ListEventRoutes(w http.ResponseWriter, r *http.Request) {
	tenant := middleware.AuthFromRequest(r).Tenant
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
	tenant := middleware.AuthFromRequest(r).Tenant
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
	tenant := middleware.AuthFromRequest(r).Tenant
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
	tenant := middleware.AuthFromRequest(r).Tenant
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
	tenant := middleware.AuthFromRequest(r).Tenant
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

// unused import guard
