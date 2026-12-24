package webhook

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReplayRequestEndpointScope(t *testing.T) {
	id := uuid.New()

	t.Run("one endpoint", func(t *testing.T) {
		got, msg := replayRequestDTO{WebhookEndpointID: id.String()}.endpointScope()
		require.Empty(t, msg)
		assert.Equal(t, id, got)
	})
	t.Run("all endpoints asked for explicitly", func(t *testing.T) {
		got, msg := replayRequestDTO{AllEndpoints: true}.endpointScope()
		require.Empty(t, msg)
		assert.Equal(t, uuid.Nil, got)
	})
	t.Run("neither is refused", func(t *testing.T) {
		_, msg := replayRequestDTO{}.endpointScope()
		assert.Contains(t, msg, "webhook_endpoint_id is required")
	})
	t.Run("both is refused", func(t *testing.T) {
		_, msg := replayRequestDTO{WebhookEndpointID: id.String(), AllEndpoints: true}.endpointScope()
		assert.Contains(t, msg, "mutually exclusive")
	})
	t.Run("a malformed id is refused", func(t *testing.T) {
		_, msg := replayRequestDTO{WebhookEndpointID: "nope"}.endpointScope()
		assert.Equal(t, "Invalid webhook_endpoint_id UUID", msg)
	})
}
