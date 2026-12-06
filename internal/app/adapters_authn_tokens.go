package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// authnUserTokenRepoAdapter bridges the user-owned repository to authn's local
// session/token projection types.
type authnUserTokenRepoAdapter struct {
	repo user.UserTokenRepository
}

func newAuthnUserTokenRepoAdapter(repo user.UserTokenRepository) authn.UserTokenRepository {
	return &authnUserTokenRepoAdapter{repo: repo}
}

func (a *authnUserTokenRepoAdapter) Create(ctx context.Context, token *authn.UserToken) (*authn.UserToken, error) {
	created, err := a.repo.Create(ctx, toUserUserToken(token))
	if err != nil {
		return nil, err
	}
	return toAuthnUserToken(created), nil
}

func (a *authnUserTokenRepoAdapter) FindByUserIDAndTokenType(ctx context.Context, userID int64, tokenType string) ([]authn.UserToken, error) {
	tokens, err := a.repo.FindByUserIDAndTokenType(ctx, userID, tokenType)
	if err != nil {
		return nil, err
	}
	return mapUserTokensToAuthn(tokens), nil
}

func (a *authnUserTokenRepoAdapter) RevokeByUUID(ctx context.Context, id uuid.UUID) error {
	return a.repo.RevokeByUUID(ctx, id)
}

func (a *authnUserTokenRepoAdapter) ConsumeByUUID(ctx context.Context, id uuid.UUID) (bool, error) {
	return a.repo.ConsumeByUUID(ctx, id)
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
