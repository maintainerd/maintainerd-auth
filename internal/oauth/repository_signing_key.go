package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type signingKeyRepository struct {
	*BaseRepository[SigningKey]
}

func NewSigningKeyRepository(db *gorm.DB) SigningKeyRepository {
	return &signingKeyRepository{
		BaseRepository: database.NewBaseRepository[SigningKey](db, "signing_key_uuid", "signing_key_id"),
	}
}

func (r *signingKeyRepository) FindActiveByTenantID(ctx context.Context, tenantID int64) ([]SigningKey, error) {
	var keys []SigningKey
	err := r.DB().WithContext(ctx).
		Where("(tenant_id = ? OR tenant_id IS NULL) AND status = ?", tenantID, shared.StatusActive).
		Order("tenant_id DESC NULLS LAST, created_at DESC").
		Find(&keys).Error
	return keys, err
}

func (r *signingKeyRepository) FindByKID(ctx context.Context, kid string) (*SigningKey, error) {
	var key SigningKey
	err := r.DB().WithContext(ctx).Where("kid = ?", kid).First(&key).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &key, nil
}

func (r *signingKeyRepository) Create(ctx context.Context, key *SigningKey) error {
	return r.DB().WithContext(ctx).Create(key).Error
}

func (r *signingKeyRepository) RetireByKID(ctx context.Context, kid string) error {
	return r.DB().WithContext(ctx).Model(&SigningKey{}).Where("kid = ?", kid).Updates(map[string]any{
		"status":     "retired",
		"rotated_at": time.Now(),
	}).Error
}

func (r *signingKeyRepository) MarkCompromised(ctx context.Context, kid string) error {
	return r.DB().WithContext(ctx).Model(&SigningKey{}).Where("kid = ?", kid).Update("status", "compromised").Error
}
