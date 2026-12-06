package webhook

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// errEventTypeNotFound means the event type does not exist in the endpoint's tenant.
var errEventTypeNotFound = errors.New("event type not found")

// eventTypeFinder is the part of the event type store the subscription
// service reads (ADR-0005: the calls it makes, nothing more).
type eventTypeFinder interface {
	FindByID(ctx context.Context, id any, preloads ...string) (*event.EventType, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*event.EventType, error)
}

// SubscriptionResult is one event type a webhook endpoint subscribes to.
type SubscriptionResult struct {
	EventTypeUUID uuid.UUID
	EventTypeKey  string
}

// SubscriptionService manages the event types a webhook endpoint subscribes
// to. Endpoint resolves the endpoint first, so a caller can refuse an unknown
// endpoint before it reads the request body.
type SubscriptionService interface {
	Endpoint(ctx context.Context, tenantID int64, endpointUUID uuid.UUID) (*WebhookEndpoint, error)
	List(ctx context.Context, ep *WebhookEndpoint) ([]SubscriptionResult, error)
	Add(ctx context.Context, ep *WebhookEndpoint, eventTypeUUID string) (*SubscriptionResult, error)
	Remove(ctx context.Context, ep *WebhookEndpoint, eventTypeUUID string) error
}

// SubscriptionServiceDeps are the collaborators of the subscription service.
type SubscriptionServiceDeps struct {
	DB            *gorm.DB
	Endpoints     WebhookEndpointRepository
	Subscriptions WebhookEndpointEventRepository
	EventTypes    eventTypeFinder
	Audit         *auditlog.Recorder
}

type subscriptionService struct {
	db            *gorm.DB
	endpoints     WebhookEndpointRepository
	subscriptions WebhookEndpointEventRepository
	eventTypes    eventTypeFinder
	audit         *auditlog.Recorder
}

// NewSubscriptionService builds the subscription service; the audit recorder
// is required.
func NewSubscriptionService(d SubscriptionServiceDeps) (SubscriptionService, error) {
	if d.Audit == nil {
		return nil, errors.New("webhook: subscription service needs an audit recorder")
	}
	return &subscriptionService{db: d.DB, endpoints: d.Endpoints, subscriptions: d.Subscriptions, eventTypes: d.EventTypes, audit: d.Audit}, nil
}

// Endpoint returns the tenant's endpoint, or errEndpointNotFound.
func (s *subscriptionService) Endpoint(ctx context.Context, tenantID int64, endpointUUID uuid.UUID) (*WebhookEndpoint, error) {
	ep, err := s.endpoints.FindByUUIDAndTenantID(ctx, endpointUUID, tenantID)
	if err != nil || ep == nil {
		return nil, errEndpointNotFound
	}
	return ep, nil
}

// List returns the endpoint's subscriptions. A link to an event type that no
// longer resolves is skipped.
func (s *subscriptionService) List(ctx context.Context, ep *WebhookEndpoint) ([]SubscriptionResult, error) {
	subs, err := s.subscriptions.FindByEndpointID(ctx, ep.WebhookEndpointID)
	if err != nil {
		return nil, err
	}
	result := make([]SubscriptionResult, 0, len(subs))
	for _, sub := range subs {
		et, _ := s.eventTypes.FindByID(ctx, sub.EventTypeID)
		if et == nil {
			continue
		}
		result = append(result, SubscriptionResult{EventTypeUUID: et.EventTypeUUID, EventTypeKey: et.Key})
	}
	return result, nil
}

// eventType resolves an event type of the endpoint's tenant, or
// errEventTypeNotFound: an endpoint is never linked to another tenant's type.
func (s *subscriptionService) eventType(ctx context.Context, ep *WebhookEndpoint, eventTypeUUID string) (*event.EventType, error) {
	et, err := s.eventTypes.FindByUUID(ctx, eventTypeUUID)
	if err != nil || et == nil || et.TenantID != ep.TenantID {
		return nil, errEventTypeNotFound
	}
	return et, nil
}

// Add subscribes the endpoint to an event type; the link and its audit row
// commit together.
func (s *subscriptionService) Add(ctx context.Context, ep *WebhookEndpoint, eventTypeUUID string) (*SubscriptionResult, error) {
	et, err := s.eventType(ctx, ep, eventTypeUUID)
	if err != nil {
		return nil, err
	}
	res := SubscriptionResult{EventTypeUUID: et.EventTypeUUID, EventTypeKey: et.Key}
	err = database.RunInTx(ctx, s.db, func(ctx context.Context) error {
		if _, err := s.subscriptions.Create(ctx, &WebhookEndpointEvent{WebhookEndpointID: ep.WebhookEndpointID, EventTypeID: et.EventTypeID}); err != nil {
			return err
		}
		s.record(ctx, ep, "add_subscription", auditlog.Change{After: subscriptionSnapshot(res)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Remove unsubscribes the endpoint from an event type; the unlink and its
// audit row commit together.
func (s *subscriptionService) Remove(ctx context.Context, ep *WebhookEndpoint, eventTypeUUID string) error {
	et, err := s.eventType(ctx, ep, eventTypeUUID)
	if err != nil {
		return err
	}
	return database.RunInTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.subscriptions.DeleteByEndpointIDAndEventTypeID(ctx, ep.WebhookEndpointID, et.EventTypeID); err != nil {
			return err
		}
		s.record(ctx, ep, "remove_subscription", auditlog.Change{Before: subscriptionSnapshot(SubscriptionResult{EventTypeUUID: et.EventTypeUUID, EventTypeKey: et.Key})})
		return nil
	})
}

func subscriptionSnapshot(r SubscriptionResult) map[string]any {
	return map[string]any{"event_type_id": r.EventTypeUUID.String(), "event_type_key": r.EventTypeKey}
}

func (s *subscriptionService) record(ctx context.Context, ep *WebhookEndpoint, action string, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: ep.TenantID, Action: "webhook_endpoint." + action, ResourceType: "webhook_endpoint",
		ResourceID: ep.WebhookEndpointUUID.String(), ResourceUUID: &ep.WebhookEndpointUUID, Change: change,
	})
}
