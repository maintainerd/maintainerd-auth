package iam

import (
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
	FindByUUID(uuid any, preloads ...string) (*API, error)
	WithTx(tx *gorm.DB) APIRepository
	FindByUUIDAndTenantID(apiUUID uuid.UUID, tenantID int64) (*API, error)
	FindByName(apiName string, tenantID int64) (*API, error)
	FindByIdentifier(identifier string, tenantID int64) (*API, error)
	FindPaginated(filter APIRepositoryGetFilter) (*PaginationResult[API], error)
	SetStatusByUUID(apiUUID uuid.UUID, tenantID int64, status string) error
	CountByServiceID(serviceID int64, tenantID int64) (int64, error)
	CountByServiceIDs(serviceIDs []int64, tenantID int64) (map[int64]int64, error)
	DeleteByUUIDAndTenantID(apiUUID uuid.UUID, tenantID int64) error
}

type apiRepository struct {
	*BaseRepository[API]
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

func (r *apiRepository) FindByUUIDAndTenantID(apiUUID uuid.UUID, tenantID int64) (*API, error) {
	var api API
	err := r.DB().
		Preload("Service").
		Where("api_uuid = ? AND tenant_id = ?", apiUUID, tenantID).
		First(&api).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &api, nil
}

func (r *apiRepository) FindByName(apiName string, tenantID int64) (*API, error) {
	var api API
	err := r.DB().
		Preload("Service").
		Where("name = ? AND tenant_id = ?", apiName, tenantID).
		First(&api).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &api, err
}

func (r *apiRepository) FindByIdentifier(identifier string, tenantID int64) (*API, error) {
	var api API
	err := r.DB().
		Where("identifier = ? AND tenant_id = ?", identifier, tenantID).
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

func (r *apiRepository) FindPaginated(filter APIRepositoryGetFilter) (*PaginationResult[API], error) {
	query := r.DB().Model(&API{})

	// Filter by tenant_id
	query = query.Where("tenant_id = ?", filter.TenantID)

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

func (r *apiRepository) SetStatusByUUID(apiUUID uuid.UUID, tenantID int64, status string) error {
	return r.DB().Model(&API{}).
		Where("api_uuid = ? AND tenant_id = ?", apiUUID, tenantID).
		Update("status", status).Error
}

func (r *apiRepository) CountByServiceID(serviceID int64, tenantID int64) (int64, error) {
	var count int64
	err := r.DB().Model(&API{}).
		Where("service_id = ? AND tenant_id = ?", serviceID, tenantID).
		Count(&count).Error
	return count, err
}

// CountByServiceIDs counts a page of services' APIs in one grouped query.
func (r *apiRepository) CountByServiceIDs(serviceIDs []int64, tenantID int64) (map[int64]int64, error) {
	return countGrouped(r.DB().Model(&API{}).Where("service_id IN ? AND tenant_id = ?", serviceIDs, tenantID))
}

func (r *apiRepository) DeleteByUUIDAndTenantID(apiUUID uuid.UUID, tenantID int64) error {
	return r.DB().Where("api_uuid = ? AND tenant_id = ?", apiUUID, tenantID).Delete(&API{}).Error
}
