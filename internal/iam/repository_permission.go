package iam

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type PermissionRepositoryGetFilter struct {
	TenantID    int64
	Name        *string
	Description *string
	APIID       *int64
	RoleID      *int64
	Status      *string
	IsSystem    *bool
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type PermissionRepository interface {
	BaseRepositoryMethods[Permission]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Permission, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]Permission, error)
	WithTx(tx *gorm.DB) PermissionRepository
	UpdateByID(ctx context.Context, id any, updatedData any) (*Permission, error)
	FindByUUIDAndTenantID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*Permission, error)
	FindByUUIDsAndTenantID(ctx context.Context, uuids []string, tenantID int64) ([]Permission, error)
	FindByName(ctx context.Context, name string, tenantID int64) (*Permission, error)
	FindByNameAndServiceID(ctx context.Context, name string, tenantID int64, serviceID int64) (*Permission, error)
	FindPaginated(ctx context.Context, filter PermissionRepositoryGetFilter) (*PaginationResult[Permission], error)
	DeleteByUUIDAndTenantID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) error
}

type permissionRepository struct {
	*BaseRepository[Permission]
}

func NewPermissionRepository(db *gorm.DB) PermissionRepository {
	return &permissionRepository{
		BaseRepository: database.NewBaseRepository[Permission](db, "permission_uuid", "permission_id"),
	}
}

// permissionSortColumns is this table's own sort allowlist. The global set in
// platform/database is a union across every table, so ordering by a column
// `permissions` does not have reaches Postgres as an undefined column (42703) and
// surfaces as a 500 rather than a 400.
var permissionSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "status": {},
	"is_system": {}, "tenant_id": {}, "api_id": {},
}

func (r *permissionRepository) WithTx(tx *gorm.DB) PermissionRepository {
	return &permissionRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *permissionRepository) FindByUUIDAndTenantID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*Permission, error) {
	var permission Permission
	err := r.DB().WithContext(ctx).
		Preload("API").
		Where("permission_uuid = ?", permissionUUID).Scopes(database.TenantScope(tenantID)).
		First(&permission).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &permission, nil
}

func (r *permissionRepository) FindByUUIDsAndTenantID(ctx context.Context, uuids []string, tenantID int64) ([]Permission, error) {
	var permissions []Permission
	err := r.DB().WithContext(ctx).
		Where("permission_uuid IN ?", uuids).Scopes(database.TenantScope(tenantID)).
		Find(&permissions).Error
	return permissions, err
}

// FindByName resolves a tenant-wide permission name. Names are unique per
// service only (IAM-003), so a name two services define is refused as
// ambiguous rather than resolved to whichever row sorts first.
func (r *permissionRepository) FindByName(ctx context.Context, name string, tenantID int64) (*Permission, error) {
	var permissions []Permission
	if err := r.DB().WithContext(ctx).Where("name = ?", name).Scopes(database.TenantScope(tenantID)).Order("permission_id").Limit(2).Find(&permissions).Error; err != nil {
		return nil, err
	}
	switch len(permissions) {
	case 0:
		return nil, nil
	case 1:
		return &permissions[0], nil
	default:
		return nil, apperror.NewConflict("permission name " + strconv.Quote(name) + " is defined by more than one service")
	}
}

func (r *permissionRepository) FindByNameAndServiceID(ctx context.Context, name string, tenantID int64, serviceID int64) (*Permission, error) {
	var permission Permission
	err := r.DB().WithContext(ctx).
		Joins("JOIN apis ON apis.api_id = permissions.api_id AND apis.deleted_at IS NULL").
		Where("permissions.name = ? AND apis.service_id = ?", name, serviceID).Scopes(database.TenantScopeOn("permissions", tenantID)).
		Preload("API").
		First(&permission).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &permission, nil
}

func (r *permissionRepository) FindPaginated(ctx context.Context, filter PermissionRepositoryGetFilter) (*PaginationResult[Permission], error) {
	query := r.DB().WithContext(ctx).Model(&Permission{}).Scopes(database.TenantScope(filter.TenantID))

	// Filters with LIKE
	query = database.ApplyILike(query, "name", filter.Name)
	query = database.ApplyILike(query, "description", filter.Description)

	// Filters with exact match
	if filter.APIID != nil {
		query = query.Where("api_id = ?", *filter.APIID)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}

	// Joined table filter
	if filter.RoleID != nil {
		query = query.Joins(
			"JOIN role_permissions rp ON rp.permission_id = permissions.permission_id",
		).Where("rp.role_id = ?", *filter.RoleID)
	}

	// Sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrderIn(permissionSortColumns, filter.SortBy, filter.SortOrder, "created_at DESC")).Preload("API")

	return database.PaginateQuery[Permission](query, filter.Page, filter.Limit)
}

func (r *permissionRepository) DeleteByUUIDAndTenantID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) error {
	result := r.DB().WithContext(ctx).Where("permission_uuid = ?", permissionUUID).Scopes(database.TenantScope(tenantID)).Delete(&Permission{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
