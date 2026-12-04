package authevent

import (
	"context"
	"testing"
	"time"
)

// ARC-014: the partition manager runs in its caller's goroutine until ctx is
// cancelled, so shutdown can wait for it; it used to spawn its own and return.
func TestStartPartitionManager_BlocksUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { StartPartitionManager(ctx, nil, time.Hour); close(done) }()

	select {
	case <-done:
		t.Fatal("returned before ctx was cancelled")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not return after ctx was cancelled")
	}
}
