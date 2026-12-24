package security

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useVerifiedSecretCache gives a test its own cache and a movable clock.
func useVerifiedSecretCache(t *testing.T) (*verifiedSecretCache, *time.Time) {
	t.Helper()
	now := time.Now()
	c := newVerifiedSecretCache()
	c.now = func() time.Time { return now }
	prev := verifiedSecrets
	verifiedSecrets = c
	t.Cleanup(func() { verifiedSecrets = prev })
	return c, &now
}

func TestCompareClientSecret_VerifiedCache(t *testing.T) {
	ctx := context.Background()

	t.Run("a correct secret is cached and the next check skips the slow hash", func(t *testing.T) {
		c, _ := useVerifiedSecretCache(t)
		hash, err := HashClientSecret(ctx, "secret-one")
		require.NoError(t, err)
		require.True(t, CompareClientSecret("secret-one", hash))
		require.Len(t, c.entries, 1)
		assert.NotContains(t, string(c.entries[hash].mac), "secret-one", "the cache holds a MAC, never the secret")

		start := time.Now()
		assert.True(t, CompareClientSecret("secret-one", hash))
		assert.Less(t, time.Since(start), 5*time.Millisecond, "a cached verification costs no bcrypt")
	})

	t.Run("a wrong secret is never cached and is refused even next to a cached right one", func(t *testing.T) {
		c, _ := useVerifiedSecretCache(t)
		hash, err := HashClientSecret(ctx, "right")
		require.NoError(t, err)
		assert.False(t, CompareClientSecret("wrong", hash))
		assert.Empty(t, c.entries, "a failed verification writes nothing")

		require.True(t, CompareClientSecret("right", hash))
		assert.False(t, CompareClientSecret("wrong", hash))
		assert.False(t, CompareClientSecret("", hash))
		assert.False(t, CompareClientSecret("right ", hash))
	})

	t.Run("rotation: the old secret does not verify against the new hash, the new one does", func(t *testing.T) {
		useVerifiedSecretCache(t)
		oldHash, err := HashClientSecret(ctx, "old")
		require.NoError(t, err)
		require.True(t, CompareClientSecret("old", oldHash))

		newHash, err := HashClientSecret(ctx, "new")
		require.NoError(t, err)
		assert.False(t, CompareClientSecret("old", newHash), "a cached old secret is bound to the old hash")
		assert.True(t, CompareClientSecret("new", newHash))
		assert.False(t, CompareClientSecret("new", oldHash), "one client's cached secret never verifies another hash")
	})

	t.Run("an entry expires after the TTL", func(t *testing.T) {
		c, now := useVerifiedSecretCache(t)
		c.remember("not-a-real-hash", "s")
		assert.True(t, CompareClientSecret("s", "not-a-real-hash"), "served from the cache")
		*now = now.Add(verifiedSecretTTL)
		assert.False(t, CompareClientSecret("s", "not-a-real-hash"), "expired, so the slow path decides (and rejects a non-hash)")
	})

	t.Run("the cache is bounded", func(t *testing.T) {
		c, _ := useVerifiedSecretCache(t)
		for i := range verifiedSecretMaxEntries {
			c.remember("h"+strconv.Itoa(i), "s")
		}
		require.Len(t, c.entries, verifiedSecretMaxEntries)
		c.remember("one-more", "s")
		assert.Len(t, c.entries, 1)
		assert.True(t, c.verified("one-more", "s"))
		assert.False(t, c.verified("h0", "s"))
	})

	t.Run("each process has its own MAC key", func(t *testing.T) {
		a, b := newVerifiedSecretCache(), newVerifiedSecretCache()
		assert.NotEqual(t, a.mac("h", "s"), b.mac("h", "s"))
	})

	t.Run("a KDF-envelope hash is cached the same way", func(t *testing.T) {
		c, _ := useVerifiedSecretCache(t)
		hash, err := hashPasswordKDF(context.Background(), []byte("kdf-secret"), "pbkdf2")
		require.NoError(t, err)
		assert.False(t, CompareClientSecret("nope", hash))
		require.True(t, CompareClientSecret("kdf-secret", hash))
		assert.True(t, c.verified(hash, "kdf-secret"))
	})
}
