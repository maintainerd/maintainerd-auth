package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"gorm.io/gorm"
)

// OAuthDeviceCodeRepository defines data access operations for device
// authorization codes (RFC 8628).
type OAuthDeviceCodeRepository interface {
	BaseRepositoryMethods[OAuthDeviceCode]
	WithTx(tx *gorm.DB) OAuthDeviceCodeRepository
	FindByDeviceCodeHash(ctx context.Context, hash string) (*OAuthDeviceCode, error)
	FindByUserCode(ctx context.Context, userCode string) (*OAuthDeviceCode, error)
	UpdateStatus(ctx context.Context, id int64, status string, userID *int64) error
	ConsumeApproved(ctx context.Context, id int64) error
	UpdateApproval(ctx context.Context, id int64, userID int64, acr string, amr []string) error
	UpdateLastPollAt(ctx context.Context, id int64) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type oauthDeviceCodeRepository struct {
	*BaseRepository[OAuthDeviceCode]
}

// NewOAuthDeviceCodeRepository creates a new OAuthDeviceCodeRepository.
func NewOAuthDeviceCodeRepository(db *gorm.DB) OAuthDeviceCodeRepository {
	return &oauthDeviceCodeRepository{
		BaseRepository: database.NewBaseRepository[OAuthDeviceCode](db, "oauth_device_code_uuid", "oauth_device_code_id"),
	}
}

func (r *oauthDeviceCodeRepository) WithTx(tx *gorm.DB) OAuthDeviceCodeRepository {
	return &oauthDeviceCodeRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// FindByDeviceCodeHash looks up a device code record by the SHA-256 hash of the
// raw device_code. Returns nil, nil when not found.
func (r *oauthDeviceCodeRepository) FindByDeviceCodeHash(ctx context.Context, hash string) (*OAuthDeviceCode, error) {
	var code OAuthDeviceCode
	err := r.DB().WithContext(ctx).
		Preload("Client").
		Preload("Client.Tenant").
		Where("device_code_hash = ?", hash).
		First(&code).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &code, nil
}

// FindByUserCode looks up a pending device code by the human-readable user_code.
// Returns nil, nil when not found.
func (r *oauthDeviceCodeRepository) FindByUserCode(ctx context.Context, userCode string) (*OAuthDeviceCode, error) {
	var code OAuthDeviceCode
	err := r.DB().WithContext(ctx).
		Preload("Client").
		Where("user_code = ? AND status = 'pending'", userCode).
		First(&code).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &code, nil
}

// ConsumeApproved atomically transitions a device code from approved → consumed.
// Returns apperror.Conflict if the code was already consumed by a concurrent request.
func (r *oauthDeviceCodeRepository) ConsumeApproved(ctx context.Context, id int64) error {
	result := r.DB().WithContext(ctx).Model(&OAuthDeviceCode{}).
		Where("oauth_device_code_id = ? AND status = ?", id, DeviceCodeStatusApproved).
		Update("status", DeviceCodeStatusConsumed)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("device code already consumed")
	}
	return nil
}

// UpdateStatus moves a still-pending device code to status (denied, expired),
// optionally recording the user. Returns apperror.Conflict when the code is no
// longer pending, so a late deny cannot rewrite a consumed code (DAT-005).
func (r *oauthDeviceCodeRepository) UpdateStatus(ctx context.Context, id int64, status string, userID *int64) error {
	updates := map[string]any{"status": status}
	if userID != nil {
		updates["user_id"] = *userID
	}
	result := r.DB().WithContext(ctx).Model(&OAuthDeviceCode{}).
		Where("oauth_device_code_id = ? AND status = ?", id, DeviceCodeStatusPending).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("device code is no longer pending")
	}
	return nil
}

// UpdateApproval approves a device code that is still pending and unexpired.
// Without the guard, a second approval after the code was consumed set it back
// to approved and the device could redeem it again (DAT-005).
func (r *oauthDeviceCodeRepository) UpdateApproval(ctx context.Context, id int64, userID int64, acr string, amr []string) error {
	amrJSON, _ := json.Marshal(amr)
	result := r.DB().WithContext(ctx).Model(&OAuthDeviceCode{}).
		Where("oauth_device_code_id = ? AND status = ? AND expires_at > ?", id, DeviceCodeStatusPending, time.Now()).
		Updates(map[string]any{
			"status":   DeviceCodeStatusApproved,
			"user_id":  userID,
			"auth_acr": ptr.PtrOrNil(acr), // absent is NULL, as the model writes it (DAT-017)
			"auth_amr": amrJSON,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("device code is no longer pending")
	}
	return nil
}

// UpdateLastPollAt records when the device last polled to enforce the minimum
// polling interval.
func (r *oauthDeviceCodeRepository) UpdateLastPollAt(ctx context.Context, id int64) error {
	now := time.Now()
	return r.DB().WithContext(ctx).Model(&OAuthDeviceCode{}).
		Where("oauth_device_code_id = ?", id).
		Update("last_poll_at", now).Error
}

// DeleteExpired removes device codes that expired before the given cutoff.
func (r *oauthDeviceCodeRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.DB().WithContext(ctx), &OAuthDeviceCode{}, "oauth_device_code_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}
