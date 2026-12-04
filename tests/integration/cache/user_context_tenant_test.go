//go:build integration

package cache_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_UserContext_TenantIsolation (TST-013 case 9): the same sub
// cached through tenant A's client is never served for tenant B's client, the
// two entries live under distinct Redis keys, and invalidating tenant A leaves
// tenant B's entry intact (and vice versa it is B's own context, not A's).
func TestIntegration_UserContext_TenantIsolation(t *testing.T) {
	c, rdb := newTestCache(t)
	ctx := context.Background()
	sub := uuid.NewString()
	ucFor := func(tenantID int64, email string) *authctx.UserContext {
		return &authctx.UserContext{
			User:   &authctx.AuthUser{UserID: tenantID * 10, UserUUID: uuid.New(), Email: email},
			Tenant: &authctx.AuthTenant{TenantID: tenantID, TenantUUID: uuid.New()},
		}
	}

	c.SetUserContext(ctx, sub, "client-of-a", ucFor(101, "u@tenant-a.test"))
	assert.Nil(t, c.GetUserContext(ctx, sub, "client-of-b"), "A's entry must not answer for B's client")
	assert.NotEqual(t, cache.UserContextKeyFor(sub, "client-of-a"), cache.UserContextKeyFor(sub, "client-of-b"))
	n, err := rdb.Exists(ctx, cache.UserContextKeyFor(sub, "client-of-b")).Result()
	require.NoError(t, err)
	assert.Zero(t, n, "nothing was written under B's key")

	c.SetUserContext(ctx, sub, "client-of-b", ucFor(202, "u@tenant-b.test"))
	gotB := c.GetUserContext(ctx, sub, "client-of-b")
	require.NotNil(t, gotB)
	assert.Equal(t, int64(202), gotB.Tenant.TenantID)
	assert.Equal(t, "u@tenant-b.test", gotB.User.Email)

	c.InvalidateTenant(ctx, 101)
	assert.Nil(t, c.GetUserContext(ctx, sub, "client-of-a"), "tenant A's invalidation drops A's entry")
	gotB = c.GetUserContext(ctx, sub, "client-of-b")
	require.NotNil(t, gotB, "and leaves tenant B's entry alone")
	assert.Equal(t, int64(202), gotB.Tenant.TenantID)
}
