package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// OAuthPARRequestRepository defines data access operations for Pushed
// Authorization Requests (RFC 9126).
type OAuthPARRequestRepository interface {
	BaseRepositoryMethods[OAuthPARRequest]
	WithTx(tx *gorm.DB) OAuthPARRequestRepository
	FindByRequestURIHash(ctx context.Context, hash string) (*OAuthPARRequest, error)
	MarkUsed(ctx context.Context, id int64) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type oauthPARRequestRepository struct {
	*BaseRepository[OAuthPARRequest]
}

// NewOAuthPARRequestRepository creates a new OAuthPARRequestRepository.
func NewOAuthPARRequestRepository(db *gorm.DB) OAuthPARRequestRepository {
	return &oauthPARRequestRepository{
		BaseRepository: database.NewBaseRepository[OAuthPARRequest](db, "oauth_par_request_uuid", "oauth_par_request_id"),
	}
}

func (r *oauthPARRequestRepository) WithTx(tx *gorm.DB) OAuthPARRequestRepository {
	return &oauthPARRequestRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// FindByRequestURIHash looks up a PAR request by the SHA-256 hash of its
// request_uri token. Returns nil, nil when no matching record exists.
func (r *oauthPARRequestRepository) FindByRequestURIHash(ctx context.Context, hash string) (*OAuthPARRequest, error) {
	var req OAuthPARRequest
	err := r.DB().WithContext(ctx).
		Preload("Client").
		Preload("Client.ClientURIs").
		Where("request_uri_hash = ? AND used = false", hash).
		First(&req).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

// MarkUsed marks a PAR request as consumed so it cannot be replayed.
// The WHERE clause includes used = false so concurrent redemption attempts
// find 0 rows affected and receive an error rather than silently succeeding.
func (r *oauthPARRequestRepository) MarkUsed(ctx context.Context, id int64) error {
	result := r.DB().WithContext(ctx).Model(&OAuthPARRequest{}).
		Where("oauth_par_request_id = ? AND used = false", id).
		Update("used", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("PAR request already used")
	}
	return nil
}

// DeleteExpired removes PAR requests that expired before the given cutoff.
func (r *oauthPARRequestRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.DB().WithContext(ctx), &OAuthPARRequest{}, "oauth_par_request_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}
