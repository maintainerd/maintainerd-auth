package event

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// EventRouteRepository defines persistence operations for event_routes.
type EventRouteRepository interface {
	BaseRepositoryMethods[EventRoute]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*EventRoute, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*EventRoute, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByTenantID(ctx context.Context, tenantID int64) ([]EventRoute, error)
	FindEnabledByTenantID(ctx context.Context, tenantID int64) ([]EventRoute, error)
	FindByTenantIDAndEventTypeID(ctx context.Context, tenantID, eventTypeID int64) (*EventRoute, error)
	WithTx(tx *gorm.DB) EventRouteRepository
}

type eventRouteRepository struct {
	*BaseRepository[EventRoute]
}

func NewEventRouteRepository(db *gorm.DB) EventRouteRepository {
	return &eventRouteRepository{
		BaseRepository: database.NewBaseRepository[EventRoute](db, "event_route_uuid", "event_route_id"),
	}
}

func (r *eventRouteRepository) WithTx(tx *gorm.DB) EventRouteRepository {
	return &eventRouteRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *eventRouteRepository) FindByTenantID(ctx context.Context, tenantID int64) ([]EventRoute, error) {
	var routes []EventRoute
	err := r.DB().WithContext(ctx).Scopes(database.TenantScope(tenantID)).Order("created_at ASC").Find(&routes).Error
	return routes, err
}

func (r *eventRouteRepository) FindEnabledByTenantID(ctx context.Context, tenantID int64) ([]EventRoute, error) {
	var routes []EventRoute
	err := r.DB().WithContext(ctx).Where("enabled = ?", true).Scopes(database.TenantScope(tenantID)).Find(&routes).Error
	return routes, err
}

func (r *eventRouteRepository) FindByTenantIDAndEventTypeID(ctx context.Context, tenantID, eventTypeID int64) (*EventRoute, error) {
	var route EventRoute
	err := r.DB().WithContext(ctx).Where("event_type_id = ?", eventTypeID).Scopes(database.TenantScope(tenantID)).First(&route).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &route, nil
}
