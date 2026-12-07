package tenant

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

func freeLock(_ context.Context, fn func()) (bool, error) { fn(); return true, nil }

// blockingPurger counts purge passes and holds the first one until released.
type blockingPurger struct {
	passes  atomic.Int32
	release chan struct{}
}

func (p *blockingPurger) ExpiredTenantIDs(context.Context, time.Time) ([]int64, error) {
	p.passes.Add(1)
	<-p.release
	return nil, nil
}
func (p *blockingPurger) PurgeTenant(context.Context, int64) error          { return nil }
func (p *blockingPurger) PruneSlugHistory(context.Context, time.Time) error { return nil }

// Two replicas start tenant retention at the same moment and share one lock:
// the purge runs once, the other replica skips it (PLT-035).
func TestTenantRetentionRunner_TwoReplicasPurgeOnce(t *testing.T) {
	var mu sync.Mutex
	var attempts atomic.Int32
	shared := database.JobLock(func(_ context.Context, fn func()) (bool, error) {
		attempts.Add(1)
		if !mu.TryLock() {
			return false, nil
		}
		defer mu.Unlock()
		fn()
		return true, nil
	})
	purger := &blockingPurger{release: make(chan struct{})}

	ctx, cancel := context.WithCancel(context.Background())
	var replicas sync.WaitGroup
	for range 2 {
		replicas.Add(1)
		go func() { defer replicas.Done(); StartRetentionRunner(ctx, shared, purger, time.Hour, time.Hour) }()
	}
	require.Eventually(t, func() bool { return attempts.Load() == 2 }, 5*time.Second, time.Millisecond)
	close(purger.release)
	cancel()
	replicas.Wait()

	assert.Equal(t, int32(1), purger.passes.Load())
}

// A replica that loses the lock does no work at all.
func TestTenantRetentionRunner_HeldLockSkipsThePurge(t *testing.T) {
	held := database.JobLock(func(context.Context, func()) (bool, error) { return false, nil })
	purger := &blockingPurger{release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	StartRetentionRunner(ctx, held, purger, time.Hour, time.Hour)

	assert.Zero(t, purger.passes.Load())
}
