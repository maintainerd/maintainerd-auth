package event

import (
	"context"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// EventService emits integration events to the transactional outbox.
type EventService interface {
	// Emit writes a new integration event to the outbox inside the transaction
	// ctx carries (database.RunInTx), so it commits with the caller's mutation.
	// The write gate is checked before writing. Returns the event if emitted, nil if gated.
	Emit(ctx context.Context, event *IntegrationEvent) (*IntegrationEvent, error)
}

type eventService struct {
	outboxRepo OutboxRepository
	writeGate  *WriteGate
}

// NewEventService creates a new EventService.
func NewEventService(
	outboxRepo OutboxRepository,
	writeGate *WriteGate,
) EventService {
	return &eventService{
		outboxRepo: outboxRepo,
		writeGate:  writeGate,
	}
}

// Emit writes a new integration event to the outbox inside the transaction ctx
// carries. The write gate is checked first — if the gate is closed, nothing is written.
func (s *eventService) Emit(ctx context.Context, event *IntegrationEvent) (*IntegrationEvent, error) {
	ctx, span := tracer.Start(ctx, "event.emit")
	defer span.End()
	span.SetAttributes(
		attribute.String("event.type", event.EventType),
		attribute.Int64("tenant.id", event.TenantID),
	)

	if !s.writeGate.ShouldEmit(ctx, event.EventType, event.TenantID) {
		span.SetAttributes(attribute.Bool("event.gated", true))
		slog.DebugContext(ctx, "event: gated, skipping emit",
			"event_type", event.EventType,
			"tenant_id", event.TenantID,
		)
		return nil, nil
	}

	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		event.TraceID = sc.TraceID().String()
	}

	if rid, _ := ctx.Value(middleware.RequestIDKey).(string); rid != "" {
		event.RequestID = rid
	}

	outbox := event.ToOutbox()

	created, err := s.outboxRepo.Create(ctx, outbox)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "outbox write failed")
		return nil, err
	}

	span.SetAttributes(
		attribute.String("event.id", event.EventID.String()),
		attribute.Int64("outbox.id", created.OutboxID),
	)
	span.SetStatus(codes.Ok, "")

	return event, nil
}
