package oauth

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// OAuthConsentGrantRepository defines data access operations for user consent
// grants per client.
type OAuthConsentGrantRepository interface {
	BaseRepositoryMethods[OAuthConsentGrant]
	WithTx(tx *gorm.DB) OAuthConsentGrantRepository
	FindByUserAndClient(ctx context.Context, userID, clientID int64) (*OAuthConsentGrant, error)
	Upsert(ctx context.Context, grant *OAuthConsentGrant) (*OAuthConsentGrant, error)
	DeleteByUserAndClient(ctx context.Context, userID, clientID int64) error
	FindByUserID(ctx context.Context, userID int64) ([]OAuthConsentGrant, error)
}

type oauthConsentGrantRepository struct {
	*BaseRepository[OAuthConsentGrant]
}

// NewOAuthConsentGrantRepository creates a new OAuthConsentGrantRepository.
func NewOAuthConsentGrantRepository(db *gorm.DB) OAuthConsentGrantRepository {
	return &oauthConsentGrantRepository{
		BaseRepository: database.NewBaseRepository[OAuthConsentGrant](db, "oauth_consent_grant_uuid", "oauth_consent_grant_id"),
	}
}

func (r *oauthConsentGrantRepository) WithTx(tx *gorm.DB) OAuthConsentGrantRepository {
	return &oauthConsentGrantRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// FindByUserAndClient looks up the consent grant for a user-client pair.
// Returns nil, nil when no consent exists.
func (r *oauthConsentGrantRepository) FindByUserAndClient(ctx context.Context, userID, clientID int64) (*OAuthConsentGrant, error) {
	var grant OAuthConsentGrant
	err := r.DB().WithContext(ctx).
		Where("user_id = ? AND client_id = ?", userID, clientID).
		First(&grant).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &grant, nil
}

// Upsert creates a new consent grant or updates the scopes if one already
// exists for the user-client pair.
func (r *oauthConsentGrantRepository) Upsert(ctx context.Context, grant *OAuthConsentGrant) (*OAuthConsentGrant, error) {
	existing, err := r.FindByUserAndClient(ctx, grant.UserID, grant.ClientID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		existing.Scopes = grant.Scopes
		if err := r.DB().WithContext(ctx).Save(existing).Error; err != nil {
			return nil, err
		}
		return existing, nil
	}
	return r.Create(ctx, grant)
}

// DeleteByUserAndClient removes the consent grant for a user-client pair.
func (r *oauthConsentGrantRepository) DeleteByUserAndClient(ctx context.Context, userID, clientID int64) error {
	return r.DB().WithContext(ctx).
		Where("user_id = ? AND client_id = ?", userID, clientID).
		Delete(&OAuthConsentGrant{}).Error
}

// FindByUserID returns all consent grants for a user.
func (r *oauthConsentGrantRepository) FindByUserID(ctx context.Context, userID int64) ([]OAuthConsentGrant, error) {
	var grants []OAuthConsentGrant
	err := r.DB().WithContext(ctx).
		Preload("Client").
		Where("user_id = ?", userID).
		Find(&grants).Error
	return grants, err
}
