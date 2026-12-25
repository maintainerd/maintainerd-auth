package event

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const (
	retentionInterval            = 6 * time.Hour
	outboxRetentionDays          = 7
	deliveryHistoryRetentionDays = 90
)

// DeliveryHistoryPurger purges delivery-history records by age and by subject.
// Implemented by the webhook delivery-history repository; declared here to keep
// the event package decoupled from the webhook package.
type DeliveryHistoryPurger interface {
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
	DeleteBySubjectUUID(ctx context.Context, subjectUUID uuid.UUID) (int64, error)
}

// RetentionRunner periodically purges old events from the outbox and delivery history.
type RetentionRunner struct {
	outboxRepo  OutboxRepository
	historyRepo DeliveryHistoryPurger
}

// NewRetentionRunner creates an idle retention runner; Run drives it.
// historyRepo may be nil to disable delivery-history purging.
func NewRetentionRunner(outboxRepo OutboxRepository, historyRepo DeliveryHistoryPurger) *RetentionRunner {
	return &RetentionRunner{
		outboxRepo:  outboxRepo,
		historyRepo: historyRepo,
	}
}

// Run purges on every interval until ctx is cancelled, then returns once a
// running purge has finished.
func (r *RetentionRunner) Run(ctx context.Context) {
	slog.InfoContext(ctx, "retention runner: started",
		"interval", retentionInterval,
		"outbox_days", outboxRetentionDays,
		"delivery_history_days", deliveryHistoryRetentionDays,
	)
	ticker := time.NewTicker(retentionInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.run(ctx)
		}
	}
}

func (r *RetentionRunner) run(ctx context.Context) {
	ctx, span := tracer.Start(ctx, "retention.run")
	defer span.End()

	outboxCutoff := time.Now().AddDate(0, 0, -outboxRetentionDays)
	deleted, err := r.outboxRepo.DeleteOlderThan(ctx, outboxCutoff)
	if err != nil {
		slog.ErrorContext(ctx, "retention: outbox purge failed", "error", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, "outbox purge failed")
	} else {
		slog.InfoContext(ctx, "retention: outbox purged", "deleted", deleted, "cutoff", outboxCutoff)
		span.SetAttributes(attribute.Int64("outbox.deleted", deleted))
	}

	if r.historyRepo != nil {
		historyCutoff := time.Now().AddDate(0, 0, -deliveryHistoryRetentionDays)
		hDeleted, hErr := r.historyRepo.DeleteOlderThan(ctx, historyCutoff)
		if hErr != nil {
			slog.ErrorContext(ctx, "retention: delivery history purge failed", "error", hErr)
			span.RecordError(hErr)
		} else {
			slog.InfoContext(ctx, "retention: delivery history purged", "deleted", hDeleted, "cutoff", historyCutoff)
			span.SetAttributes(attribute.Int64("delivery_history.deleted", hDeleted))
		}
	}

	span.SetStatus(codes.Ok, "")
}
