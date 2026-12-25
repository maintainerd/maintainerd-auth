package event

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const (
	retryPollInterval = 30 * time.Second
)

// DeliveryHistoryRetrier supplies the pending delivery records that are due for
// retry. State transitions (success / reschedule / dead-letter) are owned by the
// delivery function, so this interface is read-only.
type DeliveryHistoryRetrier interface {
	FindPendingRetries(ctx context.Context) ([]DeliveryRetryRecord, error)
}

// DeliveryRetryRecord carries everything the delivery function needs to
// re-attempt one pending webhook delivery.
type DeliveryRetryRecord struct {
	DeliveryHistoryID   int64
	DeliveryHistoryUUID string
	WebhookEndpointID   int64
	EventID             string
	EventType           string
	TenantID            int64
	AttemptCount        int
	URL                 string
	SecretEncrypted     string
	TimeoutSeconds      int
	MaxRetries          int
}

// BackgroundRetrier polls for pending retries and re-attempts delivery.
type BackgroundRetrier struct {
	deliveryFn func(ctx context.Context, record DeliveryRetryRecord) error
	retryRepo  DeliveryHistoryRetrier
}

// NewBackgroundRetrier creates an idle retrier; Run drives it.
func NewBackgroundRetrier(
	retryRepo DeliveryHistoryRetrier,
	deliveryFn func(ctx context.Context, record DeliveryRetryRecord) error,
) *BackgroundRetrier {
	return &BackgroundRetrier{
		deliveryFn: deliveryFn,
		retryRepo:  retryRepo,
	}
}

// Run polls for due retries until ctx is cancelled, then returns once the batch
// in flight has finished. Retries get ctx, so cancelling aborts them (PLT-021).
func (r *BackgroundRetrier) Run(ctx context.Context) {
	runUntilCancelled(ctx, "retrier", func() { r.loop(ctx) })
}

func (r *BackgroundRetrier) loop(ctx context.Context) {
	ticker := time.NewTicker(retryPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.processRetries(ctx)
		}
	}
}

func (r *BackgroundRetrier) processRetries(ctx context.Context) {
	ctx, span := tracer.Start(ctx, "retrier.process")
	defer span.End()

	records, err := r.retryRepo.FindPendingRetries(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "retrier: find pending failed", "error", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, "find pending failed")
		return
	}
	if len(records) == 0 {
		return
	}

	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup

	for _, rec := range records {
		sem <- struct{}{}
		wg.Add(1)
		go func(rec DeliveryRetryRecord) {
			defer wg.Done()
			defer func() { <-sem }()
			r.retryOne(ctx, rec)
		}(rec)
	}

	wg.Wait()
	span.SetAttributes(attribute.Int("retried", len(records)))
	span.SetStatus(codes.Ok, "")
}

// retryOne invokes the delivery function, which performs the attempt and owns
// all state transitions (success / reschedule with jittered backoff /
// dead-letter + endpoint quarantine). The retrier only schedules the work.
func (r *BackgroundRetrier) retryOne(ctx context.Context, record DeliveryRetryRecord) {
	if err := r.deliveryFn(ctx, record); err != nil {
		slog.WarnContext(ctx, "retrier: delivery attempt error (will be retried)",
			"delivery_history_id", record.DeliveryHistoryID,
			"event_type", record.EventType,
			"error", err,
		)
	}
}
