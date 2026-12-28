package webhook

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// ReplayFunc delivers one stored event to one endpoint again (NewReplayFn).
type ReplayFunc func(ctx context.Context, endpoint WebhookEndpoint, eventID uuid.UUID, isReplay bool) error

// ReplayAllResult says how many of the tenant's active endpoints got the event.
type ReplayAllResult struct {
	Replayed int
	Total    int
}

// ReplayService re-delivers a stored event to a tenant's webhook endpoints.
type ReplayService interface {
	ReplayToEndpoint(ctx context.Context, tenantID int64, endpointUUID, eventID uuid.UUID) error
	ReplayToAll(ctx context.Context, tenantID int64, eventID uuid.UUID) (ReplayAllResult, error)
}

// ReplayServiceDeps are the collaborators of the replay service.
type ReplayServiceDeps struct {
	Endpoints WebhookEndpointRepository
	Replay    ReplayFunc
	Audit     *auditlog.Recorder
}

type replayService struct {
	endpoints WebhookEndpointRepository
	replay    ReplayFunc
	audit     *auditlog.Recorder
}

// NewReplayService builds the replay service; the audit recorder is required.
func NewReplayService(d ReplayServiceDeps) (ReplayService, error) {
	if d.Audit == nil {
		return nil, errors.New("webhook: replay service needs an audit recorder")
	}
	return &replayService{endpoints: d.Endpoints, replay: d.Replay, audit: d.Audit}, nil
}

// ReplayToEndpoint re-delivers the event to one of the tenant's endpoints, or
// returns errEndpointNotFound. One that is switched off receives nothing.
func (s *replayService) ReplayToEndpoint(ctx context.Context, tenantID int64, endpointUUID, eventID uuid.UUID) error {
	ep, err := s.endpoints.FindByUUIDAndTenantID(ctx, endpointUUID, tenantID)
	if err != nil || ep == nil {
		return errEndpointNotFound
	}
	if ep.Status != shared.StatusActive {
		return apperror.NewConflict("This webhook is switched off. Activate it, then replay the delivery")
	}
	if err := s.replay(ctx, *ep, eventID, true); err != nil {
		return err
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "webhook_endpoint.replay", ResourceType: "webhook_endpoint",
		ResourceID: ep.WebhookEndpointUUID.String(), ResourceUUID: &ep.WebhookEndpointUUID,
		Change: auditlog.Change{After: map[string]any{"event_id": eventID.String()}},
	})
	return nil
}

// ReplayToAll re-delivers the event to every active endpoint of the tenant. A
// failed delivery is logged and skipped, so the result counts the successes.
func (s *replayService) ReplayToAll(ctx context.Context, tenantID int64, eventID uuid.UUID) (ReplayAllResult, error) {
	endpoints, err := s.endpoints.FindActiveByTenantID(ctx, tenantID)
	if err != nil {
		return ReplayAllResult{}, err
	}
	res := ReplayAllResult{Total: len(endpoints)}
	for _, ep := range endpoints {
		if err := s.replay(ctx, ep, eventID, true); err != nil {
			slog.WarnContext(ctx, "webhook replay: delivery failed",
				"endpoint", ep.WebhookEndpointID,
				"event_id", eventID,
				"error", err,
			)
			continue
		}
		res.Replayed++
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "webhook_endpoint.replay_all", ResourceType: "webhook_endpoint",
		Change: auditlog.Change{After: map[string]any{"event_id": eventID.String(), "replayed": res.Replayed, "total": res.Total}},
	})
	return res, nil
}
