package event

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// EventTypeService is the business-layer service for event_types (catalog).
type EventTypeService interface {
	ListActive(ctx context.Context, tenantID int64) ([]EventTypeServiceDataResult, error)
	ListByCategory(ctx context.Context, category string) ([]EventTypeServiceDataResult, error)
}

type eventTypeService struct {
	eventTypeRepo EventTypeRepository
}

func NewEventTypeService(eventTypeRepo EventTypeRepository) EventTypeService {
	return &eventTypeService{eventTypeRepo: eventTypeRepo}
}

func (s *eventTypeService) ListActive(ctx context.Context, tenantID int64) ([]EventTypeServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "eventType.listActive")
	defer span.End()

	types, err := s.eventTypeRepo.FindActiveByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list event types failed")
		return nil, err
	}

	result := make([]EventTypeServiceDataResult, len(types))
	for i, t := range types {
		result[i] = toServiceResult(&t)
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

func (s *eventTypeService) ListByCategory(ctx context.Context, category string) ([]EventTypeServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "eventType.listByCategory")
	defer span.End()
	span.SetAttributes(attribute.String("category", category))

	types, err := s.eventTypeRepo.FindByCategory(ctx, category)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list by category failed")
		return nil, err
	}

	result := make([]EventTypeServiceDataResult, len(types))
	for i, t := range types {
		result[i] = toServiceResult(&t)
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

// TenantEventTypeConfigService manages per-tenant event type toggles (master switch).
type TenantEventTypeConfigService interface {
	GetByTenant(ctx context.Context, tenantID int64, tenantUUID string) ([]TenantEventTypeConfigResult, error)
	SetEnabled(ctx context.Context, tenantID int64, tenantUUID string, eventTypeUUID string, enabled bool) (*TenantEventTypeConfigResult, error)
}

type TenantEventTypeConfigResult struct {
	TenantEventTypeUUID string `json:"tenant_event_type_id"`
	TenantUUID          string `json:"tenant_id"`
	EventTypeUUID       string `json:"event_type_id"`
	EventTypeKey        string `json:"event_type_key"`
	Enabled             bool   `json:"enabled"`
	TenantID            int64  `json:"-"`
}

type tenantEventTypeConfigService struct {
	tenantEventTypeRepo TenantEventTypeRepository
	eventTypeRepo       EventTypeRepository
	writeGate           *WriteGate
	db                  *gorm.DB
	audit               *auditlog.Recorder
}

// NewTenantEventTypeConfigService creates the tenant event-type switch service.
// The audit recorder is required: a toggle records its own audit row.
func NewTenantEventTypeConfigService(
	db *gorm.DB,
	tenantEventTypeRepo TenantEventTypeRepository,
	eventTypeRepo EventTypeRepository,
	writeGate *WriteGate,
	audit *auditlog.Recorder,
) (TenantEventTypeConfigService, error) {
	if audit == nil {
		return nil, errors.New("event: tenant event type config service needs an audit recorder")
	}
	return &tenantEventTypeConfigService{
		tenantEventTypeRepo: tenantEventTypeRepo,
		eventTypeRepo:       eventTypeRepo,
		writeGate:           writeGate,
		db:                  db,
		audit:               audit,
	}, nil
}

func (s *tenantEventTypeConfigService) GetByTenant(ctx context.Context, tenantID int64, tenantUUID string) ([]TenantEventTypeConfigResult, error) {
	ctx, span := tracer.Start(ctx, "tenantEventTypeConfig.list")
	defer span.End()

	types, err := s.tenantEventTypeRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get tenant config failed")
		return nil, err
	}

	result := make([]TenantEventTypeConfigResult, len(types))
	for i, t := range types {
		key := ""
		eventTypeUUID := ""
		if et, _ := s.eventTypeRepo.FindByID(ctx, t.EventTypeID); et != nil {
			key = et.Key
			eventTypeUUID = et.EventTypeUUID.String()
		}
		result[i] = TenantEventTypeConfigResult{
			TenantEventTypeUUID: t.TenantEventTypeUUID.String(),
			TenantUUID:          tenantUUID,
			TenantID:            t.TenantID,
			EventTypeUUID:       eventTypeUUID,
			EventTypeKey:        key,
			Enabled:             t.Enabled,
		}
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

func (s *tenantEventTypeConfigService) SetEnabled(ctx context.Context, tenantID int64, tenantUUID string, eventTypeUUID string, enabled bool) (*TenantEventTypeConfigResult, error) {
	ctx, span := tracer.Start(ctx, "tenantEventTypeConfig.set")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.String("event_type.uuid", eventTypeUUID),
		attribute.Bool("enabled", enabled),
	)

	et, err := s.eventTypeRepo.FindByUUID(ctx, eventTypeUUID)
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
	eventTypeID := et.EventTypeID

	existing, err := s.tenantEventTypeRepo.FindByTenantIDAndEventTypeID(ctx, tenantID, eventTypeID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find tenant config failed")
		return nil, err
	}

	var result *TenantEventType
	var before any

	if existing != nil {
		before = map[string]any{"event_type_key": et.Key, "enabled": existing.Enabled}
		updated, err := s.tenantEventTypeRepo.UpdateByID(ctx, existing.TenantEventTypeID, map[string]any{"enabled": enabled})
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "update tenant config failed")
			return nil, err
		}
		result = updated
	} else {
		tet := &TenantEventType{
			TenantID:    tenantID,
			EventTypeID: eventTypeID,
			Enabled:     enabled,
		}
		created, err := s.tenantEventTypeRepo.Create(ctx, tet)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "create tenant config failed")
			return nil, err
		}
		result = created
	}

	s.writeGate.InvalidateTenant(ctx, tenantID)
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "tenant_event_type.set_enabled", ResourceType: "tenant_event_type",
		ResourceID: result.TenantEventTypeUUID.String(), ResourceUUID: &result.TenantEventTypeUUID,
		Change: auditlog.Change{Before: before, After: map[string]any{"event_type_key": et.Key, "enabled": result.Enabled}},
	})
	span.SetStatus(codes.Ok, "")
	return &TenantEventTypeConfigResult{
		TenantEventTypeUUID: result.TenantEventTypeUUID.String(),
		TenantUUID:          tenantUUID,
		TenantID:            result.TenantID,
		EventTypeUUID:       et.EventTypeUUID.String(),
		EventTypeKey:        et.Key,
		Enabled:             result.Enabled,
	}, nil
}

func toServiceResult(et *EventType) EventTypeServiceDataResult {
	return EventTypeServiceDataResult{
		EventTypeUUID: et.EventTypeUUID,
		Key:           et.Key,
		Category:      et.Category,
		Description:   et.Description,
		Version:       et.Version,
		IsActive:      et.IsActive,
		CreatedAt:     et.CreatedAt,
		UpdatedAt:     et.UpdatedAt,
	}
}
