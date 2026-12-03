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

func (m *oneRowOutboxRepo) ClaimUnpublished(int) ([]Outbox, error) {
	var rows []Outbox
	m.once.Do(func() { rows = []Outbox{{OutboxID: 1}} })
	return rows, nil
}

// PLT-021: Shutdown cancels the context of an in-flight delivery, so a slow
// receiver cannot hold shutdown for its whole timeout.
func TestRelay_ShutdownCancelsInFlightDelivery(t *testing.T) {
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

	select {
	case <-started:
	case <-time.After(relayPollInterval + 5*time.Second):
		t.Fatal("relay never claimed the row")
	}
	done := make(chan struct{})
	go func() { r.Shutdown(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown waited for the in-flight delivery instead of cancelling it")
	}
}
