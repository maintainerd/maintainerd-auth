package oauth

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingSyncer struct {
	calls atomic.Int32
	err   error
}

func (s *countingSyncer) SyncKeys(context.Context) error {
	s.calls.Add(1)
	return s.err
}

// ARC-014: the sync worker reloads through the key service on every tick,
// keeps going after a failed reload, and returns once ctx is cancelled.
func TestStartSigningKeySync_SyncsEveryTickUntilCancelled(t *testing.T) {
	keys := &countingSyncer{err: errors.New("db down")}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { StartSigningKeySync(ctx, keys, time.Millisecond); close(done) }()

	require.Eventually(t, func() bool { return keys.calls.Load() >= 2 }, 5*time.Second, time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not return after ctx was cancelled")
	}
}

func TestStartSigningKeySync_ReturnsWithoutAKeyService(t *testing.T) {
	StartSigningKeySync(context.Background(), nil, time.Millisecond)
}

func TestKeyRotationService_SyncKeysReadsTheSharedRows(t *testing.T) {
	svc := newKeyRotationSvc(t, KeyRotationServiceDeps{Repo: &fakeSigningKeyRepo{findErr: errors.New("boom")}})
	err := svc.SyncKeys(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query DB")
}
