package security

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBeginAttempt_NoLimiterWiredIsNoOp(t *testing.T) {
	InitRateLimiter(nil)
	release, err := BeginAttempt(context.Background(), "x", 5)
	require.NoError(t, err)
	require.NotNil(t, release)
	release() // must not panic
}

func TestBeginAttempt_CapsConcurrentPlaces(t *testing.T) {
	_, cli := newMiniredisClient(t)
	InitRateLimiter(cli)
	t.Cleanup(func() { InitRateLimiter(nil) })

	const id = "0:burst@example.com"
	// Take all the places the limit allows; none has been released.
	var held []func()
	for i := 0; i < MaxLoginAttempts; i++ {
		release, err := BeginAttempt(context.Background(), id, MaxLoginAttempts)
		require.NoError(t, err)
		held = append(held, release)
	}
	// With every place held, the next guess cannot get one and is refused.
	_, err := BeginAttempt(context.Background(), id, MaxLoginAttempts)
	require.ErrorIs(t, err, ErrTooManyAtOnce)

	// Releasing one frees exactly one place.
	held[0]()
	release, err := BeginAttempt(context.Background(), id, MaxLoginAttempts)
	require.NoError(t, err)
	release()
	for _, r := range held[1:] {
		r()
	}
}

func TestBeginAttempt_ParallelNeverExceedsTheLimit(t *testing.T) {
	_, cli := newMiniredisClient(t)
	InitRateLimiter(cli)
	t.Cleanup(func() { InitRateLimiter(nil) })

	const id = "0:parallel@example.com"
	var granted atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Never release: count how many hold a place at once.
			if _, err := BeginAttempt(context.Background(), id, MaxLoginAttempts); err == nil {
				granted.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.LessOrEqual(t, granted.Load(), int64(MaxLoginAttempts), "no more places than the limit are ever held at once")
}

func TestCountSend_RefusesPastTheLimit(t *testing.T) {
	_, cli := newMiniredisClient(t)
	InitRateLimiter(cli)
	t.Cleanup(func() { InitRateLimiter(nil) })

	const id = "0:send@example.com"
	for i := 0; i < MaxLoginAttempts; i++ {
		require.NoError(t, CountSend(context.Background(), id))
	}
	assert.Error(t, CountSend(context.Background(), id), "the send past the limit is refused")
}
