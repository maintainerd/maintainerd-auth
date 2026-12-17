package oauth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// ARC-004: oauth purges only its own tables; the other domains' purges are
// handed in by the composition root.
func TestOAuthExpiredRowPurges_OnlyOAuthTables(t *testing.T) {
	purges := ExpiredRowPurges(nil, 0)
	assert.Len(t, purges, 10)
	for _, p := range purges {
		assert.True(t, strings.HasPrefix(p.Table, "oauth_"), p.Table)
		assert.NotNil(t, p.Purge, p.Table)
	}
}

// ARC-014: the cleanup runner runs in its caller's goroutine until ctx is
// cancelled, so shutdown can wait for it; it used to spawn its own and return.
func TestStartCleanupRunner_BlocksUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { StartCleanupRunner(ctx, nil, time.Hour, nil); close(done) }()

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

// ARC-014: the runner reaches the database only through the lock and purges it
// is handed; each tick runs every purge under the lock, and a lost or failed
// lock skips the tick.
func TestStartCleanupRunner_RunsPurgesUnderTheLock(t *testing.T) {
	var mu sync.Mutex
	var locks, purged int
	results := []struct {
		ran bool
		err error
	}{{true, nil}, {false, nil}, {false, errors.New("lock down")}}
	lock := func(_ context.Context, fn func()) (bool, error) {
		mu.Lock()
		r := results[locks%len(results)]
		locks++
		mu.Unlock()
		if r.ran {
			fn()
		}
		return r.ran, r.err
	}
	purge := func(_ context.Context, _ time.Time) (int64, error) {
		mu.Lock()
		defer mu.Unlock()
		purged++
		return 1, nil
	}
	failing := func(context.Context, time.Time) (int64, error) { return 0, errors.New("delete failed") }

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		StartCleanupRunner(ctx, lock, time.Millisecond, []database.ExpiredRowPurge{
			{Table: "a", Purge: purge}, {Table: "b", Purge: failing},
		})
		close(done)
	}()
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return locks >= 4
	}, 5*time.Second, time.Millisecond)
	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, (locks+2)/3, purged, "purges run only on the ticks the lock was won")
}

func TestNewCleanupLock_FailsWithoutAPool(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1"}), &gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ran, err := NewCleanupLock(db)(ctx, func() { t.Fatal("ran without the lock") })
	assert.False(t, ran)
	assert.Error(t, err)
}
