package event

import (
	"context"
	"testing"
	"time"
)

// PLT-021: the retrier and the retention runner can be stopped; their
// goroutines exit instead of running until the process dies.
func TestBackgroundWorkers_Shutdown(t *testing.T) {
	done := make(chan struct{})
	go func() {
		NewBackgroundRetrier(nil, func(context.Context, DeliveryRetryRecord) error { return nil }).Shutdown()
		r := NewRetentionRunner(nil, nil)
		r.Start()
		r.Shutdown()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker Shutdown did not return")
	}
}
