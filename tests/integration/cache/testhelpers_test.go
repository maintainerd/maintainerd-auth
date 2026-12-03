//go:build integration

package cache_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
	"github.com/redis/go-redis/v9"
)

// rdb is a real Redis 7 container shared by the package (TST-011).
var rdb *redis.Client

func TestMain(m *testing.M) {
	var stop func()
	var err error
	rdb, stop, err = harness.StartRedis(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration harness:", err)
		os.Exit(1)
	}
	code := m.Run()
	stop()
	os.Exit(code)
}

// newTestCache returns a cache over the shared Redis, emptied first so tests
// do not see each other's keys.
func newTestCache(t *testing.T) (*cache.Cache, *redis.Client) {
	t.Helper()
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	return cache.New(rdb), rdb
}

func exists(t *testing.T, key string) bool {
	t.Helper()
	n, err := rdb.Exists(context.Background(), key).Result()
	if err != nil {
		t.Fatal(err)
	}
	return n == 1
}
