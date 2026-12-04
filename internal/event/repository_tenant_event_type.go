package event

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// TenantEventTypeRepository defines persistence operations for tenant_event_types.
type TenantEventTypeRepository interface {
	BaseRepositoryMethods[TenantEventType]
	UpdateByID(ctx context.Context, id any, updatedData any) (*TenantEventType, error)
	FindByTenantID(ctx context.Context, tenantID int64) ([]TenantEventType, error)
	FindByTenantIDAndEventTypeID(ctx context.Context, tenantID, eventTypeID int64) (*TenantEventType, error)
	FindDisabledByTenantID(ctx context.Context, tenantID int64) ([]TenantEventType, error)
	FindDisabledKeysByTenantID(ctx context.Context, tenantID int64) ([]string, error)
	WithTx(tx *gorm.DB) TenantEventTypeRepository
}

type tenantEventTypeRepository struct {
	*BaseRepository[TenantEventType]
}

func NewTenantEventTypeRepository(db *gorm.DB) TenantEventTypeRepository {
	return &tenantEventTypeRepository{
		BaseRepository: database.NewBaseRepository[TenantEventType](db, "tenant_event_type_uuid", "tenant_event_type_id"),
	}
}

func (r *tenantEventTypeRepository) WithTx(tx *gorm.DB) TenantEventTypeRepository {
	return &tenantEventTypeRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *tenantEventTypeRepository) FindByTenantID(ctx context.Context, tenantID int64) ([]TenantEventType, error) {
	var types []TenantEventType
	err := r.DB().WithContext(ctx).Scopes(database.TenantScope(tenantID)).Find(&types).Error
	return types, err
}

func (r *tenantEventTypeRepository) FindByTenantIDAndEventTypeID(ctx context.Context, tenantID, eventTypeID int64) (*TenantEventType, error) {
	var tet TenantEventType
	err := r.DB().WithContext(ctx).Where("event_type_id = ?", eventTypeID).Scopes(database.TenantScope(tenantID)).First(&tet).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &tet, nil
}

func (r *tenantEventTypeRepository) FindDisabledByTenantID(ctx context.Context, tenantID int64) ([]TenantEventType, error) {
	var types []TenantEventType
	err := r.DB().WithContext(ctx).Where("enabled = ?", false).Scopes(database.TenantScope(tenantID)).Find(&types).Error
	return types, err
}

func (r *tenantEventTypeRepository) FindDisabledKeysByTenantID(ctx context.Context, tenantID int64) ([]string, error) {
	var keys []string
	err := r.DB().WithContext(ctx).Table("tenant_event_types").
		Select("event_types.key").
		Joins("JOIN event_types ON event_types.event_type_id = tenant_event_types.event_type_id").
		Where("tenant_event_types.enabled = ?", false).Scopes(database.TenantScopeOn("tenant_event_types", tenantID)).
		Pluck("event_types.key", &keys).Error
	return keys, err
}
