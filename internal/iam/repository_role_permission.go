package iam

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type RolePermissionRepository interface {
	BaseRepositoryMethods[RolePermission]
	WithTx(tx *gorm.DB) RolePermissionRepository
	Assign(ctx context.Context, rolePermission *RolePermission) (*RolePermission, error)
	FindByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) (*RolePermission, error)
	FindAllByRoleID(ctx context.Context, roleID int64) ([]RolePermission, error)
	FindAllByPermissionID(ctx context.Context, permissionID int64) ([]RolePermission, error)
	RemoveByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) error
	SetDefaultStatusByUUID(ctx context.Context, rolePermissionUUID uuid.UUID, isDefault bool) error
}

type rolePermissionRepository struct {
	*BaseRepository[RolePermission]
}

func NewRolePermissionRepository(db *gorm.DB) RolePermissionRepository {
	return &rolePermissionRepository{
		BaseRepository: database.NewBaseRepository[RolePermission](db, "role_permission_uuid", "role_permission_id"),
	}
}

func (r *rolePermissionRepository) WithTx(tx *gorm.DB) RolePermissionRepository {
	return &rolePermissionRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// Assign a role-permission pair and return the created record
func (r *rolePermissionRepository) Assign(ctx context.Context, rolePermission *RolePermission) (*RolePermission, error) {
	return r.Create(ctx, rolePermission)
}

func (r *rolePermissionRepository) FindByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) (*RolePermission, error) {
	var rp RolePermission
	err := r.DB().WithContext(ctx).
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
	err := r.DB().WithContext(ctx).Where("role_id = ?", roleID).Find(&rps).Error
	return rps, err
}

func (r *rolePermissionRepository) FindAllByPermissionID(ctx context.Context, permissionID int64) ([]RolePermission, error) {
	var rps []RolePermission
	err := r.DB().WithContext(ctx).Where("permission_id = ?", permissionID).Find(&rps).Error
	return rps, err
}

func (r *rolePermissionRepository) RemoveByRoleAndPermission(ctx context.Context, roleID int64, permissionID int64) error {
	return r.DB().WithContext(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		Unscoped().Delete(&RolePermission{}).Error
}

func (r *rolePermissionRepository) SetDefaultStatusByUUID(ctx context.Context, rolePermissionUUID uuid.UUID, isDefault bool) error {
	return r.DB().WithContext(ctx).Model(&RolePermission{}).
		Where("role_permission_uuid = ?", rolePermissionUUID).
		Update("is_default", isDefault).Error
}
