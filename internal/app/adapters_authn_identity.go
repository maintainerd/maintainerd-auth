package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

type authnUserIdentityRepoAdapter struct {
	repo user.UserIdentityRepository
}

func newAuthnUserIdentityRepoAdapter(repo user.UserIdentityRepository) authn.UserIdentityRepository {
	return &authnUserIdentityRepoAdapter{repo: repo}
}

func (a *authnUserIdentityRepoAdapter) WithTx(tx *gorm.DB) authn.UserIdentityRepository {
	return &authnUserIdentityRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnUserIdentityRepoAdapter) Create(ctx context.Context, e *authn.UserIdentity) (*authn.UserIdentity, error) {
	r, err := a.repo.Create(ctx, toUserUserIdentity(e))
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) FindAll(ctx context.Context, p ...string) ([]authn.UserIdentity, error) {
	r, err := a.repo.FindAll(ctx, p...)
	return mapAuthnUserIdentities(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByUUID(ctx context.Context, id any, p ...string) (*authn.UserIdentity, error) {
	r, err := a.repo.FindByUUID(ctx, id, p...)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByUUIDs(ctx context.Context, ids []string, p ...string) ([]authn.UserIdentity, error) {
	r, err := a.repo.FindByUUIDs(ctx, ids, p...)
	return mapAuthnUserIdentities(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByID(ctx context.Context, id any, p ...string) (*authn.UserIdentity, error) {
	r, err := a.repo.FindByID(ctx, id, p...)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) UpdateByUUID(ctx context.Context, id, data any) (*authn.UserIdentity, error) {
	r, err := a.repo.UpdateByUUID(ctx, id, data)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) UpdateByID(ctx context.Context, id, data any) (*authn.UserIdentity, error) {
	r, err := a.repo.UpdateByID(ctx, id, data)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) DeleteByUUID(ctx context.Context, id any) error {
	return a.repo.DeleteByUUID(ctx, id)
}

func (a *authnUserIdentityRepoAdapter) DeleteByID(ctx context.Context, id any) error {
	return a.repo.DeleteByID(ctx, id)
}

func (a *authnUserIdentityRepoAdapter) Paginate(ctx context.Context, c map[string]any, page, limit int, p ...string) (*authn.PaginationResult[authn.UserIdentity], error) {
	r, err := a.repo.Paginate(ctx, c, page, limit, p...)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.UserIdentity]{Data: mapAuthnUserIdentities(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnUserIdentityRepoAdapter) FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*authn.UserIdentity, error) {
	r, err := a.repo.FindByUserIDAndClientReachable(ctx, userID, clientID)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByUserID(ctx context.Context, userID int64) ([]authn.UserIdentity, error) {
	r, err := a.repo.FindByUserID(ctx, userID)
	return mapAuthnUserIdentities(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByUserIDAndProvider(ctx context.Context, userID int64, provider string) (*authn.UserIdentity, error) {
	r, err := a.repo.FindByUserIDAndProvider(ctx, userID, provider)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByIdentityProviderID(ctx context.Context, idpID int64) ([]authn.UserIdentity, error) {
	r, err := a.repo.FindByIdentityProviderID(ctx, idpID)
	return mapAuthnUserIdentities(r), err
}

func (a *authnUserIdentityRepoAdapter) DeleteByUserID(ctx context.Context, userID int64) error {
	return a.repo.DeleteByUserID(ctx, userID)
}
