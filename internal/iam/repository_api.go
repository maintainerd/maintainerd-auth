package iam

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type APIRepositoryGetFilter struct {
	TenantID    int64
	Name        *string
	DisplayName *string
	Identifier  *string
	ServiceID   *int64
	Status      []string
	IsSystem    *bool
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type APIRepository interface {
	BaseRepositoryMethods[API]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*API, error)
	WithTx(tx *gorm.DB) APIRepository
	UpdateByID(ctx context.Context, id any, updatedData any) (*API, error)
	FindByUUIDAndTenantID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*API, error)
	FindByName(ctx context.Context, apiName string, tenantID int64) (*API, error)
	// FindByIdentifier is global: identifiers are unique across tenants (MTN-002).
	FindByIdentifier(ctx context.Context, identifier string) (*API, error)
	FindPaginated(ctx context.Context, filter APIRepositoryGetFilter) (*PaginationResult[API], error)
	SetStatusByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64, status string) error
	CountByServiceID(ctx context.Context, serviceID int64, tenantID int64) (int64, error)
	CountByServiceIDs(ctx context.Context, serviceIDs []int64, tenantID int64) (map[int64]int64, error)
	DeleteByUUIDAndTenantID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) error
	// CountPermissionNameCollisions counts the API's permissions whose name an
	// API of serviceID already defines: moving the API there would make the
	// name ambiguous inside that service (IAM-003).
	CountPermissionNameCollisions(ctx context.Context, apiID int64, serviceID int64) (int64, error)
}

type apiRepository struct {
	*BaseRepository[API]
}

func (r *apiRepository) CountPermissionNameCollisions(ctx context.Context, apiID int64, serviceID int64) (int64, error) {
	var n int64
	err := r.DB().WithContext(ctx).Table("permissions AS p").
		Joins("JOIN permissions q ON q.name = p.name AND q.tenant_id = p.tenant_id AND q.api_id <> p.api_id AND q.deleted_at IS NULL").
		Joins("JOIN apis a ON a.api_id = q.api_id AND a.deleted_at IS NULL").
		Where("p.api_id = ? AND p.deleted_at IS NULL AND a.service_id = ?", apiID, serviceID).
		Count(&n).Error
	return n, err
}

func NewAPIRepository(db *gorm.DB) APIRepository {
	return &apiRepository{
		BaseRepository: database.NewBaseRepository[API](db, "api_uuid", "api_id"),
	}
}

// apiSortColumns is this table's own sort allowlist. The global set in
// platform/database is a union across every table, so ordering by a column
// `apis` does not have reaches Postgres as an undefined column (42703) and
// surfaces as a 500 rather than a 400.
var apiSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "display_name": {},
	"identifier": {}, "status": {}, "is_system": {}, "tenant_id": {}, "service_id": {},
}

func (r *apiRepository) WithTx(tx *gorm.DB) APIRepository {
	return &apiRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *apiRepository) FindByUUIDAndTenantID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*API, error) {
	var api API
	err := r.DB().WithContext(ctx).
		Preload("Service").
		Where("api_uuid = ?", apiUUID).Scopes(database.TenantScope(tenantID)).
		First(&api).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &api, nil
}

func (r *apiRepository) FindByName(ctx context.Context, apiName string, tenantID int64) (*API, error) {
	var api API
	err := r.DB().WithContext(ctx).
		Preload("Service").
		Where("name = ?", apiName).Scopes(database.TenantScope(tenantID)).
		First(&api).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &api, err
}

func (r *apiRepository) FindByIdentifier(ctx context.Context, identifier string) (*API, error) {
	var api API
	err := r.DB().WithContext(ctx).
		Where("identifier = ?", identifier).
		First(&api).Error
	if err != nil {
		// Not-found is a normal "does not exist yet" answer for the get-or-create
		// setup flows — return (nil, nil) like the sibling finders, not an error.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &api, nil
}

func (r *apiRepository) FindPaginated(ctx context.Context, filter APIRepositoryGetFilter) (*PaginationResult[API], error) {
	query := r.DB().WithContext(ctx).Model(&API{})

	// Filter by tenant_id
	query = query.Scopes(database.TenantScope(filter.TenantID))

	// Filters with LIKE
	query = database.ApplyILike(query, "name", filter.Name)
	query = database.ApplyILike(query, "display_name", filter.DisplayName)

	if filter.Identifier != nil {
		query = query.Where("identifier = ?", *filter.Identifier)
	}
	if filter.ServiceID != nil {
		query = query.Where("service_id = ?", *filter.ServiceID)
	}
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}

	// Sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrderIn(apiSortColumns, filter.SortBy, filter.SortOrder, "created_at DESC")).Preload("Service")

	return database.PaginateQuery[API](query, filter.Page, filter.Limit)
}

func (r *apiRepository) SetStatusByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64, status string) error {
	return r.DB().WithContext(ctx).Model(&API{}).
		Where("api_uuid = ?", apiUUID).Scopes(database.TenantScope(tenantID)).
		Update("status", status).Error
}

func (r *apiRepository) CountByServiceID(ctx context.Context, serviceID int64, tenantID int64) (int64, error) {
	var count int64
	err := r.DB().WithContext(ctx).Model(&API{}).
		Where("service_id = ?", serviceID).Scopes(database.TenantScope(tenantID)).
		Count(&count).Error
	return count, err
}

// CountByServiceIDs counts a page of services' APIs in one grouped query.
func (r *apiRepository) CountByServiceIDs(ctx context.Context, serviceIDs []int64, tenantID int64) (map[int64]int64, error) {
	return countGrouped(r.DB().WithContext(ctx).Model(&API{}).Where("service_id IN ?", serviceIDs).Scopes(database.TenantScope(tenantID)))
}

func (r *apiRepository) DeleteByUUIDAndTenantID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) error {
	return r.DB().WithContext(ctx).Where("api_uuid = ?", apiUUID).Scopes(database.TenantScope(tenantID)).Delete(&API{}).Error
}
