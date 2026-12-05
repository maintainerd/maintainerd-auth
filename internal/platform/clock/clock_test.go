package clock_test

import (
	"sync"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/stretchr/testify/assert"
)

func TestFake(t *testing.T) {
	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	f := clock.NewFake(t0)
	assert.Equal(t, t0, f.Now(), "frozen")
	assert.Equal(t, t0, f.Now(), "does not move by itself")

	f.Advance(90 * time.Second)
	assert.Equal(t, t0.Add(90*time.Second), f.Now())
	f.Advance(-time.Second)
	assert.Equal(t, t0.Add(89*time.Second), f.Now())

	t1 := t0.Add(time.Hour)
	f.Set(t1)
	assert.Equal(t, t1, f.Now())
}

func TestFake_ConcurrentAdvance(t *testing.T) {
	t0 := time.Unix(0, 0)
	f := clock.NewFake(t0)
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() { defer wg.Done(); f.Advance(time.Second); _ = f.Now() }()
	}
	wg.Wait()
	assert.Equal(t, t0.Add(50*time.Second), f.Now())
}

func TestNow(t *testing.T) {
	t0 := time.Unix(42, 0)
	assert.Equal(t, t0, clock.Now(clock.NewFake(t0)), "reads the given clock")

	before := time.Now()
	got := clock.Now(nil)
	assert.False(t, got.Before(before), "nil falls back to the wall clock")

	got = clock.Real{}.Now()
	assert.False(t, got.Before(before))
}
