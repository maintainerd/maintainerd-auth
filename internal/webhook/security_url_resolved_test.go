package webhook

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ValidateResolvedHostSafe uses the system resolver directly, so every case
// here avoids network DNS: unparseable/literal hosts never resolve, a cancelled
// context fails the lookup at once, and "localhost" comes from the hosts file.
func TestValidateResolvedHostSafe(t *testing.T) {
	t.Run("unparseable URL is left to structural validation", func(t *testing.T) {
		assert.NoError(t, ValidateResolvedHostSafe(context.Background(), "://bad"))
	})

	t.Run("empty host is left to structural validation", func(t *testing.T) {
		assert.NoError(t, ValidateResolvedHostSafe(context.Background(), "https:///hook"))
	})

	t.Run("literal IP short-circuits without a lookup", func(t *testing.T) {
		// Even a private literal passes here: validateWebhookURL owns literal IPs.
		assert.NoError(t, ValidateResolvedHostSafe(context.Background(), "https://10.0.0.1/hook"))
	})

	t.Run("resolution failure does not block registration", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		assert.NoError(t, ValidateResolvedHostSafe(ctx, "https://hooks.example.com/hook"))
	})

	t.Run("host resolving to loopback is rejected", func(t *testing.T) {
		err := ValidateResolvedHostSafe(context.Background(), "https://localhost/hook")
		require.Error(t, err)
		assert.Equal(t, "webhook URL resolves to a disallowed address", err.Error())
	})
}
