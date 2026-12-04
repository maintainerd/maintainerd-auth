package event

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// EventTypeRepository defines persistence operations for event_types.
type EventTypeRepository interface {
	BaseRepositoryMethods[EventType]
	FindAll(ctx context.Context, preloads ...string) ([]EventType, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*EventType, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*EventType, error)
	FindAllActive(ctx context.Context) ([]EventType, error)
	// FindActiveByTenantID scopes the active list to a tenant. Event types are
	// tenant-scoped, so listing all active ones would leak other tenants' keys.
	FindActiveByTenantID(ctx context.Context, tenantID int64) ([]EventType, error)
	FindByKey(ctx context.Context, key string) (*EventType, error)
	// FindByKeyAndTenantID scopes the lookup to a tenant. Event types are
	// tenant-scoped, so the same key exists in every tenant — use this whenever
	// a tenant is known to avoid resolving another tenant's event type.
	FindByKeyAndTenantID(ctx context.Context, key string, tenantID int64) (*EventType, error)
	FindByKeys(ctx context.Context, keys []string) ([]EventType, error)
	FindByCategory(ctx context.Context, category string) ([]EventType, error)
	WithTx(tx *gorm.DB) EventTypeRepository
}

type eventTypeRepository struct {
	*BaseRepository[EventType]
}

func NewEventTypeRepository(db *gorm.DB) EventTypeRepository {
	return &eventTypeRepository{
		BaseRepository: database.NewBaseRepository[EventType](db, "event_type_uuid", "event_type_id"),
	}
}

func (r *eventTypeRepository) WithTx(tx *gorm.DB) EventTypeRepository {
	return &eventTypeRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *eventTypeRepository) FindAllActive(ctx context.Context) ([]EventType, error) {
	var types []EventType
	err := r.DB().WithContext(ctx).Where("is_active = ?", true).Order("key ASC").Find(&types).Error
	return types, err
}

func (r *eventTypeRepository) FindActiveByTenantID(ctx context.Context, tenantID int64) ([]EventType, error) {
	var types []EventType
	err := r.DB().WithContext(ctx).Where("is_active = ?", true).Scopes(database.TenantScope(tenantID)).Order("key ASC").Find(&types).Error
	return types, err
}

func (r *eventTypeRepository) FindByKey(ctx context.Context, key string) (*EventType, error) {
	var et EventType
	err := r.DB().WithContext(ctx).Where("key = ?", key).First(&et).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &et, nil
}

func (r *eventTypeRepository) FindByKeyAndTenantID(ctx context.Context, key string, tenantID int64) (*EventType, error) {
	var et EventType
	err := r.DB().WithContext(ctx).Where("key = ?", key).Scopes(database.TenantScope(tenantID)).First(&et).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &et, nil
}

func (r *eventTypeRepository) FindByKeys(ctx context.Context, keys []string) ([]EventType, error) {
	var types []EventType
	err := r.DB().WithContext(ctx).Where("key IN ?", keys).Find(&types).Error
	return types, err
}

func (r *eventTypeRepository) FindByCategory(ctx context.Context, category string) ([]EventType, error) {
	var types []EventType
	err := r.DB().WithContext(ctx).Where("category = ? AND is_active = ?", category, true).Order("key ASC").Find(&types).Error
	return types, err
}
