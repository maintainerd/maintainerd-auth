package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2" // nosemgrep
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

const (
	webhookSuccessMaxStatus = 300
	webhookMaxBackoff       = 60 * time.Second
	// quarantineThreshold is the number of consecutive dead-lettered deliveries
	// (counted per endpoint, reset on any success) before an endpoint is
	// auto-quarantined so a dead endpoint is not retried for every event forever.
	quarantineThreshold = 10
	// maxInlineDeliveryConcurrency bounds the parallel first-attempt fan-out for a
	// single outbox event so a slow/hostile endpoint set cannot serialize the
	// relay and stall other tenants' events.
	maxInlineDeliveryConcurrency = 8
)

// DeliverToWebhooks is the relay hand-off for one outbox event. It creates a
// durable delivery_history row for each subscribed endpoint and performs the
// first delivery attempt. Per-endpoint retries thereafter are owned by the
// BackgroundRetrier (driven by delivery_history.next_retry_time).
//
// It returns an error only when the hand-off itself cannot proceed (the endpoint
// list cannot be loaded), so the relay leaves the outbox row unpublished for
// re-claim. A successful return means the event was durably fanned out — the
// relay may then mark it published even if individual HTTP attempts failed,
// because recovery now lives in delivery_history, not the outbox row.
func DeliverToWebhooks(
	ctx context.Context,
	outbox *event.Outbox,
	endpointRepo WebhookEndpointRepository,
	historyRepo DeliveryHistoryRepository,
	endpointEventRepo WebhookEndpointEventRepository,
	publicIDs event.PublicIDResolver,
) error {
	endpoints, err := endpointRepo.FindActiveByTenantID(ctx, outbox.TenantID)
	if err != nil {
		return fmt.Errorf("find active endpoints: %w", err)
	}

	body, err := event.DeliveryBody(ctx, outbox, publicIDs)
	if err != nil {
		slog.ErrorContext(ctx, "webhook: build payload failed",
			"event_id", outbox.EventID, "event_type", outbox.EventType, "error", err)
		return err
	}

	// Create the durable delivery_history row for each subscribed endpoint first
	// (fast, O(n) DB writes), collecting the work items.
	type deliveryJob struct {
		ep      WebhookEndpoint
		history *DeliveryHistory
	}
	jobs := make([]deliveryJob, 0, len(endpoints))
	for i := range endpoints {
		ep := endpoints[i]
		if !endpointMatchesEvent(ctx, ep, endpointEventRepo, outbox.EventType) {
			continue
		}
		created, err := historyRepo.Create(ctx, &DeliveryHistory{
			WebhookEndpointID: ep.WebhookEndpointID,
			EventID:           outbox.EventID,
			EventType:         outbox.EventType,
			TenantID:          outbox.TenantID,
			AttemptCount:      0,
			FinalStatus:       "pending",
		})
		if err != nil {
			slog.ErrorContext(ctx, "webhook: create delivery history failed",
				"endpoint_id", ep.WebhookEndpointID, "error", err)
			continue
		}
		jobs = append(jobs, deliveryJob{ep: ep, history: created})
	}

	// Run the first attempts with BOUNDED concurrency. A sequential loop lets one
	// slow or hostile endpoint (up to TimeoutSeconds each) serialize the whole
	// fan-out and hold a scarce relay slot for sum(timeouts) — a cross-tenant
	// noisy-neighbor stall. Bounding it caps the relay hold near a single timeout.
	sem := make(chan struct{}, maxInlineDeliveryConcurrency)
	var wg sync.WaitGroup
	for i := range jobs {
		j := jobs[i]
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			attemptOnce(ctx, &j.ep, outbox.EventID, outbox.EventType, body, j.history, historyRepo, endpointRepo)
			_ = endpointRepo.UpdateLastTriggeredAt(ctx, j.ep.WebhookEndpointID, time.Now())
		}()
	}
	wg.Wait()

	return nil
}

// endpointMatchesEvent reports whether an endpoint should receive this event type.
func endpointMatchesEvent(ctx context.Context, ep WebhookEndpoint, repo WebhookEndpointEventRepository, eventType string) bool {
	if ep.SubscribeAll {
		return true
	}
	if repo == nil {
		return false
	}
	matched, err := repo.ExistsByEndpointAndEventKey(ctx, ep.WebhookEndpointID, eventType)
	if err != nil {
		slog.WarnContext(ctx, "webhook: subscription lookup failed", "endpoint_id", ep.WebhookEndpointID, "error", err)
		return false
	}
	return matched
}

// attemptOnce performs a single delivery attempt and records the outcome. It is
// the sole place delivery state transitions happen and is shared by the relay's
// first attempt and the BackgroundRetrier's subsequent attempts:
//   - success           -> history=success, endpoint failure counter reset
//   - retryable failure  -> history=pending + jittered next_retry_time
//   - attempts exhausted -> history=dead_letter, endpoint counter++ (+ quarantine)
func attemptOnce(
	ctx context.Context,
	ep *WebhookEndpoint,
	eventID uuid.UUID,
	eventType string,
	body []byte,
	history *DeliveryHistory,
	historyRepo DeliveryHistoryRepository,
	endpointRepo WebhookEndpointRepository,
) {
	attempt := history.AttemptCount + 1
	maxAttempts := ep.MaxRetries + 1

	timestamp := time.Now().Unix()
	secret := crypto.SafeDecryptAtRest(ep.SecretEncrypted, crypto.AtRestContext(crypto.PurposeWebhookSecret, ep.TenantID))
	if secret == "" {
		// Undecryptable (wrong or rotated-out key). Signing with an empty HMAC key
		// sends a payload no receiver can verify, and retrying cannot fix it, so
		// dead-letter without counting it against the endpoint (PLT-018).
		slog.ErrorContext(ctx, "webhook: signing secret could not be decrypted; delivery not sent",
			"endpoint_id", ep.WebhookEndpointID, "delivery_id", history.DeliveryHistoryUUID)
		_ = historyRepo.MoveToDeadLetter(ctx, history.DeliveryHistoryID, "The signing secret could not be read. Rotate it to continue")
		return
	}
	sig := computeWebhookSignature(secret, timestamp, body)
	timeout := time.Duration(ep.TimeoutSeconds) * time.Second

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	statusCode, summary, deliveryErr := doDeliveryRequest(
		reqCtx, ep.URL, body, sig, timestamp, eventType, eventID.String(),
		history.DeliveryHistoryUUID.String(), attempt,
	)
	cancel()

	if deliveryErr != nil && ctx.Err() != nil {
		// Aborted by our own shutdown, not by the receiver: reschedule now without
		// spending an attempt, so another replica picks it up (PLT-021).
		now := time.Now().UTC()
		_ = historyRepo.UpdateAttempt(ctx, history.DeliveryHistoryID, history.AttemptCount, nil, summary, "interrupted by shutdown", &now, "pending")
		return
	}

	if deliveryErr == nil {
		_ = historyRepo.UpdateAttempt(ctx, history.DeliveryHistoryID, attempt, &statusCode, summary, "", nil, "success")
		_ = endpointRepo.ResetConsecutiveFailures(ctx, ep.WebhookEndpointID)
		return
	}

	var answered *int
	if statusCode > 0 {
		answered = &statusCode
	}
	if attempt < maxAttempts {
		next := time.Now().UTC().Add(jitteredBackoff(attempt))
		_ = historyRepo.UpdateAttempt(ctx, history.DeliveryHistoryID, attempt, answered, summary, deliveryErr.Error(), &next, "pending")
		return
	}

	// Attempts exhausted: dead-letter and account the failure against the endpoint.
	_ = historyRepo.UpdateAttempt(ctx, history.DeliveryHistoryID, attempt, answered, summary, deliveryErr.Error(), nil, "dead_letter")
	failures, err := endpointRepo.IncrementConsecutiveFailures(ctx, ep.WebhookEndpointID)
	if err != nil {
		slog.WarnContext(ctx, "webhook: increment failure counter failed", "endpoint_id", ep.WebhookEndpointID, "error", err)
		return
	}
	if failures >= quarantineThreshold {
		if qErr := endpointRepo.Quarantine(ctx, ep.WebhookEndpointID); qErr != nil {
			slog.ErrorContext(ctx, "webhook: quarantine failed", "endpoint_id", ep.WebhookEndpointID, "error", qErr)
			return
		}
		// A quarantined endpoint becomes inactive, and the retrier skips inactive
		// endpoints — so any still-pending deliveries for it would be orphaned
		// (never retried, never dead-lettered) until purge. Dead-letter them now so
		// their terminal state is explicit and observable.
		if n, dErr := historyRepo.DeadLetterPendingByEndpoint(ctx, ep.WebhookEndpointID, "Stopped: the webhook was quarantined after too many failed deliveries"); dErr != nil {
			slog.ErrorContext(ctx, "webhook: dead-letter pending on quarantine failed", "endpoint_id", ep.WebhookEndpointID, "error", dErr)
		} else if n > 0 {
			slog.WarnContext(ctx, "webhook: dead-lettered orphaned pending deliveries for quarantined endpoint",
				"endpoint_id", ep.WebhookEndpointID, "count", n)
		}
		slog.WarnContext(ctx, "webhook: endpoint quarantined after sustained failures",
			"endpoint_id", ep.WebhookEndpointID, "consecutive_failures", failures)
	}
}

func doDeliveryRequest(
	ctx context.Context,
	url string,
	body []byte,
	sig string,
	timestamp int64,
	eventType, eventID, deliveryID string,
	attempt int,
) (int, string, error) {
	// SSRF defense at delivery time — closes the
	// DNS-rebinding window that registration-time validation cannot cover.
	if err := ValidateDeliveryURL(ctx, url); err != nil {
		err = fmt.Errorf("%w: %w", errDestinationRejected, err)
		return 0, failureSummary(err), err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body)) //nolint:gosec // G704: ValidateDeliveryURL checked the URL and SafeDeliveryClient checks the IP at dial time
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Maintainerd-Event", eventType)
	req.Header.Set("X-Maintainerd-Event-Id", eventID)
	req.Header.Set("X-Maintainerd-Delivery", deliveryID)
	req.Header.Set("X-Maintainerd-Attempt", strconv.Itoa(attempt))
	req.Header.Set("X-Maintainerd-Timestamp", strconv.FormatInt(timestamp, 10))
	req.Header.Set("X-Maintainerd-Signature-256", sig)

	// Shared SSRF-hardened client: pins the resolved IP at dial time (closes the
	// DNS-rebinding TOCTOU) and never follows a redirect.
	resp, err := SafeDeliveryClient.Do(req) //nolint:gosec // G704: ValidateDeliveryURL checked the URL and SafeDeliveryClient checks the IP at dial time
	if err != nil {
		return 0, failureSummary(err), err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= webhookSuccessMaxStatus {
		return resp.StatusCode, statusSummary(resp.StatusCode), fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return resp.StatusCode, statusSummary(resp.StatusCode), nil
}

// jitteredBackoff returns an exponential backoff with full jitter (random in
// [base/2, base]) capped at webhookMaxBackoff, to avoid retry thundering herds.
func jitteredBackoff(attempt int) time.Duration {
	exp := attempt - 1
	if exp > 6 {
		exp = 6 // cap the shift; 2^6 = 64 already exceeds the 60s cap
	}
	base := time.Second * time.Duration(1<<uint(exp)) // #nosec G115 -- exp is capped at 6 above
	if base > webhookMaxBackoff {
		base = webhookMaxBackoff
	}
	half := int64(base / 2)
	if half <= 0 {
		return base
	}
	// Jitter for retry backoff is timing variance, not a security primitive, so a
	// non-cryptographic PRNG is appropriate here.
	return time.Duration(half) + time.Duration(rand.Int64N(half+1)) // #nosec G404 -- non-security retry-backoff jitter
}

// NewRetryDeliveryFn builds the BackgroundRetrier's delivery function. It
// reconstructs the event body from the outbox, rebuilds endpoint context from
// the retry record, and runs the shared attemptOnce (which owns all state
// transitions). If the outbox event is no longer available (purged), the
// pending delivery is dead-lettered rather than retried forever.
func NewRetryDeliveryFn(
	outboxRepo event.OutboxRepository,
	endpointRepo WebhookEndpointRepository,
	historyRepo DeliveryHistoryRepository,
	publicIDs event.PublicIDResolver,
) func(ctx context.Context, rec event.DeliveryRetryRecord) error {
	return func(ctx context.Context, rec event.DeliveryRetryRecord) error {
		eventID, err := uuid.Parse(rec.EventID)
		if err != nil {
			_ = historyRepo.MoveToDeadLetter(ctx, rec.DeliveryHistoryID, "The event id is not valid")
			return nil //nolint:nilerr // dead-lettered: retrying cannot fix a malformed event id
		}
		outbox, err := outboxRepo.FindByEventID(ctx, eventID)
		if err != nil {
			return err // transient; retrier will pick it up again
		}
		if outbox == nil {
			_ = historyRepo.MoveToDeadLetter(ctx, rec.DeliveryHistoryID, "The event is no longer stored")
			return nil
		}
		body, err := event.DeliveryBody(ctx, outbox, publicIDs)
		if err != nil {
			_ = historyRepo.MoveToDeadLetter(ctx, rec.DeliveryHistoryID, "The event could not be prepared for sending")
			return nil //nolint:nilerr // dead-lettered: retrying cannot fix an unmarshalable payload
		}

		deliveryUUID, _ := uuid.Parse(rec.DeliveryHistoryUUID)
		// TenantID is required: the signing secret is sealed with the tenant in
		// its AAD, so without it every retry failed to decrypt and was
		// dead-lettered.
		ep := &WebhookEndpoint{
			WebhookEndpointID: rec.WebhookEndpointID,
			TenantID:          rec.TenantID,
			URL:               rec.URL,
			SecretEncrypted:   rec.SecretEncrypted,
			TimeoutSeconds:    rec.TimeoutSeconds,
			MaxRetries:        rec.MaxRetries,
		}
		history := &DeliveryHistory{
			DeliveryHistoryID:   rec.DeliveryHistoryID,
			DeliveryHistoryUUID: deliveryUUID,
			AttemptCount:        rec.AttemptCount,
		}
		attemptOnce(ctx, ep, eventID, rec.EventType, body, history, historyRepo, endpointRepo)
		return nil
	}
}

// NewReplayFn builds the function backing the webhook replay API. It loads the
// original event from the outbox, records a fresh (is_replay) delivery history
// row, and runs the shared attemptOnce delivery path.
// errEventNotFound means the event is not in this tenant's outbox. A replay never
// reveals whether the event exists for another tenant.
var errEventNotFound = errors.New("event not found")

type eventNotFoundError struct{ id uuid.UUID }

func (e eventNotFoundError) Error() string        { return fmt.Sprintf("event %s not found", e.id) }
func (e eventNotFoundError) Is(target error) bool { return target == errEventNotFound }

func NewReplayFn(
	outboxRepo event.OutboxRepository,
	historyRepo DeliveryHistoryRepository,
	endpointRepo WebhookEndpointRepository,
	publicIDs event.PublicIDResolver,
) func(ctx context.Context, ep WebhookEndpoint, eventID uuid.UUID, isReplay bool) error {
	return func(ctx context.Context, ep WebhookEndpoint, eventID uuid.UUID, isReplay bool) error {
		outbox, err := outboxRepo.FindByEventID(ctx, eventID)
		if err != nil {
			return err
		}
		if outbox == nil {
			return eventNotFoundError{eventID}
		}
		// Tenant isolation: only replay an event that belongs to the (tenant-scoped)
		// endpoint's tenant. eventID comes from the request body, so without this an
		// attacker could replay another tenant's outbox payload to their own endpoint.
		if outbox.TenantID != ep.TenantID {
			return eventNotFoundError{eventID}
		}
		body, err := event.DeliveryBody(ctx, outbox, publicIDs)
		if err != nil {
			return err
		}
		history, err := historyRepo.Create(ctx, &DeliveryHistory{
			WebhookEndpointID: ep.WebhookEndpointID,
			EventID:           outbox.EventID,
			EventType:         outbox.EventType,
			TenantID:          outbox.TenantID,
			AttemptCount:      0,
			FinalStatus:       "pending",
			IsReplay:          isReplay,
		})
		if err != nil {
			return err
		}
		attemptOnce(ctx, &ep, outbox.EventID, outbox.EventType, body, history, historyRepo, endpointRepo)
		return nil
	}
}

// NewDeliveryRetrier adapts the delivery history to the event retrier.
func NewDeliveryRetrier(historyRepo DeliveryHistoryRepository, endpointRepo WebhookEndpointRepository) event.DeliveryHistoryRetrier {
	return &deliveryRetrierAdapter{historyRepo: historyRepo, endpointRepo: endpointRepo}
}

// deliveryRetrierAdapter implements event.DeliveryHistoryRetrier by joining
// pending delivery_history rows with their owning endpoint.
type deliveryRetrierAdapter struct {
	historyRepo  DeliveryHistoryRepository
	endpointRepo WebhookEndpointRepository
}

func (a *deliveryRetrierAdapter) FindPendingRetries(ctx context.Context) ([]event.DeliveryRetryRecord, error) {
	histories, err := a.historyRepo.FindPendingRetries(ctx)
	if err != nil {
		return nil, err
	}
	records := make([]event.DeliveryRetryRecord, 0, len(histories))
	for _, h := range histories {
		ep, err := a.endpointRepo.FindByID(ctx, h.WebhookEndpointID)
		if err != nil || ep == nil {
			continue
		}
		// Skip endpoints that are no longer active (e.g. quarantined/disabled).
		if ep.Status != shared.StatusActive {
			continue
		}
		records = append(records, event.DeliveryRetryRecord{
			DeliveryHistoryID:   h.DeliveryHistoryID,
			DeliveryHistoryUUID: h.DeliveryHistoryUUID.String(),
			WebhookEndpointID:   h.WebhookEndpointID,
			EventID:             h.EventID.String(),
			EventType:           h.EventType,
			TenantID:            h.TenantID,
			AttemptCount:        h.AttemptCount,
			URL:                 ep.URL,
			SecretEncrypted:     ep.SecretEncrypted,
			TimeoutSeconds:      ep.TimeoutSeconds,
			MaxRetries:          ep.MaxRetries,
		})
	}
	return records, nil
}
