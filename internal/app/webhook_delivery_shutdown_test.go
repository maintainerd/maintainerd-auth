package app

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
)

type rescheduleRecorder struct {
	recordingHistoryRepo
	attemptCount int
	status       string
	next         *time.Time
}

func (r *rescheduleRecorder) UpdateAttempt(_ context.Context, _ int64, attemptCount int, _ *int, _ string, _ string, next *time.Time, status string) error {
	r.attempted, r.attemptCount, r.next, r.status = true, attemptCount, next, status
	return nil
}

// PLT-021: a delivery aborted by our own shutdown is rescheduled at once
// without spending an attempt; it is neither dead-lettered nor counted against
// the endpoint, even on its last allowed attempt.
func TestAttemptOnce_ShutdownReschedulesWithoutSpendingAnAttempt(t *testing.T) {
	origKey := config.AppEncryptionKey
	config.AppEncryptionKey = []byte("00000000000000000000000000000001")
	t.Cleanup(func() { config.AppEncryptionKey = origKey })
	secret, err := crypto.EncryptAtRest("s3cret", crypto.AtRestContext(crypto.PurposeWebhookSecret, 3))
	require.NoError(t, err)

	ep := &webhook.WebhookEndpoint{
		WebhookEndpointID: 1,
		TenantID:          3,
		URL:               "https://192.0.2.1/hook",
		SecretEncrypted:   secret,
		MaxRetries:        0, // this is the last attempt
		TimeoutSeconds:    1,
	}
	history := &webhook.DeliveryHistory{DeliveryHistoryID: 7, DeliveryHistoryUUID: uuid.New(), AttemptCount: 0}
	hist := &rescheduleRecorder{}
	eps := &recordingEndpointRepo{}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	attemptOnce(ctx, ep, uuid.New(), "user.created", []byte(`{}`), history, hist, eps)

	assert.False(t, hist.deadLettered)
	assert.Zero(t, eps.failures)
	require.True(t, hist.attempted)
	assert.Equal(t, "pending", hist.status)
	assert.Equal(t, 0, hist.attemptCount, "no attempt spent")
	require.NotNil(t, hist.next)
	assert.WithinDuration(t, time.Now(), *hist.next, 5*time.Second)
}
