package oauth

import (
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

func (r *oauthTokenRevocationRepository) Revoke(revocation *OAuthTokenRevocation) error {
	return r.DB().Create(revocation).Error
}

func (r *oauthTokenRevocationRepository) IsRevoked(tenantID int64, jti string) (bool, error) {
	var count int64
	err := r.DB().Model(&OAuthTokenRevocation{}).
		Where("jti = ? AND expires_at > ?", jti, time.Now()).Scopes(database.TenantScope(tenantID)).
		Count(&count).Error
	return count > 0, err
}

func (r *oauthTokenRevocationRepository) DeleteExpired() (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.DB(), &OAuthTokenRevocation{}, "oauth_token_revocation_id", database.CleanupBatchSize,
		"expires_at < ?", time.Now())
}
