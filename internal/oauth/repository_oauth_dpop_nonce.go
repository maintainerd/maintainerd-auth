package oauth

import (
	"context"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"

	"gorm.io/gorm"
)

type oauthDPoPNonceRepository struct {
	db *gorm.DB
}

// NewOAuthDPoPNonceRepository creates a new OAuthDPoPNonceRepository.
func NewOAuthDPoPNonceRepository(db *gorm.DB) OAuthDPoPNonceRepository {
	return &oauthDPoPNonceRepository{db: db}
}

func (r *oauthDPoPNonceRepository) SaveNonce(ctx context.Context, tenantID, clientID int64, nonce string, expiresAt time.Time) error {
	return database.Conn(ctx, r.db).Create(&OAuthDPoPNonce{
		TenantID:  tenantID,
		ClientID:  clientID,
		Nonce:     nonce,
		ExpiresAt: expiresAt,
	}).Error
}

// ConsumeNonce atomically marks a still-valid nonce as used. The single UPDATE
// with used_at IS NULL AND expires_at > now() guarantees single-use even under
// concurrent requests (only one UPDATE affects the row).
func (r *oauthDPoPNonceRepository) ConsumeNonce(ctx context.Context, nonce string) (bool, error) {
	result := database.Conn(ctx, r.db).Model(&OAuthDPoPNonce{}).
		Where("nonce = ? AND used_at IS NULL AND expires_at > ?", nonce, time.Now()).
		Update("used_at", time.Now())
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *oauthDPoPNonceRepository) DeleteExpired(ctx context.Context) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(database.Conn(ctx, r.db), &OAuthDPoPNonce{}, "oauth_dpop_nonce_id", database.CleanupBatchSize,
		"expires_at < ?", time.Now())
}
