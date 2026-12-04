package webhook

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// errEndpointNotFound means the endpoint does not exist in the caller's tenant.
var errEndpointNotFound = errors.New("webhook endpoint not found")

// DeliveryHistoryService reads an endpoint's delivery log, scoped to one tenant.
type DeliveryHistoryService interface {
	// ListByEndpoint returns errEndpointNotFound when the endpoint is not the
	// tenant's, so one tenant can never read another's deliveries.
	ListByEndpoint(ctx context.Context, tenantID int64, endpointUUID uuid.UUID, limit int) ([]DeliveryHistory, error)
}

type deliveryHistoryService struct {
	deliveryHistoryRepo DeliveryHistoryRepository
	webhookEndpointRepo WebhookEndpointRepository
}

// NewDeliveryHistoryService creates a DeliveryHistoryService.
func NewDeliveryHistoryService(deliveryHistoryRepo DeliveryHistoryRepository, webhookEndpointRepo WebhookEndpointRepository) DeliveryHistoryService {
	return &deliveryHistoryService{deliveryHistoryRepo: deliveryHistoryRepo, webhookEndpointRepo: webhookEndpointRepo}
}

func (s *deliveryHistoryService) ListByEndpoint(ctx context.Context, tenantID int64, endpointUUID uuid.UUID, limit int) ([]DeliveryHistory, error) {
	endpoint, err := s.webhookEndpointRepo.FindByUUIDAndTenantID(ctx, endpointUUID, tenantID)
	if err != nil || endpoint == nil {
		return nil, errEndpointNotFound
	}
	return s.deliveryHistoryRepo.FindByEndpointID(ctx, endpoint.WebhookEndpointID, limit)
}
