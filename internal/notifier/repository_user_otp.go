package notifier

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserOTPRepository interface {
	BaseRepositoryMethods[UserOTP]
	WithTx(tx *gorm.DB) UserOTPRepository
	FindValid(ctx context.Context, userID int64, channel, recipient string) (*UserOTP, error)
	FindValidByUserAndChannel(ctx context.Context, userID int64, channel string) (*UserOTP, error)
	RecordFailure(ctx context.Context, id int64, maxAttempts int) error
	MarkUsed(ctx context.Context, id int64) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

// ErrOTPAlreadyUsed is returned by MarkUsed when another request consumed the
// code first. Callers must treat it as a failed verification.
var ErrOTPAlreadyUsed = errors.New("one-time code already used")

type userOTPRepository struct {
	*BaseRepository[UserOTP]
}

func NewUserOTPRepository(db *gorm.DB) UserOTPRepository {
	return &userOTPRepository{
		BaseRepository: database.NewBaseRepository[UserOTP](db, "user_otp_uuid", "user_otp_id"),
	}
}

func (r *userOTPRepository) WithTx(tx *gorm.DB) UserOTPRepository {
	return &userOTPRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// FindValid returns the newest unused, unexpired code the given user was sent on
// channel to recipient. The user binding matters: a phone or address can be
// listed by several accounts and tenants, and a code is only proof for its
// owner. Channel doubles as the purpose (e.g. "sms" MFA vs "sms_login").
func (r *userOTPRepository) FindValid(ctx context.Context, userID int64, channel, recipient string) (*UserOTP, error) {
	var otp UserOTP
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND channel = ? AND recipient = ? AND used = false AND expires_at > ?", userID, channel, recipient, time.Now()).
		Order("created_at DESC").
		First(&otp).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &otp, nil
}

// FindValidByUserAndChannel returns the most recent unused, unexpired OTP for a
// user on a given channel. Used by flows (e.g. email change) where the caller
// submits only the code and the recipient is not known up front.
func (r *userOTPRepository) FindValidByUserAndChannel(ctx context.Context, userID int64, channel string) (*UserOTP, error) {
	var otp UserOTP
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND channel = ? AND used = false AND expires_at > ?", userID, channel, time.Now()).
		Order("created_at DESC").
		First(&otp).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &otp, nil
}

func (r *userOTPRepository) RecordFailure(ctx context.Context, id int64, maxAttempts int) error {
	return r.DB().WithContext(ctx).Model(&UserOTP{}).
		Where("user_otp_id = ?", id).
		Updates(map[string]any{
			"failed_attempts": gorm.Expr("failed_attempts + 1"),
			"used":            gorm.Expr("CASE WHEN failed_attempts + 1 >= ? THEN TRUE ELSE used END", maxAttempts),
		}).Error
}

// MarkUsed consumes the code with a compare-and-set, so two requests racing on
// one code cannot both succeed; the loser gets ErrOTPAlreadyUsed.
func (r *userOTPRepository) MarkUsed(ctx context.Context, id int64) error {
	result := r.DB().WithContext(ctx).Model(&UserOTP{}).
		Where("user_otp_id = ? AND used = false", id).
		Update("used", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrOTPAlreadyUsed
	}
	return nil
}

func (r *userOTPRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	// GORM drops LIMIT on a Postgres DELETE, so the old loop was one unbounded
	// statement; batch through a primary-key subquery instead (DAT-008).
	return database.DeleteInBatches(r.DB().WithContext(ctx), &UserOTP{}, "user_otp_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}
