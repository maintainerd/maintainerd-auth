package cache

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalPolicySets(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	later := now.Add(time.Minute)

	t.Run("kept under its generation until it expires", func(t *testing.T) {
		c, _ := newTestCache(t)
		_, epoch, ok := c.LocalPolicySet("1", "k", now)
		require.False(t, ok)
		c.KeepLocalPolicySet("1", "k", epoch, "set", later)
		v, _, ok := c.LocalPolicySet("1", "k", now)
		assert.True(t, ok)
		assert.Equal(t, "set", v)
		_, _, ok = c.LocalPolicySet("1", "k", later)
		assert.False(t, ok, "expired")
	})

	t.Run("another generation empties the map", func(t *testing.T) {
		c, _ := newTestCache(t)
		_, epoch, _ := c.LocalPolicySet("1", "k", now)
		c.KeepLocalPolicySet("1", "k", epoch, "set", later)
		_, _, ok := c.LocalPolicySet("2", "k", now)
		assert.False(t, ok)
		_, _, ok = c.LocalPolicySet("1", "k", now)
		assert.False(t, ok, "an older generation's entries are gone, not revived")
	})

	t.Run("a load from an older generation is not kept", func(t *testing.T) {
		c, _ := newTestCache(t)
		_, epoch, _ := c.LocalPolicySet("1", "k", now)
		c.LocalPolicySet("2", "other", now) // a newer reader moved the generation
		c.KeepLocalPolicySet("1", "k", epoch, "stale", later)
		_, _, ok := c.LocalPolicySet("2", "k", now)
		assert.False(t, ok)
	})

	purges := map[string]func(c *Cache){
		"InvalidatePolicySets": func(c *Cache) { c.InvalidatePolicySets(ctx) },
		"InvalidateUserAll":    func(c *Cache) { c.InvalidateUserAll(ctx, "sub") },
		"InvalidateTenant":     func(c *Cache) { c.InvalidateTenant(ctx, 7) },
		"InvalidateAllUsers":   func(c *Cache) { c.InvalidateAllUsers(ctx) },
	}
	for name, purge := range purges {
		t.Run(name+" purges in process even when Redis is down", func(t *testing.T) {
			c, mr := newTestCache(t)
			_, epoch, _ := c.LocalPolicySet("1", "k", now)
			c.KeepLocalPolicySet("1", "k", epoch, "set", later)
			mr.Close()
			purge(c)
			_, _, ok := c.LocalPolicySet("1", "k", now)
			assert.False(t, ok)
		})
	}

	t.Run("a load that began before a purge is not kept", func(t *testing.T) {
		c, _ := newTestCache(t)
		_, epoch, _ := c.LocalPolicySet("1", "k", now)
		c.InvalidatePolicySets(ctx)
		c.LocalPolicySet("1", "k", now) // a reader after the purge, same generation
		c.KeepLocalPolicySet("1", "k", epoch, "read before the change", later)
		_, _, ok := c.LocalPolicySet("1", "k", now)
		assert.False(t, ok)
	})

	t.Run("the map is bounded", func(t *testing.T) {
		c, _ := newTestCache(t)
		_, epoch, _ := c.LocalPolicySet("1", "k", now)
		for i := range localPolicySetMaxEntries {
			c.KeepLocalPolicySet("1", strconv.Itoa(i), epoch, i, later)
		}
		require.Len(t, c.local.entries, localPolicySetMaxEntries)
		c.KeepLocalPolicySet("1", "one-more", epoch, "x", later)
		assert.Len(t, c.local.entries, 1)
	})
}
