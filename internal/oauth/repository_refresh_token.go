package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// OAuthRefreshTokenRepository defines data access operations for OAuth refresh
// tokens with family-based rotation tracking.
type OAuthRefreshTokenRepository interface {
	BaseRepositoryMethods[OAuthRefreshToken]
	FindByTokenHash(ctx context.Context, tokenHash string) (*OAuthRefreshToken, error)
	FindActiveByUserAndClient(ctx context.Context, userID, clientID int64) ([]OAuthRefreshToken, error)
	RevokeByID(ctx context.Context, tokenID int64) error
	RevokeByFamily(ctx context.Context, familyID uuid.UUID) (int64, error)
	RevokeByUserAndClient(ctx context.Context, userID, clientID int64) (int64, error)
	RevokeByUserID(ctx context.Context, userID int64) (int64, error)
	RevokeBySession(ctx context.Context, sessionUUID uuid.UUID) (int64, error)
	UpdateLastUsed(ctx context.Context, tokenID int64) error
	DeleteExpired(ctx context.Context, before, revokedBefore time.Time) (int64, error)
	CountByUserAndClient(ctx context.Context, userID, clientID int64) (int64, error)
}

type oauthRefreshTokenRepository struct {
	*BaseRepository[OAuthRefreshToken]
}

// NewOAuthRefreshTokenRepository creates a new OAuthRefreshTokenRepository.
func NewOAuthRefreshTokenRepository(db *gorm.DB) OAuthRefreshTokenRepository {
	return &oauthRefreshTokenRepository{
		BaseRepository: database.NewBaseRepository[OAuthRefreshToken](db, "oauth_refresh_token_uuid", "oauth_refresh_token_id"),
	}
}

// FindByTokenHash looks up a refresh token by its SHA-256 hash.
// Returns nil, nil when no matching token exists.
func (r *oauthRefreshTokenRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*OAuthRefreshToken, error) {
	var token OAuthRefreshToken
	err := r.Conn(ctx).
		Preload("Client").
		Preload("Client.Tenant").
		Where("token_hash = ?", tokenHash).
		First(&token).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &token, nil
}

// FindActiveByUserAndClient returns all non-revoked, non-expired refresh tokens
// for a user-client pair.
func (r *oauthRefreshTokenRepository) FindActiveByUserAndClient(ctx context.Context, userID, clientID int64) ([]OAuthRefreshToken, error) {
	var tokens []OAuthRefreshToken
	err := r.Conn(ctx).
		Where("user_id = ? AND client_id = ? AND is_revoked = false AND expires_at > ?", userID, clientID, time.Now()).
		Find(&tokens).Error
	return tokens, err
}

// RevokeByID revokes a single refresh token.
// It returns a ConflictError when the token was already revoked, so the refresh
// rotation is a compare-and-swap: of two concurrent refreshes only one wins
// (OAU-016), as MarkUsed does for codes.
func (r *oauthRefreshTokenRepository) RevokeByID(ctx context.Context, tokenID int64) error {
	now := time.Now()
	result := r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("oauth_refresh_token_id = ? AND is_revoked = false", tokenID).
		Updates(map[string]any{
			"is_revoked": true,
			"revoked_at": now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NewConflict("refresh token already revoked")
	}
	return nil
}

// RevokeByFamily revokes all refresh tokens in a family. Used for reuse
// detection — when a rotated-out token is presented again, the entire family
// is considered compromised. Returns the number of tokens revoked.
func (r *oauthRefreshTokenRepository) RevokeByFamily(ctx context.Context, familyID uuid.UUID) (int64, error) {
	now := time.Now()
	result := r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("family_id = ? AND is_revoked = false", familyID).
		Updates(map[string]any{
			"is_revoked": true,
			"revoked_at": now,
		})
	return result.RowsAffected, result.Error
}

// RevokeByUserAndClient revokes all refresh tokens for a user-client pair.
// Returns the number of tokens revoked.
func (r *oauthRefreshTokenRepository) RevokeByUserAndClient(ctx context.Context, userID, clientID int64) (int64, error) {
	now := time.Now()
	result := r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("user_id = ? AND client_id = ? AND is_revoked = false", userID, clientID).
		Updates(map[string]any{
			"is_revoked": true,
			"revoked_at": now,
		})
	return result.RowsAffected, result.Error
}

// RevokeByUserID revokes all refresh tokens for a user across all clients.
// Returns the number of tokens revoked.
func (r *oauthRefreshTokenRepository) RevokeByUserID(ctx context.Context, userID int64) (int64, error) {
	now := time.Now()
	result := r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("user_id = ? AND is_revoked = false", userID).
		Updates(map[string]any{
			"is_revoked": true,
			"revoked_at": now,
		})
	return result.RowsAffected, result.Error
}

// RevokeBySession revokes every refresh token minted from one browser session.
//
// This is the granularity an ordinary logout needs: ending a session must not
// reach the same user's other browsers or their phone, each of which holds its
// own session and its own tokens. Revoking by user (or even by user+client)
// would sign them out everywhere, which is only correct for the explicit
// "sign out everywhere" control and for credential changes.
// Returns the number of tokens revoked.
func (r *oauthRefreshTokenRepository) RevokeBySession(ctx context.Context, sessionUUID uuid.UUID) (int64, error) {
	now := time.Now()
	result := r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("user_session_uuid = ? AND is_revoked = false", sessionUUID).
		Updates(map[string]any{
			"is_revoked": true,
			"revoked_at": now,
		})
	return result.RowsAffected, result.Error
}

// UpdateLastUsed records when a refresh token was last used at token exchange.
func (r *oauthRefreshTokenRepository) UpdateLastUsed(ctx context.Context, tokenID int64) error {
	return r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("oauth_refresh_token_id = ?", tokenID).
		Update("last_used_at", time.Now()).Error
}

// DeleteExpired removes refresh tokens that expired before the given cutoff,
// and revoked tokens whose revoked_at is older than revokedBefore, the end of
// the reuse-detection window (DAT-022). An unrevoked row never matches the
// second condition, so the newest row of a live family, which rotation leaves
// unrevoked, always stays; a revoked row without revoked_at is left to expiry.
// Returns the number of rows deleted.
func (r *oauthRefreshTokenRepository) DeleteExpired(ctx context.Context, before, revokedBefore time.Time) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.Conn(ctx), &OAuthRefreshToken{}, "oauth_refresh_token_id", database.CleanupBatchSize,
		"expires_at < ? OR (is_revoked = true AND revoked_at < ?)", before, revokedBefore)
}

// CountByUserAndClient returns the total number of active refresh tokens for
// a given user-client pair. Used to enforce token count limits.
func (r *oauthRefreshTokenRepository) CountByUserAndClient(ctx context.Context, userID, clientID int64) (int64, error) {
	var count int64
	err := r.Conn(ctx).Model(&OAuthRefreshToken{}).
		Where("user_id = ? AND client_id = ? AND is_revoked = false AND expires_at > ?", userID, clientID, time.Now()).
		Count(&count).Error
	return count, err
}
