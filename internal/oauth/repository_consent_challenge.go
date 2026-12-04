package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// OAuthConsentChallengeRepository defines data access operations for pending
// consent challenges.
type OAuthConsentChallengeRepository interface {
	BaseRepositoryMethods[OAuthConsentChallenge]
	WithTx(tx *gorm.DB) OAuthConsentChallengeRepository
	FindChallengeByUUID(ctx context.Context, challengeUUID uuid.UUID) (*OAuthConsentChallenge, error)
	DeleteChallengeByUUID(ctx context.Context, challengeUUID uuid.UUID) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type oauthConsentChallengeRepository struct {
	*BaseRepository[OAuthConsentChallenge]
}

// NewOAuthConsentChallengeRepository creates a new OAuthConsentChallengeRepository.
func NewOAuthConsentChallengeRepository(db *gorm.DB) OAuthConsentChallengeRepository {
	return &oauthConsentChallengeRepository{
		BaseRepository: database.NewBaseRepository[OAuthConsentChallenge](db, "oauth_consent_challenge_uuid", "oauth_consent_challenge_id"),
	}
}

func (r *oauthConsentChallengeRepository) WithTx(tx *gorm.DB) OAuthConsentChallengeRepository {
	return &oauthConsentChallengeRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// FindChallengeByUUID looks up a consent challenge by its UUID. Returns nil, nil when
// no matching challenge exists.
func (r *oauthConsentChallengeRepository) FindChallengeByUUID(ctx context.Context, challengeUUID uuid.UUID) (*OAuthConsentChallenge, error) {
	var challenge OAuthConsentChallenge
	err := r.DB().WithContext(ctx).
		Preload("Client").
		Preload("Client.Tenant").
		Where("oauth_consent_challenge_uuid = ?", challengeUUID).
		First(&challenge).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &challenge, nil
}

// DeleteChallengeByUUID removes a consent challenge after it has been resolved.
// It is the claim on the challenge: ErrAlreadyConsumed when no row was
// removed, so of two parallel approvals only one mints a code (OAU-035).
func (r *oauthConsentChallengeRepository) DeleteChallengeByUUID(ctx context.Context, challengeUUID uuid.UUID) error {
	result := r.DB().WithContext(ctx).
		Where("oauth_consent_challenge_uuid = ?", challengeUUID).
		Delete(&OAuthConsentChallenge{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAlreadyConsumed
	}
	return nil
}

// DeleteExpired removes consent challenges that expired before the given
// cutoff time. Returns the number of rows deleted.
func (r *oauthConsentChallengeRepository) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	// Hard delete in bounded batches: GORM drops LIMIT on a Postgres DELETE,
	// and on soft-delete models it only set deleted_at, so rows stayed (DAT-008).
	return database.DeleteInBatches(r.DB().WithContext(ctx), &OAuthConsentChallenge{}, "oauth_consent_challenge_id", database.CleanupBatchSize,
		"expires_at < ?", before)
}
