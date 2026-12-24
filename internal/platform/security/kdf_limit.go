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
// is shed with ErrPasswordHashingBusy. Long enough for a burst of sign-ins to
// drain (50 at once is about 1.5 s of argon2id on 4 vCPU), short of a client's
// patience; past it the queue only grows.
var PasswordHashMaxWait = 5 * time.Second

// kdfThreads bounds the CPU threads that password hashing may run at once, to
// the CPUs Go schedules on. argon2id at the default policy is 64 MiB and 4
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

// withKDFSlot runs fn holding `threads` hashing slots (at most the capacity).
// With shed it waits at most PasswordHashMaxWait (or until ctx ends) and
// returns ErrPasswordHashingBusy past it; without, it waits as long as it
// takes, for the callers that have no way to refuse.
func withKDFSlot(ctx context.Context, shed bool, threads int, fn func()) error {
	lim := kdfThreads
	w := min(max(int64(threads), 1), lim.size)
	if !shed {
		_ = lim.sem.Acquire(context.WithoutCancel(ctx), w) // never fails without a deadline
	} else {
		wait, cancel := context.WithTimeout(ctx, PasswordHashMaxWait)
		err := lim.sem.Acquire(wait, w)
		cancel()
		if err != nil {
			return ErrPasswordHashingBusy
		}
	}
	defer lim.sem.Release(w)
	fn()
	return nil
}
