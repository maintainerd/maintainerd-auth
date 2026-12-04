package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

// authnUserTokenRepoAdapter bridges the user-owned repository to authn's local
// session/token projection types.
type authnUserTokenRepoAdapter struct {
	repo user.UserTokenRepository
}

func newAuthnUserTokenRepoAdapter(repo user.UserTokenRepository) authn.UserTokenRepository {
	return &authnUserTokenRepoAdapter{repo: repo}
}

func (a *authnUserTokenRepoAdapter) WithTx(tx *gorm.DB) authn.UserTokenRepository {
	return &authnUserTokenRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnUserTokenRepoAdapter) Create(ctx context.Context, token *authn.UserToken) (*authn.UserToken, error) {
	created, err := a.repo.Create(ctx, toUserUserToken(token))
	if err != nil {
		return nil, err
	}
	return toAuthnUserToken(created), nil
}

func (a *authnUserTokenRepoAdapter) FindAll(ctx context.Context, preloads ...string) ([]authn.UserToken, error) {
	items, err := a.repo.FindAll(ctx, preloads...)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(items), nil
}

func (a *authnUserTokenRepoAdapter) FindByUUID(ctx context.Context, id any, preloads ...string) (*authn.UserToken, error) {
	item, err := a.repo.FindByUUID(ctx, id, preloads...)
	if err != nil || item == nil {
		return nil, err
	}
	return toAuthnUserToken(item), nil
}

func (a *authnUserTokenRepoAdapter) FindByUUIDs(ctx context.Context, ids []string, preloads ...string) ([]authn.UserToken, error) {
	items, err := a.repo.FindByUUIDs(ctx, ids, preloads...)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(items), nil
}

func (a *authnUserTokenRepoAdapter) FindByID(ctx context.Context, id any, preloads ...string) (*authn.UserToken, error) {
	item, err := a.repo.FindByID(ctx, id, preloads...)
	if err != nil || item == nil {
		return nil, err
	}
	return toAuthnUserToken(item), nil
}

func (a *authnUserTokenRepoAdapter) UpdateByUUID(ctx context.Context, id, data any) (*authn.UserToken, error) {
	if token, ok := data.(*authn.UserToken); ok {
		updated, err := a.repo.UpdateByUUID(ctx, id, toUserUserToken(token))
		if err != nil || updated == nil {
			return nil, err
		}
		return toAuthnUserToken(updated), nil
	}
	updated, err := a.repo.UpdateByUUID(ctx, id, data)
	if err != nil || updated == nil {
		return nil, err
	}
	return toAuthnUserToken(updated), nil
}

func (a *authnUserTokenRepoAdapter) UpdateByID(ctx context.Context, id, data any) (*authn.UserToken, error) {
	if token, ok := data.(*authn.UserToken); ok {
		updated, err := a.repo.UpdateByID(ctx, id, toUserUserToken(token))
		if err != nil || updated == nil {
			return nil, err
		}
		return toAuthnUserToken(updated), nil
	}
	updated, err := a.repo.UpdateByID(ctx, id, data)
	if err != nil || updated == nil {
		return nil, err
	}
	return toAuthnUserToken(updated), nil
}

func (a *authnUserTokenRepoAdapter) DeleteByUUID(ctx context.Context, id any) error {
	return a.repo.DeleteByUUID(ctx, id)
}
func (a *authnUserTokenRepoAdapter) DeleteByID(ctx context.Context, id any) error {
	return a.repo.DeleteByID(ctx, id)
}

func (a *authnUserTokenRepoAdapter) Paginate(ctx context.Context, c map[string]any, page, limit int, preloads ...string) (*authn.PaginationResult[authn.UserToken], error) {
	result, err := a.repo.Paginate(ctx, c, page, limit, preloads...)
	if err != nil || result == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.UserToken]{
		Data:       mapUserTokensToAuthn(result.Data),
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (a *authnUserTokenRepoAdapter) FindByUserID(ctx context.Context, userID int64) ([]authn.UserToken, error) {
	items, err := a.repo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(items), nil
}

func (a *authnUserTokenRepoAdapter) FindActiveTokensByUserID(ctx context.Context, userID int64) ([]authn.UserToken, error) {
	items, err := a.repo.FindActiveTokensByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(items), nil
}

func (a *authnUserTokenRepoAdapter) FindByUserIDAndTokenType(ctx context.Context, userID int64, tokenType string) ([]authn.UserToken, error) {
	items, err := a.repo.FindByUserIDAndTokenType(ctx, userID, tokenType)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(items), nil
}

func (a *authnUserTokenRepoAdapter) RevokeByUUID(ctx context.Context, id uuid.UUID) error {
	return a.repo.RevokeByUUID(ctx, id)
}
func (a *authnUserTokenRepoAdapter) ConsumeByUUID(ctx context.Context, id uuid.UUID) (bool, error) {
	return a.repo.ConsumeByUUID(ctx, id)
}
func (a *authnUserTokenRepoAdapter) RevokeAllByUserID(ctx context.Context, userID int64) error {
	return a.repo.RevokeAllByUserID(ctx, userID)
}
func (a *authnUserTokenRepoAdapter) DeleteByUserID(ctx context.Context, userID int64) error {
	return a.repo.DeleteByUserID(ctx, userID)
}
func (a *authnUserTokenRepoAdapter) DeleteExpiredTokens(ctx context.Context, before time.Time) error {
	return a.repo.DeleteExpiredTokens(ctx, before)
}
func (a *authnUserTokenRepoAdapter) CountActiveSessions(ctx context.Context, userID int64) (int64, error) {
	return a.repo.CountActiveSessions(ctx, userID)
}
func (a *authnUserTokenRepoAdapter) TouchSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, now time.Time) error {
	return a.repo.TouchSession(ctx, userID, sessionUUID, now)
}
func (a *authnUserTokenRepoAdapter) RevokeSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	return a.repo.RevokeSessionByUUID(ctx, userID, sessionUUID)
}
func (a *authnUserTokenRepoAdapter) RevokeAllSessionsByUserID(ctx context.Context, userID int64) error {
	return a.repo.RevokeAllSessionsByUserID(ctx, userID)
}

func (a *authnUserTokenRepoAdapter) FindActiveSessions(ctx context.Context, userID int64) ([]authn.UserToken, error) {
	items, err := a.repo.FindActiveSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(items), nil
}

func (a *authnUserTokenRepoAdapter) FindActiveSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*authn.UserToken, error) {
	item, err := a.repo.FindActiveSessionByUUID(ctx, userID, sessionUUID)
	if err != nil || item == nil {
		return nil, err
	}
	return toAuthnUserToken(item), nil
}

func toAuthnUserToken(token *user.UserToken) *authn.UserToken {
	if token == nil {
		return nil
	}
	return &authn.UserToken{
		UserTokenID:        token.UserTokenID,
		UserTokenUUID:      token.UserTokenUUID,
		UserID:             token.UserID,
		TokenType:          token.TokenType,
		Token:              token.Token,
		ExpiresAt:          token.ExpiresAt,
		IsRevoked:          token.IsRevoked,
		IPAddress:          token.IPAddress,
		UserAgent:          token.UserAgent,
		LastUsedAt:         token.LastUsedAt,
		IdleTimeoutSeconds: token.IdleTimeoutSeconds,
		AbsoluteExpiresAt:  token.AbsoluteExpiresAt,
		CreatedAt:          token.CreatedAt,
		UpdatedAt:          token.UpdatedAt,
	}
}

func toUserUserToken(token *authn.UserToken) *user.UserToken {
	if token == nil {
		return nil
	}
	return &user.UserToken{
		UserTokenID:        token.UserTokenID,
		UserTokenUUID:      token.UserTokenUUID,
		UserID:             token.UserID,
		TokenType:          token.TokenType,
		Token:              token.Token,
		ExpiresAt:          token.ExpiresAt,
		IsRevoked:          token.IsRevoked,
		IPAddress:          token.IPAddress,
		UserAgent:          token.UserAgent,
		LastUsedAt:         token.LastUsedAt,
		IdleTimeoutSeconds: token.IdleTimeoutSeconds,
		AbsoluteExpiresAt:  token.AbsoluteExpiresAt,
		CreatedAt:          token.CreatedAt,
		UpdatedAt:          token.UpdatedAt,
	}
}

func mapUserTokensToAuthn(items []user.UserToken) []authn.UserToken {
	mapped := make([]authn.UserToken, len(items))
	for i := range items {
		mapped[i] = *toAuthnUserToken(&items[i])
	}
	return mapped
}
