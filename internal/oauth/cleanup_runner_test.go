package oauth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// ARC-004: oauth purges only its own tables; the other domains' purges are
// handed in by the composition root.
func TestOAuthExpiredRowPurges_OnlyOAuthTables(t *testing.T) {
	purges := oauthExpiredRowPurges(nil)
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
