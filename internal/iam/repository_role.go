package iam

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type RoleRepositoryGetFilter struct {
	Search      *string
	Name        *string
	Description *string
	IsDefault   *bool
	IsSystem    *bool
	Status      []string
	TenantID    int64
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type RoleRepositoryGetPermissionsFilter struct {
	RoleUUID  uuid.UUID
	Status    *string
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type RoleRepository interface {
	BaseRepositoryMethods[Role]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Role, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]Role, error)
	FindAll(ctx context.Context, preloads ...string) ([]Role, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*Role, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*Role, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*Role, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[Role], error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Role, error)
	FindByUUIDAndTenantID(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (*Role, error)
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]Role, error)
	FindPaginated(ctx context.Context, filter RoleRepositoryGetFilter) (*PaginationResult[Role], error)
	GetPermissionsByRoleUUID(ctx context.Context, filter RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error)
	// SetStatusByUUID / SetDefaultStatusByUUID / SetSystemStatusByUUID are gone.
	// All three matched on role_uuid alone with no tenant predicate — cross-tenant
	// writers sitting in the interface waiting for a first caller — and none had
	// one. serviceRepository.SetStatusByUUID was scoped for the same reason; these
	// were removed instead because nothing goes through them (role status changes
	// run through roleService.SetStatusByUUID → CreateOrUpdate).
	FindRegisteredRoleForSetup(ctx context.Context, tenantID int64) (*Role, error)
	FindSuperAdminRoleForSetup(ctx context.Context, tenantID int64) (*Role, error)
	// CountByStatus counts the tenant's live roles; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// FindActiveNonSystemByIDs returns those of roleIDs that are tenantID's
	// live, active, non-system roles.
	FindActiveNonSystemByIDs(ctx context.Context, tenantID int64, roleIDs []int64) ([]Role, error)
}

type roleRepository struct {
	*BaseRepository[Role]
}

func NewRoleRepository(db *gorm.DB) RoleRepository {
	return &roleRepository{
		BaseRepository: database.NewBaseRepository[Role](db, "role_uuid", "role_id"),
	}
}

func (r *roleRepository) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Role, error) {
	var role Role
	err := r.Conn(ctx).
		Where("name = ?", name).Scopes(database.TenantScope(tenantID)).
		First(&role).Error

	// If no record is found, return nil record and nil error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		// For all other errors, return nil record and the actual error
		return nil, err
	}

	return &role, nil
}

func (r *roleRepository) FindByUUIDAndTenantID(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (*Role, error) {
	var role Role
	err := r.Conn(ctx).
		Where("role_uuid = ?", roleUUID).Scopes(database.TenantScope(tenantID)).
		First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *roleRepository) FindAllByTenantID(ctx context.Context, tenantID int64) ([]Role, error) {
	var roles []Role
	err := r.Conn(ctx).
		Scopes(database.TenantScope(tenantID)).
		Find(&roles).Error
	return roles, err
}

// roleSortColumns is this table's own sort allowlist. The global set in
// platform/database is a union across every table — it contains email, username
// and client_id, none of which exist on `roles` — so GET /roles?sort_by=email
// reached Postgres as an undefined column (42703) and surfaced as a 500 rather
// than a 400.
var roleSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "description": {},
	"status": {}, "is_default": {}, "is_system": {}, "tenant_id": {},
}

func (r *roleRepository) FindPaginated(ctx context.Context, filter RoleRepositoryGetFilter) (*PaginationResult[Role], error) {
	query := r.Conn(ctx).Model(&Role{})

	// Always filter
	query = query.Scopes(database.TenantScope(filter.TenantID))

	// Search across name and description with OR
	if filter.Search != nil && *filter.Search != "" {
		like := "%" + database.EscapeLike(strings.ToLower(*filter.Search)) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ?", like, like)
	} else {
		query = database.ApplyILike(query, "name", filter.Name)
		query = database.ApplyILike(query, "description", filter.Description)
	}

	// Filters with exact match
	if filter.IsDefault != nil {
		query = query.Where("is_default = ?", *filter.IsDefault)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}

	// Sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrderIn(roleSortColumns, filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[Role](query, filter.Page, filter.Limit)
}

func (r *roleRepository) FindRegisteredRoleForSetup(ctx context.Context, tenantID int64) (*Role, error) {
	var role Role
	err := r.Conn(ctx).Where("name = ? AND is_default = ? AND is_system = ?", shared.RoleRegistered, true, true).Scopes(database.TenantScope(tenantID)).First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *roleRepository) FindSuperAdminRoleForSetup(ctx context.Context, tenantID int64) (*Role, error) {
	var role Role
	err := r.Conn(ctx).Where("name = ? AND is_system = ?", shared.RoleSuperAdmin, true).Scopes(database.TenantScope(tenantID)).First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *roleRepository) GetPermissionsByRoleUUID(ctx context.Context, filter RoleRepositoryGetPermissionsFilter) (*PaginationResult[Permission], error) {
	// Single-query JOIN: no round trip to fetch role.RoleID first.
	query := r.Conn(ctx).Model(&Permission{}).
		Joins("JOIN role_permissions ON role_permissions.permission_id = permissions.permission_id").
		Joins("JOIN roles ON roles.role_id = role_permissions.role_id").
		Where("roles.role_uuid = ?", filter.RoleUUID)

	// Apply filters
	if filter.Status != nil {
		query = query.Where("permissions.status = ?", *filter.Status)
	}

	// Sorting — protected against SQL injection via allowlist. The rows are
	// permissions, so the allowlist is the permissions one, not roleSortColumns.
	query = query.Order(database.SanitizeOrderInPrefixed(permissionSortColumns, "permissions.", filter.SortBy, filter.SortOrder, "permissions.created_at DESC")).Preload("API")

	return database.PaginateQuery[Permission](query, filter.Page, filter.Limit)
}

func (r *roleRepository) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return database.CountByStatus(r.Conn(ctx).Model(&Role{}).Scopes(database.TenantScope(tenantID)), "status", status)
}

func (r *roleRepository) FindActiveNonSystemByIDs(ctx context.Context, tenantID int64, roleIDs []int64) ([]Role, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	var roles []Role
	err := r.Conn(ctx).
		Where("role_id IN ? AND is_system = FALSE AND status = ?", roleIDs, shared.StatusActive).
		Scopes(database.TenantScope(tenantID)).
		Find(&roles).Error
	return roles, err
}
