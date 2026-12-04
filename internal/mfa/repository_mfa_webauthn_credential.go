package mfa

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type UserMFAWebAuthnCredentialRepository interface {
	BaseRepositoryMethods[UserMFAWebAuthnCredential]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*UserMFAWebAuthnCredential, error)
	WithTx(tx *gorm.DB) UserMFAWebAuthnCredentialRepository
	FindByUserID(ctx context.Context, userID int64) ([]UserMFAWebAuthnCredential, error)
	FindByCredentialKeyID(ctx context.Context, credentialKeyID string) (*UserMFAWebAuthnCredential, error)
	// CreateCredential persists a new credential without shadowing the base Create method.
	CreateCredential(ctx context.Context, cred *UserMFAWebAuthnCredential) error
	UpdateSignCount(ctx context.Context, credentialID int64, signCount int64) error
	UpdateLastUsed(ctx context.Context, credentialID int64) error
	// DeleteCredentialByID removes the credential matching both IDs for ownership safety.
	DeleteCredentialByID(ctx context.Context, credentialID int64, userID int64) error
	DeleteAllByUserID(ctx context.Context, userID int64) error
}

type userMFAWebAuthnCredentialRepository struct {
	*BaseRepository[UserMFAWebAuthnCredential]
}

func NewUserMFAWebAuthnCredentialRepository(db *gorm.DB) UserMFAWebAuthnCredentialRepository {
	return &userMFAWebAuthnCredentialRepository{
		BaseRepository: database.NewBaseRepository[UserMFAWebAuthnCredential](db, "credential_uuid", "credential_id"),
	}
}

func (r *userMFAWebAuthnCredentialRepository) WithTx(tx *gorm.DB) UserMFAWebAuthnCredentialRepository {
	return &userMFAWebAuthnCredentialRepository{BaseRepository: r.BaseRepository.WithTx(tx)}
}

func (r *userMFAWebAuthnCredentialRepository) FindByUserID(ctx context.Context, userID int64) ([]UserMFAWebAuthnCredential, error) {
	var creds []UserMFAWebAuthnCredential
	err := r.DB().WithContext(ctx).Where("user_id = ?", userID).Find(&creds).Error
	return creds, err
}

func (r *userMFAWebAuthnCredentialRepository) FindByCredentialKeyID(ctx context.Context, credentialKeyID string) (*UserMFAWebAuthnCredential, error) {
	var c UserMFAWebAuthnCredential
	err := r.DB().WithContext(ctx).Where("credential_key_id = ?", credentialKeyID).First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *userMFAWebAuthnCredentialRepository) CreateCredential(ctx context.Context, cred *UserMFAWebAuthnCredential) error {
	return r.DB().WithContext(ctx).Create(cred).Error
}

// UpdateSignCount advances the counter only if it still moves forward, so two
// concurrent assertions replaying one counter value cannot both succeed
// (DAT-005). Authenticators that never count (0 → 0) stay allowed.
func (r *userMFAWebAuthnCredentialRepository) UpdateSignCount(ctx context.Context, credentialID int64, signCount int64) error {
	result := r.DB().WithContext(ctx).Model(&UserMFAWebAuthnCredential{}).
		Where("credential_id = ? AND (sign_count < ? OR (sign_count = 0 AND ? = 0))", credentialID, signCount, signCount).
		Updates(map[string]any{
			"sign_count": signCount,
			"updated_at": time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewUnauthorized("WebAuthn authentication failed: sign count regression detected")
	}
	return nil
}

func (r *userMFAWebAuthnCredentialRepository) UpdateLastUsed(ctx context.Context, credentialID int64) error {
	now := time.Now()
	return r.DB().WithContext(ctx).Model(&UserMFAWebAuthnCredential{}).
		Where("credential_id = ?", credentialID).
		Updates(map[string]any{
			"last_used_at": now,
			"updated_at":   now,
		}).Error
}

func (r *userMFAWebAuthnCredentialRepository) DeleteCredentialByID(ctx context.Context, credentialID int64, userID int64) error {
	return r.DB().WithContext(ctx).
		Where("credential_id = ? AND user_id = ?", credentialID, userID).
		Delete(&UserMFAWebAuthnCredential{}).Error
}

func (r *userMFAWebAuthnCredentialRepository) DeleteAllByUserID(ctx context.Context, userID int64) error {
	return r.DB().WithContext(ctx).Where("user_id = ?", userID).Delete(&UserMFAWebAuthnCredential{}).Error
}
