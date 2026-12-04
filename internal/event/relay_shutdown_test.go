package event

import (
	"context"
	"sync"
	"testing"
	"time"
)

type oneRowOutboxRepo struct {
	relayMockOutboxRepo
	once sync.Once
}

func (m *oneRowOutboxRepo) ClaimUnpublished(context.Context, int) ([]Outbox, error) {
	var rows []Outbox
	m.once.Do(func() { rows = []Outbox{{OutboxID: 1}} })
	return rows, nil
}

// PLT-021: cancelling Run's ctx cancels an in-flight delivery, so a slow
// receiver cannot hold shutdown for its whole timeout.
func TestRelay_CancelAbortsInFlightDelivery(t *testing.T) {
	started := make(chan struct{})
	r := NewRelay(&oneRowOutboxRepo{},
		func(ctx context.Context, _ *Outbox) error {
			close(started)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Minute): // a receiver that never answers
				return nil
			}
		},
		func(context.Context, *Outbox) error { return nil },
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()

	select {
	case <-started:
	case <-time.After(relayPollInterval + 5*time.Second):
		t.Fatal("relay never claimed the row")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run waited for the in-flight delivery instead of cancelling it")
	}
}
