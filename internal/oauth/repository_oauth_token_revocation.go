package oauth

import (
	"context"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type oauthTokenRevocationRepository struct {
	*BaseRepository[OAuthTokenRevocation]
}

func NewOAuthTokenRevocationRepository(db *gorm.DB) OAuthTokenRevocationRepository {
	return &oauthTokenRevocationRepository{
		BaseRepository: database.NewBaseRepository[OAuthTokenRevocation](db, "oauth_token_revocation_uuid", "oauth_token_revocation_id"),
	}
}

func (r *oauthTokenRevocationRepository) Revoke(ctx context.Context, revocation *OAuthTokenRevocation) error {
	return r.DB().WithContext(ctx).Create(revocation).Error
}

func (r *oauthTokenRevocationRepository) IsRevoked(ctx context.Context, tenantID int64, jti string) (bool, error) {
	var count int64
	err := r.DB().WithContext(ctx).Model(&OAuthTokenRevocation{}).
		Where("jti = ? AND expires_at > ?", jti, time.Now()).Scopes(database.TenantScope(tenantID)).
		Count(&count).Error
	return count > 0, err
}

func (r *oauthTokenRevocationRepository) DeleteExpired(ctx context.Context) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.DB().WithContext(ctx), &OAuthTokenRevocation{}, "oauth_token_revocation_id", database.CleanupBatchSize,
		"expires_at < ?", time.Now())
}
