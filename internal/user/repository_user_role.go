package user

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserRoleRepository interface {
	BaseRepositoryMethods[UserRole]
	FindAll(ctx context.Context, preloads ...string) ([]UserRole, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*UserRole, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]UserRole, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*UserRole, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*UserRole, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*UserRole, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[UserRole], error)
	WithTx(tx *gorm.DB) UserRoleRepository
	FindByUserID(ctx context.Context, userID int64) ([]UserRole, error)
	FindByUserIDAndRoleID(ctx context.Context, userID int64, roleID int64) (*UserRole, error)
	FindDefaultRolesByUserID(ctx context.Context, userID int64) ([]UserRole, error)
	DeleteByUserID(ctx context.Context, userID int64) error
	DeleteByUserIDAndRoleID(ctx context.Context, userID int64, roleID int64) error
}

type userRoleRepository struct {
	*BaseRepository[UserRole]
}

func NewUserRoleRepository(db *gorm.DB) UserRoleRepository {
	return &userRoleRepository{
		BaseRepository: database.NewBaseRepository[UserRole](db, "user_role_uuid", "user_role_id"),
	}
}

func (r *userRoleRepository) WithTx(tx *gorm.DB) UserRoleRepository {
	return &userRoleRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *userRoleRepository) FindByUserID(ctx context.Context, userID int64) ([]UserRole, error) {
	var userRoles []UserRole
	err := r.DB().WithContext(ctx).Where("user_id = ?", userID).Find(&userRoles).Error
	return userRoles, err
}

func (r *userRoleRepository) FindByUserIDAndRoleID(ctx context.Context, userID int64, roleID int64) (*UserRole, error) {
	var ur UserRole
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND role_id = ?", userID, roleID).
		First(&ur).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ur, nil
}

func (r *userRoleRepository) FindDefaultRolesByUserID(ctx context.Context, userID int64) ([]UserRole, error) {
	var userRoles []UserRole
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND is_default = true", userID).
		Find(&userRoles).Error
	return userRoles, err
}

func (r *userRoleRepository) DeleteByUserID(ctx context.Context, userID int64) error {
	return r.DB().WithContext(ctx).Where("user_id = ?", userID).Delete(&UserRole{}).Error
}

func (r *userRoleRepository) DeleteByUserIDAndRoleID(ctx context.Context, userID int64, roleID int64) error {
	return r.DB().WithContext(ctx).
		Where("user_id = ? AND role_id = ?", userID, roleID).
		Delete(&UserRole{}).Error
}
