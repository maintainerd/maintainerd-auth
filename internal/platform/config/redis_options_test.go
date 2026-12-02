package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PLT-020: rediss:// was dialled verbatim as host:port and never connected; it
// is parsed as a URL now, with TLS verifying the host name.
func TestRedisOptions(t *testing.T) {
	opts, err := redisOptions("rediss://cache.internal:6380/2", "", false)
	require.NoError(t, err)
	assert.Equal(t, "cache.internal:6380", opts.Addr)
	assert.Equal(t, 2, opts.DB)
	require.NotNil(t, opts.TLSConfig)
	assert.Equal(t, "cache.internal", opts.TLSConfig.ServerName)

	opts, err = redisOptions("cache.internal:6379", "pw", true)
	require.NoError(t, err)
	assert.Equal(t, "cache.internal:6379", opts.Addr)
	assert.Equal(t, "pw", opts.Password)
	require.NotNil(t, opts.TLSConfig)
	assert.Equal(t, "cache.internal", opts.TLSConfig.ServerName)

	opts, err = redisOptions("redis-db:6379", "", false)
	require.NoError(t, err)
	assert.Nil(t, opts.TLSConfig)

	_, err = redisOptions("rediss://%zz", "", false)
	assert.Error(t, err)
}
