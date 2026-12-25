// Package templatecache caches the source of a tenant's message templates in
// Redis. Email and SMS share it, so both expire and invalidate alike (ARC-005).
package templatecache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// TTL bounds how long a template source is served without a database read.
const TTL = 15 * time.Minute

// Cache holds template sources of type T, keyed per tenant and name. A nil
// *Cache is valid: Load always reads through and Invalidate does nothing.
type Cache[T any] struct {
	rdb    *redis.Client
	prefix string
}

// New returns a cache over rdb, or nil (no cache) when rdb is nil.
func New[T any](rdb *redis.Client, prefix string) *Cache[T] {
	if rdb == nil {
		return nil
	}
	return &Cache[T]{rdb: rdb, prefix: prefix}
}

func (c *Cache[T]) key(tenantID int64, name string) string {
	return fmt.Sprintf("%s:%d:%s", c.prefix, tenantID, name)
}

// Load returns the cached source, or what read returns, which it then caches.
// Redis errors and unreadable entries count as a miss; read's error is returned.
func (c *Cache[T]) Load(ctx context.Context, tenantID int64, name string, read func() (T, error)) (T, error) {
	if c == nil {
		return read()
	}
	if raw, err := c.rdb.Get(ctx, c.key(tenantID, name)).Bytes(); err == nil {
		var cached T
		if json.Unmarshal(raw, &cached) == nil {
			return cached, nil
		}
	}
	source, err := read()
	if err != nil {
		return source, err
	}
	if raw, err := json.Marshal(source); err == nil {
		_ = c.rdb.Set(ctx, c.key(tenantID, name), raw, TTL).Err()
	}
	return source, nil
}

// Invalidate drops the cached source of a template after it changed.
func (c *Cache[T]) Invalidate(tenantID int64, name string) {
	if c == nil {
		return
	}
	_ = c.rdb.Del(context.Background(), c.key(tenantID, name)).Err()
}
