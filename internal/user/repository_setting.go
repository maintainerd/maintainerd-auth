package user

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserSettingRepository interface {
	BaseRepositoryMethods[UserSetting]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*UserSetting, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	WithTx(tx *gorm.DB) UserSettingRepository
	FindByUserID(ctx context.Context, userID int64) (*UserSetting, error)
	UpdateByUserID(ctx context.Context, userID int64, updatedUserSetting *UserSetting) error
	DeleteByUserID(ctx context.Context, userID int64) error
}

type userSettingRepository struct {
	*BaseRepository[UserSetting]
}

func NewUserSettingRepository(db *gorm.DB) UserSettingRepository {
	return &userSettingRepository{
		BaseRepository: database.NewBaseRepository[UserSetting](db, "user_setting_uuid", "user_setting_id"),
	}
}

func (r *userSettingRepository) WithTx(tx *gorm.DB) UserSettingRepository {
	return &userSettingRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *userSettingRepository) FindByUserID(ctx context.Context, userID int64) (*UserSetting, error) {
	var userSetting UserSetting
	err := r.DB().WithContext(ctx).Where("user_id = ?", userID).First(&userSetting).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Return nil when not found so callers can create.
		}
		return nil, err
	}
	return &userSetting, nil
}

func (r *userSettingRepository) UpdateByUserID(ctx context.Context, userID int64, updatedUserSetting *UserSetting) error {
	return r.DB().WithContext(ctx).Model(&UserSetting{}).
		Where("user_id = ?", userID).
		Updates(updatedUserSetting).Error
}

func (r *userSettingRepository) DeleteByUserID(ctx context.Context, userID int64) error {
	return r.DB().WithContext(ctx).Where("user_id = ?", userID).Delete(&UserSetting{}).Error
}
