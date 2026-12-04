package webhook

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeliveryHistoryService_ListByEndpoint(t *testing.T) {
	endpointUUID := uuid.New()

	t.Run("endpoint in another tenant is not found", func(t *testing.T) {
		endpoints := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return nil, nil }}
		svc := NewDeliveryHistoryService(&mockDeliveryHistoryRepo{}, endpoints)
		_, err := svc.ListByEndpoint(context.Background(), 1, endpointUUID, 10)
		assert.ErrorIs(t, err, errEndpointNotFound)
	})

	t.Run("endpoint lookup error is not found", func(t *testing.T) {
		endpoints := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return nil, errors.New("db") }}
		svc := NewDeliveryHistoryService(&mockDeliveryHistoryRepo{}, endpoints)
		_, err := svc.ListByEndpoint(context.Background(), 1, endpointUUID, 10)
		assert.ErrorIs(t, err, errEndpointNotFound)
	})

	t.Run("lists the tenant's endpoint deliveries", func(t *testing.T) {
		endpoints := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(u uuid.UUID, tenantID int64) (*WebhookEndpoint, error) {
			assert.Equal(t, endpointUUID, u)
			assert.Equal(t, int64(7), tenantID)
			return &WebhookEndpoint{WebhookEndpointID: 42}, nil
		}}
		history := &mockDeliveryHistoryRepo{findByEndpointIDFn: func(endpointID int64, limit int) ([]DeliveryHistory, error) {
			assert.Equal(t, int64(42), endpointID)
			assert.Equal(t, 10, limit)
			return []DeliveryHistory{{EventType: "user.created"}}, nil
		}}
		rows, err := NewDeliveryHistoryService(history, endpoints).ListByEndpoint(context.Background(), 7, endpointUUID, 10)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, "user.created", rows[0].EventType)
	})
}
