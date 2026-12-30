package cache

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaimJTI_FirstUseOnly(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	first, err := c.ClaimJTI(ctx, "jti-1", time.Minute)
	require.NoError(t, err)
	assert.True(t, first, "the first claim of a jti succeeds")

	again, err := c.ClaimJTI(ctx, "jti-1", time.Minute)
	require.NoError(t, err)
	assert.False(t, again, "a second claim of the same jti is refused")

	other, err := c.ClaimJTI(ctx, "jti-2", time.Minute)
	require.NoError(t, err)
	assert.True(t, other, "a different jti is unaffected")
}
