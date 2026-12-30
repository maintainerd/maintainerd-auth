package user

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type UserTokenRepository interface {
	BaseRepositoryMethods[UserToken]
	FindAll(ctx context.Context, preloads ...string) ([]UserToken, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*UserToken, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]UserToken, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*UserToken, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*UserToken, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*UserToken, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[UserToken], error)
	FindByUserID(ctx context.Context, userID int64) ([]UserToken, error)
	FindActiveTokensByUserID(ctx context.Context, userID int64) ([]UserToken, error)
	FindByUserIDAndTokenType(ctx context.Context, userID int64, tokenType string) ([]UserToken, error)
	RevokeByUUID(ctx context.Context, tokenUUID uuid.UUID) error
	ConsumeByUUID(ctx context.Context, tokenUUID uuid.UUID) (bool, error)
	// FindLiveByToken returns the unrevoked, unexpired token of tokenType whose
	// stored hash is tokenHash, or nil, nil when there is none.
	FindLiveByToken(ctx context.Context, tokenType, tokenHash string) (*UserToken, error)
	RevokeAllByUserID(ctx context.Context, userID int64) error
	// RevokeEmailedByUserID ends every link and code that was mailed to the user
	// and lets its holder in: reset links, sign-in links and address codes.
	RevokeEmailedByUserID(ctx context.Context, userID int64) error
	DeleteByUserID(ctx context.Context, userID int64) error
	DeleteExpiredTokens(ctx context.Context, before time.Time) error

	// Session-specific methods
	FindActiveSessions(ctx context.Context, userID int64) ([]UserToken, error)
	FindActiveSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*UserToken, error)
	CountActiveSessions(ctx context.Context, userID int64) (int64, error)
	TouchSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, now time.Time) error
	RevokeSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) error
	RevokeAllSessionsByUserID(ctx context.Context, userID int64) error
}

type userTokenRepository struct {
	*BaseRepository[UserToken]
}

func NewUserTokenRepository(db *gorm.DB) UserTokenRepository {
	return &userTokenRepository{
		BaseRepository: database.NewBaseRepository[UserToken](db, "user_token_uuid", "user_token_id"),
	}
}

func (r *userTokenRepository) FindByUserID(ctx context.Context, userID int64) ([]UserToken, error) {
	var tokens []UserToken
	err := r.Conn(ctx).Where("user_id = ?", userID).Find(&tokens).Error
	return tokens, err
}

func (r *userTokenRepository) FindActiveTokensByUserID(ctx context.Context, userID int64) ([]UserToken, error) {
	var tokens []UserToken
	err := r.Conn(ctx).
		Where("user_id = ? AND is_revoked = false AND (expires_at IS NULL OR expires_at > ?)", userID, time.Now()).
		Find(&tokens).Error
	return tokens, err
}

func (r *userTokenRepository) FindByUserIDAndTokenType(ctx context.Context, userID int64, tokenType string) ([]UserToken, error) {
	var tokens []UserToken
	err := r.Conn(ctx).
		Where("user_id = ? AND token_type = ?", userID, tokenType).
		Find(&tokens).Error
	return tokens, err
}

func (r *userTokenRepository) RevokeByUUID(ctx context.Context, tokenUUID uuid.UUID) error {
	return r.Conn(ctx).Model(&UserToken{}).
		Where("user_token_uuid = ?", tokenUUID).
		Update("is_revoked", true).Error
}

// ConsumeByUUID spends a single-use token with a compare-and-set and reports
// whether this call was the one that spent it. Of two requests racing on one
// magic link, reset link or verification code, only one gets true (AUN-010).
func (r *userTokenRepository) ConsumeByUUID(ctx context.Context, tokenUUID uuid.UUID) (bool, error) {
	res := r.Conn(ctx).Model(&UserToken{}).
		Where("user_token_uuid = ? AND is_revoked = false", tokenUUID).
		Update("is_revoked", true)
	return res.RowsAffected == 1, res.Error
}

func (r *userTokenRepository) FindLiveByToken(ctx context.Context, tokenType, tokenHash string) (*UserToken, error) {
	var token UserToken
	err := r.Conn(ctx).
		Where("token_type = ? AND token = ? AND is_revoked = false AND (expires_at IS NULL OR expires_at > ?)", tokenType, tokenHash, time.Now()).
		Take(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *userTokenRepository) RevokeAllByUserID(ctx context.Context, userID int64) error {
	return r.Conn(ctx).Model(&UserToken{}).
		Where("user_id = ?", userID).
		Update("is_revoked", true).Error
}

func (r *userTokenRepository) RevokeEmailedByUserID(ctx context.Context, userID int64) error {
	return r.Conn(ctx).Model(&UserToken{}).
		Where("user_id = ? AND is_revoked = false AND token_type IN ?", userID,
			[]string{shared.TokenTypePasswordReset, shared.TokenTypeMagicLink, shared.TokenTypeEmailVerification}).
		Update("is_revoked", true).Error
}

func (r *userTokenRepository) DeleteByUserID(ctx context.Context, userID int64) error {
	return r.Conn(ctx).Where("user_id = ?", userID).Delete(&UserToken{}).Error
}

func (r *userTokenRepository) DeleteExpiredTokens(ctx context.Context, before time.Time) error {
	_, err := database.DeleteInBatches(r.Conn(ctx), &UserToken{}, "user_token_id", database.CleanupBatchSize,
		"expires_at IS NOT NULL AND expires_at < ?", before)
	return err
}

// FindActiveSessions returns all non-revoked, non-expired session tokens for
// the given user (token_type = 'user:session'), ordered oldest-first.
func (r *userTokenRepository) FindActiveSessions(ctx context.Context, userID int64) ([]UserToken, error) {
	var tokens []UserToken
	now := time.Now()
	err := r.Conn(ctx).
		Where("user_id = ? AND token_type = ? AND is_revoked = false AND (absolute_expires_at IS NULL OR absolute_expires_at > ?)",
			userID, shared.TokenTypeSession, now).
		Order("created_at ASC").
		Find(&tokens).Error
	return tokens, err
}

// FindActiveSessionByUUID looks up a single active session by UUID with
// ownership check (must belong to userID).
func (r *userTokenRepository) FindActiveSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*UserToken, error) {
	var token UserToken
	now := time.Now()
	err := r.Conn(ctx).
		Where("user_id = ? AND user_token_uuid = ? AND token_type = ? AND is_revoked = false AND (absolute_expires_at IS NULL OR absolute_expires_at > ?)",
			userID, sessionUUID, shared.TokenTypeSession, now).
		First(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &token, err
}

// CountActiveSessions returns the number of active (non-revoked, non-expired)
// session tokens for the given user.
func (r *userTokenRepository) CountActiveSessions(ctx context.Context, userID int64) (int64, error) {
	var count int64
	now := time.Now()
	err := r.Conn(ctx).Model(&UserToken{}).
		Where("user_id = ? AND token_type = ? AND is_revoked = false AND (absolute_expires_at IS NULL OR absolute_expires_at > ?)",
			userID, shared.TokenTypeSession, now).
		Count(&count).Error
	return count, err
}

// TouchSession updates last_used_at for the session identified by sessionUUID.
// This implements the sliding idle timeout: callers invoke this on every
// authenticated request.
func (r *userTokenRepository) TouchSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, now time.Time) error {
	return r.Conn(ctx).Model(&UserToken{}).
		Where("user_token_uuid = ? AND user_id = ? AND token_type = ? AND is_revoked = false", sessionUUID, userID, shared.TokenTypeSession).
		Update("last_used_at", now).Error
}

// RevokeSessionByUUID revokes a single session token with an ownership check.
// Returns nil when the session is not found (idempotent).
func (r *userTokenRepository) RevokeSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	return r.Conn(ctx).Model(&UserToken{}).
		Where("user_id = ? AND user_token_uuid = ? AND token_type = ?", userID, sessionUUID, shared.TokenTypeSession).
		Update("is_revoked", true).Error
}

// RevokeAllSessionsByUserID revokes all session tokens for a user without
// touching non-session token types (e.g. email verification, password reset).
func (r *userTokenRepository) RevokeAllSessionsByUserID(ctx context.Context, userID int64) error {
	return r.Conn(ctx).Model(&UserToken{}).
		Where("user_id = ? AND token_type = ?", userID, shared.TokenTypeSession).
		Update("is_revoked", true).Error
}
