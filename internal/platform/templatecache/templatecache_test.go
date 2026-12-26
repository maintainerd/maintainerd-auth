package templatecache

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCache(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	cache := New[string](rdb, "tpl")
	reads := 0
	read := func() (string, error) { reads++; return "source", nil }
	load := func(c *Cache[string]) string {
		got, err := c.Load(ctx, 7, "welcome", read)
		require.NoError(t, err)
		return got
	}

	assert.Equal(t, "source", load(cache))
	assert.Equal(t, "source", load(cache))
	assert.Equal(t, 1, reads, "the second load is served from Redis")
	assert.Equal(t, TTL, mr.TTL("tpl:7:welcome"))

	cache.Invalidate(7, "welcome")
	load(cache)
	assert.Equal(t, 2, reads, "invalidation reads again")

	require.NoError(t, mr.Set("tpl:7:welcome", "not json"))
	load(cache)
	assert.Equal(t, 3, reads, "an unreadable entry is a miss")

	boom := errors.New("boom")
	_, err := cache.Load(ctx, 7, "other", func() (string, error) { return "", boom })
	require.ErrorIs(t, err, boom)
	assert.False(t, mr.Exists("tpl:7:other"), "a failed read is not cached")

	mr.Close()
	assert.Equal(t, "source", load(cache), "Redis being down falls back to the read")
}

func TestCache_NilReadsThrough(t *testing.T) {
	cache := New[string](nil, "tpl")
	assert.Nil(t, cache)
	got, err := cache.Load(context.Background(), 1, "t", func() (string, error) { return "source", nil })
	require.NoError(t, err)
	assert.Equal(t, "source", got)
	assert.NotPanics(t, func() { cache.Invalidate(1, "t") })
}
