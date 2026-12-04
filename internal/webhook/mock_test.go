package webhook

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type mockBaseRepo[T any] struct{}

func (m *mockBaseRepo[T]) Create(_ context.Context, e *T) (*T, error)         { return e, nil }
func (m *mockBaseRepo[T]) CreateOrUpdate(_ context.Context, e *T) (*T, error) { return e, nil }
func (m *mockBaseRepo[T]) FindAll(_ context.Context, preloads ...string) ([]T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByUUID(_ context.Context, id any, p ...string) (*T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByUUIDs(_ context.Context, ids []string, p ...string) ([]T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) FindByID(_ context.Context, id any, p ...string) (*T, error) {
	return nil, nil
}
func (m *mockBaseRepo[T]) UpdateByUUID(_ context.Context, id, data any) (*T, error) { return nil, nil }
func (m *mockBaseRepo[T]) UpdateByID(_ context.Context, id, data any) (*T, error)   { return nil, nil }
func (m *mockBaseRepo[T]) DeleteByUUID(_ context.Context, id any) error             { return nil }
func (m *mockBaseRepo[T]) DeleteByID(_ context.Context, id any) error               { return nil }
func (m *mockBaseRepo[T]) Paginate(_ context.Context, c map[string]any, page, limit int, p ...string) (*PaginationResult[T], error) {
	return nil, nil
}

type mockWebhookEndpointRepo struct {
	mockBaseRepo[WebhookEndpoint]
	findByTenantIDFn       func(int64) ([]WebhookEndpoint, error)
	findActiveByTenantIDFn func(int64) ([]WebhookEndpoint, error)
	findByUUIDAndTenantFn  func(uuid.UUID, int64) (*WebhookEndpoint, error)
	findPaginatedFn        func(WebhookEndpointRepositoryGetFilter) (*PaginationResult[WebhookEndpoint], error)
	createFn               func(*WebhookEndpoint) (*WebhookEndpoint, error)
	updateByUUIDFn         func(any, any) (*WebhookEndpoint, error)
	deleteByUUIDFn         func(any) error
	updateLastTriggeredFn  func(int64, time.Time) error
	countByTenantIDFn      func(int64) (int64, error)
	incrementFailuresFn    func(int64) (int, error)
	resetFailuresFn        func(int64) error
	quarantineFn           func(int64) error
	withTxFn               func(*gorm.DB) WebhookEndpointRepository
}

func (m *mockWebhookEndpointRepo) WithTx(tx *gorm.DB) WebhookEndpointRepository {
	if m.withTxFn != nil {
		return m.withTxFn(tx)
	}
	return m
}

func (m *mockWebhookEndpointRepo) FindByTenantID(_ context.Context, tenantID int64) ([]WebhookEndpoint, error) {
	if m.findByTenantIDFn != nil {
		return m.findByTenantIDFn(tenantID)
	}
	return nil, nil
}

func (m *mockWebhookEndpointRepo) FindActiveByTenantID(_ context.Context, tenantID int64) ([]WebhookEndpoint, error) {
	if m.findActiveByTenantIDFn != nil {
		return m.findActiveByTenantIDFn(tenantID)
	}
	return nil, nil
}

func (m *mockWebhookEndpointRepo) FindByUUIDAndTenantID(_ context.Context, webhookEndpointUUID uuid.UUID, tenantID int64) (*WebhookEndpoint, error) {
	if m.findByUUIDAndTenantFn != nil {
		return m.findByUUIDAndTenantFn(webhookEndpointUUID, tenantID)
	}
	return nil, nil
}

func (m *mockWebhookEndpointRepo) FindPaginated(_ context.Context, filter WebhookEndpointRepositoryGetFilter) (*PaginationResult[WebhookEndpoint], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(filter)
	}
	return &PaginationResult[WebhookEndpoint]{}, nil
}

func (m *mockWebhookEndpointRepo) Create(_ context.Context, e *WebhookEndpoint) (*WebhookEndpoint, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}

func (m *mockWebhookEndpointRepo) UpdateByUUID(_ context.Context, id, data any) (*WebhookEndpoint, error) {
	if m.updateByUUIDFn != nil {
		return m.updateByUUIDFn(id, data)
	}
	if endpoint, ok := data.(*WebhookEndpoint); ok {
		return endpoint, nil
	}
	return nil, nil
}

func (m *mockWebhookEndpointRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}

func (m *mockWebhookEndpointRepo) UpdateLastTriggeredAt(_ context.Context, webhookEndpointID int64, t time.Time) error {
	if m.updateLastTriggeredFn != nil {
		return m.updateLastTriggeredFn(webhookEndpointID, t)
	}
	return nil
}

func (m *mockWebhookEndpointRepo) CountByTenantID(_ context.Context, tenantID int64) (int64, error) {
	if m.countByTenantIDFn != nil {
		return m.countByTenantIDFn(tenantID)
	}
	return 0, nil
}

func (m *mockWebhookEndpointRepo) IncrementConsecutiveFailures(_ context.Context, webhookEndpointID int64) (int, error) {
	if m.incrementFailuresFn != nil {
		return m.incrementFailuresFn(webhookEndpointID)
	}
	return 0, nil
}

func (m *mockWebhookEndpointRepo) ResetConsecutiveFailures(_ context.Context, webhookEndpointID int64) error {
	if m.resetFailuresFn != nil {
		return m.resetFailuresFn(webhookEndpointID)
	}
	return nil
}

func (m *mockWebhookEndpointRepo) Quarantine(_ context.Context, webhookEndpointID int64) error {
	if m.quarantineFn != nil {
		return m.quarantineFn(webhookEndpointID)
	}
	return nil
}

// mockWebhookEndpointEventRepo is a test mock for WebhookEndpointEventRepository.
type mockWebhookEndpointEventRepo struct {
	mockBaseRepo[WebhookEndpointEvent]
	findByEndpointIDFn       func(int64) ([]WebhookEndpointEvent, error)
	existsByEndpointAndKeyFn func(int64, string) (bool, error)
	findByEndpointAndEvtFn   func(int64, int64) (*WebhookEndpointEvent, error)
	deleteByIdAndEvtFn       func(int64, int64) error
	deleteByEndpointIDFn     func(int64) error
	bulkCreateFn             func([]WebhookEndpointEvent) error
	createFn                 func(*WebhookEndpointEvent) (*WebhookEndpointEvent, error)
	withTxFn                 func(*gorm.DB) WebhookEndpointEventRepository
}

func (m *mockWebhookEndpointEventRepo) WithTx(tx *gorm.DB) WebhookEndpointEventRepository {
	if m.withTxFn != nil {
		return m.withTxFn(tx)
	}
	return m
}

func (m *mockWebhookEndpointEventRepo) FindByEndpointID(_ context.Context, id int64) ([]WebhookEndpointEvent, error) {
	if m.findByEndpointIDFn != nil {
		return m.findByEndpointIDFn(id)
	}
	return nil, nil
}

func (m *mockWebhookEndpointEventRepo) ExistsByEndpointAndEventKey(_ context.Context, epID int64, eventTypeKey string) (bool, error) {
	if m.existsByEndpointAndKeyFn != nil {
		return m.existsByEndpointAndKeyFn(epID, eventTypeKey)
	}
	return false, nil
}

func (m *mockWebhookEndpointEventRepo) FindByEndpointIDAndEventTypeID(_ context.Context, epID, etID int64) (*WebhookEndpointEvent, error) {
	if m.findByEndpointAndEvtFn != nil {
		return m.findByEndpointAndEvtFn(epID, etID)
	}
	return nil, nil
}

func (m *mockWebhookEndpointEventRepo) DeleteByEndpointIDAndEventTypeID(_ context.Context, epID, etID int64) error {
	if m.deleteByIdAndEvtFn != nil {
		return m.deleteByIdAndEvtFn(epID, etID)
	}
	return nil
}

func (m *mockWebhookEndpointEventRepo) DeleteByEndpointID(_ context.Context, id int64) error {
	if m.deleteByEndpointIDFn != nil {
		return m.deleteByEndpointIDFn(id)
	}
	return nil
}

func (m *mockWebhookEndpointEventRepo) BulkCreate(_ context.Context, entries []WebhookEndpointEvent) error {
	if m.bulkCreateFn != nil {
		return m.bulkCreateFn(entries)
	}
	return nil
}

func (m *mockWebhookEndpointEventRepo) Create(_ context.Context, e *WebhookEndpointEvent) (*WebhookEndpointEvent, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}

// mockDeliveryHistoryRepo implements FindByEndpointID; any other method panics
// through the nil embedded interface.
type mockDeliveryHistoryRepo struct {
	DeliveryHistoryRepository
	findByEndpointIDFn func(endpointID int64, limit int) ([]DeliveryHistory, error)
}

func (m *mockDeliveryHistoryRepo) FindByEndpointID(_ context.Context, endpointID int64, limit int) ([]DeliveryHistory, error) {
	return m.findByEndpointIDFn(endpointID, limit)
}

type mockEventTypeRepo struct {
	findByUUIDFn func(uuid string) (*event.EventType, error)
}

func (m *mockEventTypeRepo) Create(_ context.Context, entity *event.EventType) (*event.EventType, error) {
	return entity, nil
}

func (m *mockEventTypeRepo) CreateOrUpdate(_ context.Context, entity *event.EventType) (*event.EventType, error) {
	return entity, nil
}

func (m *mockEventTypeRepo) FindAll(_ context.Context, preloads ...string) ([]event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindByUUID(_ context.Context, uuid any, preloads ...string) (*event.EventType, error) {
	if m.findByUUIDFn != nil {
		s, _ := uuid.(string)
		return m.findByUUIDFn(s)
	}
	return nil, nil
}

func (m *mockEventTypeRepo) FindByUUIDs(uuids []string, preloads ...string) ([]event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindByID(_ context.Context, id any, preloads ...string) (*event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) UpdateByUUID(uuid any, updatedData any) (*event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) UpdateByID(id any, updatedData any) (*event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) DeleteByUUID(uuid any) error { return nil }

func (m *mockEventTypeRepo) DeleteByID(id any) error { return nil }

func (m *mockEventTypeRepo) Paginate(conditions map[string]any, page int, limit int, preloads ...string) (*database.PaginationResult[event.EventType], error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindAllActive(_ context.Context) ([]event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindActiveByTenantID(context.Context, int64) ([]event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindByKey(_ context.Context, key string) (*event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindByKeyAndTenantID(_ context.Context, key string, tenantID int64) (*event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindByKeys(_ context.Context, keys []string) ([]event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) FindByCategory(_ context.Context, category string) ([]event.EventType, error) {
	return nil, nil
}

func (m *mockEventTypeRepo) WithTx(tx *gorm.DB) event.EventTypeRepository { return m }

func noopEventTypeRepo() *mockEventTypeRepo { return &mockEventTypeRepo{} }
