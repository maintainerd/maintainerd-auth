package app

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/stretchr/testify/assert"
)

type recordingHistoryRepo struct {
	webhook.DeliveryHistoryRepository
	deadLettered bool
	attempted    bool
}

func (r *recordingHistoryRepo) MoveToDeadLetter(context.Context, int64, string) error {
	r.deadLettered = true
	return nil
}

func (r *recordingHistoryRepo) UpdateAttempt(context.Context, int64, int, *int, string, string, *time.Time, string) error {
	r.attempted = true
	return nil
}

type recordingEndpointRepo struct {
	webhook.WebhookEndpointRepository
	failures int
}

func (r *recordingEndpointRepo) IncrementConsecutiveFailures(context.Context, int64) (int, error) {
	r.failures++
	return r.failures, nil
}

// PLT-018: a tagged secret that cannot be decrypted used to come back as "", and
// the delivery was signed with an empty HMAC key and sent anyway. It must be
// dead-lettered without a request, and not counted against the endpoint (the
// receiver did nothing wrong).
func TestAttemptOnce_UndecryptableSecretIsNotDelivered(t *testing.T) {
	assert.True(t, crypto.IsEncryptedAtRest("k1:missing-key:AAAA"), "fixture must look like a tagged ciphertext")
	ep := &webhook.WebhookEndpoint{
		WebhookEndpointID: 1,
		// A non-routable https URL: if the code tried to deliver, the attempt
		// would be recorded via UpdateAttempt instead of dead-lettered.
		URL:             "https://192.0.2.1/hook",
		SecretEncrypted: "k1:missing-key:AAAA",
		MaxRetries:      3,
		TimeoutSeconds:  1,
	}
	history := &webhook.DeliveryHistory{DeliveryHistoryID: 7, DeliveryHistoryUUID: uuid.New()}
	hist := &recordingHistoryRepo{}
	eps := &recordingEndpointRepo{}

	attemptOnce(context.Background(), ep, uuid.New(), "user.created", []byte(`{}`), history, hist, eps)

	assert.True(t, hist.deadLettered)
	assert.False(t, hist.attempted)
	assert.Zero(t, eps.failures)
}
