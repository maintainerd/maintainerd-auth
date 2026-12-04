package event

import (
	"context"
	"testing"
	"time"
)

// ARC-014 / PLT-021: every event worker is built idle and runs only inside
// Run(ctx); cancelling ctx makes Run return, so shutdown can wait for it.
func TestEventWorkers_RunReturnsOnCancel(t *testing.T) {
	workers := map[string]func(context.Context){
		"relay":     NewRelay(&relayMockOutboxRepo{}, nil, nil).Run,
		"retrier":   NewBackgroundRetrier(nil, func(context.Context, DeliveryRetryRecord) error { return nil }).Run,
		"retention": NewRetentionRunner(nil, nil).Run,
		"writeGate": NewWriteGate(gateEventTypes{}, nil, nil, nil, nil).Run,
	}
	for name, run := range workers {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { run(ctx); close(done) }()

			select {
			case <-done:
				t.Fatal("Run returned before ctx was cancelled")
			case <-time.After(50 * time.Millisecond):
			}
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return after ctx was cancelled")
			}
		})
	}
}

// gateEventTypes satisfies EventTypeRepository for the gate's refresh.
type gateEventTypes struct{ EventTypeRepository }

func (gateEventTypes) FindAllActive(_ context.Context) ([]EventType, error) { return nil, nil }
