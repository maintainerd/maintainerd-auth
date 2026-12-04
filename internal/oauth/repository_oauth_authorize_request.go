package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type OAuthAuthorizeRequestRepository interface {
	BaseRepositoryMethods[OAuthAuthorizeRequest]
	WithTx(tx *gorm.DB) OAuthAuthorizeRequestRepository
	FindByUUID(ctx context.Context, uuid uuid.UUID) (*OAuthAuthorizeRequest, error)
	Consume(ctx context.Context, id int64, tenantID int64, at time.Time) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type oauthAuthorizeRequestRepository struct {
	*BaseRepository[OAuthAuthorizeRequest]
}

func NewOAuthAuthorizeRequestRepository(db *gorm.DB) OAuthAuthorizeRequestRepository {
	return &oauthAuthorizeRequestRepository{
		BaseRepository: database.NewBaseRepository[OAuthAuthorizeRequest](db, "oauth_authorize_request_uuid", "oauth_authorize_request_id"),
	}
}

func (r *oauthAuthorizeRequestRepository) WithTx(tx *gorm.DB) OAuthAuthorizeRequestRepository {
	return &oauthAuthorizeRequestRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *oauthAuthorizeRequestRepository) FindByUUID(ctx context.Context, id uuid.UUID) (*OAuthAuthorizeRequest, error) {
	var req OAuthAuthorizeRequest
	err := r.DB().WithContext(ctx).
		Where("oauth_authorize_request_uuid = ? AND status = ? AND consumed_at IS NULL", id, "pending").
		First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

func (r *oauthAuthorizeRequestRepository) Consume(ctx context.Context, id int64, tenantID int64, at time.Time) error {
	result := r.DB().WithContext(ctx).Model(&OAuthAuthorizeRequest{}).
		Where("oauth_authorize_request_id = ? AND status = ? AND consumed_at IS NULL", id, "pending").
		Updates(map[string]any{
			"tenant_id":   tenantID,
			"status":      "consumed",
			"consumed_at": at,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAlreadyConsumed
	}
	return nil
}

func (r *oauthAuthorizeRequestRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.DB().WithContext(ctx), &OAuthAuthorizeRequest{}, "oauth_authorize_request_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}

var ErrAuthorizeRequestAlreadyConsumed = errors.New("authorize request already consumed")
