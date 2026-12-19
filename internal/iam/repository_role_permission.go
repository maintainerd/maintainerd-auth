package iam

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type RolePermissionRepository interface {
	BaseRepositoryMethods[RolePermission]
	Assign(ctx context.Context, rolePermission *RolePermission) (*RolePermission, error)
	FindByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) (*RolePermission, error)
	FindAllByRoleID(ctx context.Context, roleID int64) ([]RolePermission, error)
	FindAllByPermissionID(ctx context.Context, permissionID int64) ([]RolePermission, error)
	RemoveByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) error
	SetDefaultStatusByUUID(ctx context.Context, rolePermissionUUID uuid.UUID, isDefault bool) error
	// FindPermissionNamesByRoleID lists the names of the role's live permissions.
	FindPermissionNamesByRoleID(ctx context.Context, roleID int64) ([]string, error)
	// FindPermissionRefsByRoleID lists the role's live permissions, active or not.
	FindPermissionRefsByRoleID(ctx context.Context, roleID int64) ([]shared.PermissionRef, error)
}

type rolePermissionRepository struct {
	*BaseRepository[RolePermission]
}

func NewRolePermissionRepository(db *gorm.DB) RolePermissionRepository {
	return &rolePermissionRepository{
		BaseRepository: database.NewBaseRepository[RolePermission](db, "role_permission_uuid", "role_permission_id"),
	}
}

// Assign a role-permission pair and return the created record
func (r *rolePermissionRepository) Assign(ctx context.Context, rolePermission *RolePermission) (*RolePermission, error) {
	return r.Create(ctx, rolePermission)
}

func (r *rolePermissionRepository) FindByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) (*RolePermission, error) {
	var rp RolePermission
	err := r.Conn(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		First(&rp).Error

	// If no record is found, return nil record and nil error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		// For all other errors, return nil record and the actual error
		return nil, err
	}

	return &rp, nil
}

func (r *rolePermissionRepository) FindAllByRoleID(ctx context.Context, roleID int64) ([]RolePermission, error) {
	var rps []RolePermission
	err := r.Conn(ctx).Where("role_id = ?", roleID).Find(&rps).Error
	return rps, err
}

func (r *rolePermissionRepository) FindAllByPermissionID(ctx context.Context, permissionID int64) ([]RolePermission, error) {
	var rps []RolePermission
	err := r.Conn(ctx).Where("permission_id = ?", permissionID).Find(&rps).Error
	return rps, err
}

func (r *rolePermissionRepository) RemoveByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) error {
	return r.Conn(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		Unscoped().Delete(&RolePermission{}).Error
}

func (r *rolePermissionRepository) SetDefaultStatusByUUID(ctx context.Context, rolePermissionUUID uuid.UUID, isDefault bool) error {
	return r.Conn(ctx).Model(&RolePermission{}).
		Where("role_permission_uuid = ?", rolePermissionUUID).
		Update("is_default", isDefault).Error
}

func (r *rolePermissionRepository) FindPermissionNamesByRoleID(ctx context.Context, roleID int64) ([]string, error) {
	var names []string
	err := r.Conn(ctx).Model(&RolePermission{}).
		Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id").
		Where("role_permissions.role_id = ? AND permissions.deleted_at IS NULL", roleID).
		Pluck("permissions.name", &names).Error
	return names, err
}

// FindPermissionRefsByRoleID deliberately does NOT filter on
// permissions.status: a parked permission is still attached, and reactivating
// it is a flip on another endpoint, so the client-grant guard must count it
// (fail closed). Only a soft-deleted permission is gone.
func (r *rolePermissionRepository) FindPermissionRefsByRoleID(ctx context.Context, roleID int64) ([]shared.PermissionRef, error) {
	var refs []shared.PermissionRef
	err := r.Conn(ctx).Model(&RolePermission{}).
		Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id").
		Where("role_permissions.role_id = ?", roleID).
		Where("permissions.deleted_at IS NULL").
		Distinct("permissions.permission_id AS id", "permissions.name AS name").
		Scan(&refs).Error
	return refs, err
}
