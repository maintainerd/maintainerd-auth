package event

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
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

type eventRouteService struct {
	eventRouteRepo EventRouteRepository
	eventTypeRepo  EventTypeRepository
	writeGate      *WriteGate
	db             *gorm.DB
	audit          *auditlog.Recorder
}

// NewEventRouteService creates the broker route service. The audit recorder is
// required: every route change records its own audit row.
func NewEventRouteService(db *gorm.DB, eventRouteRepo EventRouteRepository, eventTypeRepo EventTypeRepository, writeGate *WriteGate, audit *auditlog.Recorder) (EventRouteService, error) {
	if audit == nil {
		return nil, errors.New("event: event route service needs an audit recorder")
	}
	return &eventRouteService{eventRouteRepo: eventRouteRepo, eventTypeRepo: eventTypeRepo, writeGate: writeGate, db: db, audit: audit}, nil
}

func (s *eventRouteService) record(ctx context.Context, tenantID int64, action string, routeUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "event_route." + action, ResourceType: "event_route",
		ResourceID: routeUUID.String(), ResourceUUID: &routeUUID, Change: change,
	})
}

func (s *eventRouteService) ListByTenant(ctx context.Context, tenantID int64) ([]EventRouteServiceResult, error) {
	ctx, span := tracer.Start(ctx, "eventRoute.list")
	defer span.End()

	routes, err := s.eventRouteRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	result := make([]EventRouteServiceResult, len(routes))
	for i, r := range routes {
		key := ""
		eventTypeUUID := ""
		if et, _ := s.eventTypeRepo.FindByID(ctx, r.EventTypeID); et != nil {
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

func (s *eventRouteService) GetByUUID(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID) (*EventRouteServiceResult, error) {
	route, err := s.eventRouteRepo.FindByUUID(ctx, eventRouteUUID)
	if err != nil {
		return nil, err
	}
	if route == nil {
		return nil, apperror.NewNotFound("event route")
	}
	if route.TenantID != tenantID {
		return nil, apperror.NewNotFound("event route")
	}
	key := ""
	eventTypeUUIDStr := ""
	if et, _ := s.eventTypeRepo.FindByID(ctx, route.EventTypeID); et != nil {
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

func (s *eventRouteService) Create(ctx context.Context, tenantID int64, eventTypeUUID string) (*EventRouteServiceResult, error) {
	ctx, span := tracer.Start(ctx, "eventRoute.create")
	defer span.End()

	et, err := s.eventTypeRepo.FindByUUID(ctx, eventTypeUUID)
	if err != nil || et == nil {
		span.SetStatus(codes.Error, "event type not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("event type"))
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

	var created *EventRoute
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if created, err = s.eventRouteRepo.Create(ctx, route); err != nil {
			return err
		}
		s.record(ctx, tenantID, "create", created.EventRouteUUID, auditlog.Change{After: map[string]any{
			"event_type_key": et.Key, "channel": created.Channel, "enabled": created.Enabled,
		}})
		return nil
	})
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

func (s *eventRouteService) Update(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID, enabled bool) (*EventRouteServiceResult, error) {
	ctx, span := tracer.Start(ctx, "eventRoute.update")
	defer span.End()

	route, err := s.eventRouteRepo.FindByUUID(ctx, eventRouteUUID)
	if err != nil || route == nil {
		span.SetStatus(codes.Error, "event route not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("event route"))
	}
	if route.TenantID != tenantID {
		return nil, apperror.NewNotFound("event route")
	}

	var updated *EventRoute
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if updated, err = s.eventRouteRepo.UpdateByUUID(ctx, eventRouteUUID, map[string]any{"enabled": enabled}); err != nil {
			return err
		}
		s.record(ctx, tenantID, "update", eventRouteUUID, auditlog.Change{
			Before: map[string]any{"enabled": route.Enabled}, After: map[string]any{"enabled": updated.Enabled},
		})
		return nil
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
	if et, _ := s.eventTypeRepo.FindByID(ctx, updated.EventTypeID); et != nil {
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

func (s *eventRouteService) Delete(ctx context.Context, tenantID int64, eventRouteUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "eventRoute.delete")
	defer span.End()

	route, err := s.eventRouteRepo.FindByUUID(ctx, eventRouteUUID)
	if err != nil || route == nil {
		span.SetStatus(codes.Error, "event route not found")
		return apperror.OnMiss(err, apperror.NewNotFound("event route"))
	}
	if route.TenantID != tenantID {
		return apperror.NewNotFound("event route")
	}

	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.eventRouteRepo.DeleteByUUID(ctx, eventRouteUUID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "delete", eventRouteUUID, auditlog.Change{Before: map[string]any{
			"channel": route.Channel, "enabled": route.Enabled,
		}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete event route failed")
		return err
	}

	s.writeGate.InvalidateTenant(ctx, tenantID)
	span.SetStatus(codes.Ok, "")
	return nil
}
