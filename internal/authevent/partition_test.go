package authevent

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ARC-014: the partition manager runs in its caller's goroutine until ctx is
// cancelled, so shutdown can wait for it; it used to spawn its own and return.
func TestStartPartitionManager_BlocksUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { StartPartitionManager(ctx, NewPartitionStore(nil), time.Hour); close(done) }()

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

type fakePartitions struct {
	mu                         sync.Mutex
	ensured, cutoffs, drops    int
	ensureErr, cutoffErr, drop error
	dropped                    int64
}

func (f *fakePartitions) EnsurePartitions(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensured++
	return f.ensureErr
}

func (f *fakePartitions) PartitionDropCutoff(_ context.Context, now time.Time, retention time.Duration) (time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cutoffs++
	return now.Add(-retention), f.cutoffErr
}

func (f *fakePartitions) DropExpiredPartitions(context.Context, time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drops++
	return f.dropped, f.drop
}

func (f *fakePartitions) counts() (int, int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ensured, f.cutoffs, f.drops
}

// ARC-014: the partition manager reaches the table only through its port; it
// keeps ensuring after a failure and returns once ctx is cancelled.
func TestStartPartitionManager_EnsuresEveryTick(t *testing.T) {
	parts := &fakePartitions{ensureErr: errors.New("db down")}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { StartPartitionManager(ctx, parts, time.Millisecond); close(done) }()

	require.Eventually(t, func() bool { e, _, _ := parts.counts(); return e >= 2 }, 5*time.Second, time.Millisecond)
	cancel()
	<-done
}

// The retention runner drops whole months only past the cutoff its port
// reports, and skips the drop when the cutoff cannot be read (PLT-009).
func TestStartRetentionRunner_DropsPartitionsThroughItsPort(t *testing.T) {
	for name, parts := range map[string]*fakePartitions{
		"dropped":        {dropped: 2},
		"drop fails":     {drop: errors.New("drop failed")},
		"cutoff unknown": {cutoffErr: errors.New("no settings")},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				StartRetentionRunner(ctx, &mockRetentionDeleter{}, parts, time.Hour, time.Millisecond)
				close(done)
			}()
			require.Eventually(t, func() bool { _, c, _ := parts.counts(); return c >= 2 }, 5*time.Second, time.Millisecond)
			cancel()
			<-done

			_, cutoffs, drops := parts.counts()
			if parts.cutoffErr != nil {
				assert.Zero(t, drops, "no drop without a cutoff")
			} else {
				assert.InDelta(t, cutoffs, drops, 1)
			}
		})
	}
}

// A store without a pool does nothing, as the db-taking functions did.
func TestPartitionStore_NilDBIsANoop(t *testing.T) {
	store := NewPartitionStore(nil)
	ctx := context.Background()
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

	assert.NoError(t, store.EnsurePartitions(ctx))
	n, err := store.DropExpiredPartitions(ctx, now)
	assert.NoError(t, err)
	assert.Zero(t, n)
	cutoff, err := store.PartitionDropCutoff(ctx, now, time.Hour)
	assert.NoError(t, err)
	assert.Equal(t, now.Add(-time.Hour), cutoff)
}
