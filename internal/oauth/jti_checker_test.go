package oauth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
)

// revocationTable is an in-memory stand-in for oauth_token_revocations.
type revocationTable struct {
	revoked map[string]bool
	err     error
	calls   int
}

func (r *revocationTable) IsRevokedByJTI(_ context.Context, jti string) (bool, error) {
	r.calls++
	return r.revoked[jti], r.err
}

// PLT-034: Redis is a fast path, never a single point of failure. With Redis
// up, down or flushed, a valid token passes and a revoked one is refused; only
// when Postgres fails too does the check fail closed.
func TestJTIChecker(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	denylist := cache.New(redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1, DialTimeout: 100 * time.Millisecond}))
	db := &revocationTable{revoked: map[string]bool{"logged-out": true}}
	check := NewJTIChecker(denylist, db)

	t.Run("redis hit answers without the database", func(t *testing.T) {
		require.NoError(t, denylist.DenyJTI(ctx, "logged-out", time.Hour))
		db.calls = 0
		denied, err := check(ctx, "logged-out")
		require.NoError(t, err)
		assert.True(t, denied)
		assert.Zero(t, db.calls)
	})

	t.Run("flushed redis still refuses a logged-out token", func(t *testing.T) {
		mr.FlushAll()
		denied, err := check(ctx, "logged-out")
		require.NoError(t, err)
		assert.True(t, denied)
	})

	t.Run("redis down: a valid token passes", func(t *testing.T) {
		mr.Close()
		denied, err := check(ctx, "valid")
		require.NoError(t, err)
		assert.False(t, denied)
	})

	t.Run("redis down: a revoked token is refused", func(t *testing.T) {
		denied, err := check(ctx, "logged-out")
		require.NoError(t, err)
		assert.True(t, denied)
	})

	t.Run("redis and postgres down: fail closed", func(t *testing.T) {
		db.err = errors.New("postgres down")
		_, err := check(ctx, "valid")
		require.Error(t, err)
	})
}
