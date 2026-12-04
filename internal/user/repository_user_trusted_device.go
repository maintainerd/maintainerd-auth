package user

import (
	"context"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserTrustedDeviceRepository interface {
	BaseRepositoryMethods[UserTrustedDevice]
	WithTx(tx *gorm.DB) UserTrustedDeviceRepository
	FindByUserID(ctx context.Context, userID int64) ([]UserTrustedDevice, error)
	FindActiveByUserID(ctx context.Context, userID int64) ([]UserTrustedDevice, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*UserTrustedDevice, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	CreateDevice(ctx context.Context, device *UserTrustedDevice) error
	DeleteExpired(ctx context.Context) (int64, error)
	UpdateLastSeen(ctx context.Context, deviceID int64, seenAt time.Time) error
}

type userTrustedDeviceRepository struct {
	*BaseRepository[UserTrustedDevice]
}

func NewUserTrustedDeviceRepository(db *gorm.DB) UserTrustedDeviceRepository {
	return &userTrustedDeviceRepository{
		BaseRepository: database.NewBaseRepository[UserTrustedDevice](db, "user_trusted_device_uuid", "user_trusted_device_id"),
	}
}

func (r *userTrustedDeviceRepository) WithTx(tx *gorm.DB) UserTrustedDeviceRepository {
	return &userTrustedDeviceRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *userTrustedDeviceRepository) FindByUserID(ctx context.Context, userID int64) ([]UserTrustedDevice, error) {
	var devices []UserTrustedDevice
	err := r.DB().WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&devices).Error
	return devices, err
}

func (r *userTrustedDeviceRepository) FindActiveByUserID(ctx context.Context, userID int64) ([]UserTrustedDevice, error) {
	var devices []UserTrustedDevice
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND trusted_until > ?", userID, time.Now()).
		Order("created_at DESC").
		Find(&devices).Error
	return devices, err
}

func (r *userTrustedDeviceRepository) CreateDevice(ctx context.Context, device *UserTrustedDevice) error {
	return r.DB().WithContext(ctx).Create(device).Error
}

func (r *userTrustedDeviceRepository) DeleteExpired(ctx context.Context) (int64, error) {
	return database.DeleteInBatches(r.DB().WithContext(ctx), &UserTrustedDevice{}, "user_trusted_device_id", database.CleanupBatchSize,
		"trusted_until < ?", time.Now())
}

func (r *userTrustedDeviceRepository) UpdateLastSeen(ctx context.Context, deviceID int64, seenAt time.Time) error {
	return r.DB().WithContext(ctx).Model(&UserTrustedDevice{}).
		Where("user_trusted_device_id = ?", deviceID).
		Update("last_seen_at", seenAt).Error
}
