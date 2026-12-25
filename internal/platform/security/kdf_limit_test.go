package security

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withKDFCapacity swaps in a limiter of n threads and a short wait for one test.
func withKDFCapacity(t *testing.T, n int64, wait time.Duration) {
	t.Helper()
	prevSem, prevWait := kdfThreads, PasswordHashMaxWait
	kdfThreads, PasswordHashMaxWait = newKDFLimiter(int(n)), wait
	t.Cleanup(func() { kdfThreads, PasswordHashMaxWait = prevSem, prevWait })
}

func TestComparePasswordContext_ShedsWhenHashingIsAtCapacity(t *testing.T) {
	hash, err := HashPasswordWithPolicy(context.Background(), []byte("s3cret-pass"), PasswordPolicy{HashAlgorithm: "argon2id"})
	require.NoError(t, err)
	bcryptHash, err := HashPassword(context.Background(), []byte("s3cret-pass"))
	require.NoError(t, err)
	withKDFCapacity(t, 1, 50*time.Millisecond)

	// A free slot: the comparison runs, and argon2id's 4 lanes are capped at
	// the capacity rather than waiting for slots that do not exist.
	ok, err := ComparePasswordContext(context.Background(), hash, []byte("s3cret-pass"))
	require.NoError(t, err)
	assert.True(t, ok)

	// Every slot taken: a sign-in gives up after the wait, for either format,
	// and a busy answer is not a verdict on the password.
	require.NoError(t, kdfThreads.sem.Acquire(context.Background(), 1))
	start := time.Now()
	for _, h := range [][]byte{hash, bcryptHash} {
		ok, err = ComparePasswordContext(context.Background(), h, []byte("s3cret-pass"))
		assert.ErrorIs(t, err, ErrPasswordHashingBusy)
		assert.False(t, ok)
	}
	assert.Less(t, time.Since(start), 2*time.Second)

	// A caller without a way to refuse waits for the slot instead.
	done := make(chan bool, 1)
	go func() { done <- ComparePassword(hash, []byte("s3cret-pass")) }()
	select {
	case <-done:
		t.Fatal("ComparePassword ran without a slot")
	case <-time.After(100 * time.Millisecond):
	}
	kdfThreads.sem.Release(1)
	select {
	case ok := <-done:
		assert.True(t, ok)
	case <-time.After(10 * time.Second):
		t.Fatal("ComparePassword did not run once the slot was free")
	}
}

func TestComparePasswordContext_CancelledContextIsBusy(t *testing.T) {
	withKDFCapacity(t, 1, time.Minute)
	require.NoError(t, kdfThreads.sem.Acquire(context.Background(), 1))
	defer kdfThreads.sem.Release(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ComparePasswordContext(ctx, GetDummyBcryptHash(), []byte("x"))
	assert.ErrorIs(t, err, ErrPasswordHashingBusy)
}

func TestKDFThreadsFor(t *testing.T) {
	assert.Equal(t, 4, kdfThreadsFor("argon2id", nil))
	assert.Equal(t, 2, kdfThreadsFor("argon2id", map[string]int{"p": 2}))
	assert.Equal(t, 1, kdfThreadsFor("scrypt", map[string]int{"p": 1}))
	assert.Equal(t, 1, kdfThreadsFor("pbkdf2", nil))
}
