package client

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type ClientPermissionRepository interface {
	BaseRepositoryMethods[ClientPermission]
	WithTx(tx *gorm.DB) ClientPermissionRepository
	FindByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) (*ClientPermission, error)
	RemoveByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) error
	FindByClientAPIID(ctx context.Context, clientAPIID int64) ([]ClientPermission, error)
}

type clientPermissionRepository struct {
	*BaseRepository[ClientPermission]
}

func NewClientPermissionRepository(db *gorm.DB) ClientPermissionRepository {
	return &clientPermissionRepository{
		BaseRepository: database.NewBaseRepository[ClientPermission](db, "client_permission_uuid", "client_permission_id"),
	}
}

func (r *clientPermissionRepository) WithTx(tx *gorm.DB) ClientPermissionRepository {
	return &clientPermissionRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *clientPermissionRepository) FindByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) (*ClientPermission, error) {
	var clientPermission ClientPermission
	err := r.DB().WithContext(ctx).Where("client_api_id = ? AND permission_id = ?", clientAPIID, permissionID).First(&clientPermission).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &clientPermission, err
}

func (r *clientPermissionRepository) RemoveByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) error {
	return r.DB().WithContext(ctx).
		Where("client_api_id = ? AND permission_id = ?", clientAPIID, permissionID).
		Unscoped().Delete(&ClientPermission{}).Error
}

func (r *clientPermissionRepository) FindByClientAPIID(ctx context.Context, clientAPIID int64) ([]ClientPermission, error) {
	var permissions []ClientPermission
	err := r.DB().WithContext(ctx).Where("client_api_id = ?", clientAPIID).
		Preload("Permission").
		Find(&permissions).Error

	if err != nil {
		return nil, err
	}

	return permissions, nil
}
