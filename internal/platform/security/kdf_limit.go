package security

import (
	"context"
	"errors"
	"runtime"
	"time"

	"golang.org/x/sync/semaphore"
)

// ErrPasswordHashingBusy is returned by the bounded comparison when no hashing
// slot freed up within PasswordHashMaxWait: the server is past its password
// hashing capacity. A sign-in answers it with 503, never as a wrong password.
var ErrPasswordHashingBusy = errors.New("password hashing is at capacity")

// PasswordHashMaxWait is how long a sign-in waits for a hashing slot before it
// is shed with ErrPasswordHashingBusy. 50 sign-ins at once (argon2id, default
// policy) drain in 2.8-3.5 s on 4 vCPU, measured on the TST-030 stack; a CI
// runner about twice as slow shed 21 of them at a 5 s bound (scale run
// 51561560070). 10 s leaves that burst room on a slow host and still ends a
// queue that only grows.
var PasswordHashMaxWait = 10 * time.Second

// kdfThreads bounds the CPU threads that password hashing may run at once, to
// the CPUs Go schedules on. Weighting a hash by its lanes, not one slot per
// hash, is measured: with 50 sign-ins at once and 50 cheap requests a second
// beside them on 4 vCPU, the cheap requests' p95 was 8-15 ms by lanes and
// 163-196 ms by hash (four argon2id hashes, 16 lane goroutines), while the
// sign-ins drained only about 20 % faster. argon2id at the default policy is 64 MiB and 4
// lanes per hash: unbounded, 50 concurrent sign-ins ran 200 lane goroutines
// over 3.2 GB and left every other request a sliver of 4 vCPU for about
// 1.5 s, which was the introspect p95 of the scale run (TST-030). Bounded,
// hashing still uses every idle CPU, its memory stays at a few hashes, and
// the scheduler shares the CPUs with the requests that are not hashing.
var kdfThreads = newKDFLimiter(max(1, runtime.GOMAXPROCS(0)))

// kdfLimiter is the semaphore and its size: a weight is capped at the size the
// semaphore was made with, which a later GOMAXPROCS change does not move (a
// weight above it would never be granted).
type kdfLimiter struct {
	sem  *semaphore.Weighted
	size int64
}

func newKDFLimiter(size int) *kdfLimiter {
	return &kdfLimiter{sem: semaphore.NewWeighted(int64(size)), size: int64(size)}
}

// uncancellable is the context of the wait of a caller that cannot refuse a
// comparison and has no ctx to give (ComparePassword, CompareClientSecret).
var uncancellable = context.Background()

// holdKDFSlot runs fn holding `threads` hashing slots, waiting as long as it
// takes: hashing a new password or secret is not shed. ctx's values and
// trace pass through; its cancellation does not, as before the limiter.
func holdKDFSlot(ctx context.Context, threads int, fn func()) {
	lim := kdfThreads
	w := lim.weight(threads)
	_ = lim.sem.Acquire(context.WithoutCancel(ctx), w) // never fails without a deadline
	defer lim.sem.Release(w)
	fn()
}

// kdfSlot runs fn holding `threads` hashing slots, or refuses with
// ErrPasswordHashingBusy.
type kdfSlot func(threads int, fn func()) error

// waitForKDFSlot waits for the slots as long as it takes: for the callers that
// have no way to refuse.
func waitForKDFSlot(threads int, fn func()) error {
	lim := kdfThreads
	w := lim.weight(threads)
	_ = lim.sem.Acquire(uncancellable, w) // never fails without a deadline
	defer lim.sem.Release(w)
	fn()
	return nil
}

// shedAfterKDFWait is the slot of a sign-in: it waits at most
// PasswordHashMaxWait, or until ctx ends, then returns ErrPasswordHashingBusy.
func shedAfterKDFWait(ctx context.Context) kdfSlot {
	return func(threads int, fn func()) error {
		lim := kdfThreads
		w := lim.weight(threads)
		wait, cancel := context.WithTimeout(ctx, PasswordHashMaxWait)
		err := lim.sem.Acquire(wait, w)
		cancel()
		if err != nil {
			return ErrPasswordHashingBusy
		}
		defer lim.sem.Release(w)
		fn()
		return nil
	}
}

// weight caps a hash's threads at the limiter's size.
func (l *kdfLimiter) weight(threads int) int64 {
	return min(max(int64(threads), 1), l.size)
}
