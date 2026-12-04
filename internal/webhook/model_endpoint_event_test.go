package webhook

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWebhookEndpointEvent_TableName(t *testing.T) {
	m := WebhookEndpointEvent{}
	assert.Equal(t, "webhook_endpoint_events", m.TableName())
}

func TestWebhookEndpointEvent_BeforeCreate(t *testing.T) {
	m := &WebhookEndpointEvent{
		WebhookEndpointID: 1,
		EventTypeID:       10,
	}
	err := m.BeforeCreate(nil)
	assert.NoError(t, err)
}
