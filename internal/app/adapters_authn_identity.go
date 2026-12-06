package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

type authnUserIdentityRepoAdapter struct {
	repo user.UserIdentityRepository
}

func newAuthnUserIdentityRepoAdapter(repo user.UserIdentityRepository) authn.UserIdentityRepository {
	return &authnUserIdentityRepoAdapter{repo: repo}
}

func (a *authnUserIdentityRepoAdapter) Create(ctx context.Context, e *authn.UserIdentity) (*authn.UserIdentity, error) {
	r, err := a.repo.Create(ctx, toUserUserIdentity(e))
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*authn.UserIdentity, error) {
	r, err := a.repo.FindByUserIDAndClientReachable(ctx, userID, clientID)
	return toAuthnUserIdentity(r), err
}

func (a *authnUserIdentityRepoAdapter) FindByUserID(ctx context.Context, userID int64) ([]authn.UserIdentity, error) {
	r, err := a.repo.FindByUserID(ctx, userID)
	return mapAuthnUserIdentities(r), err
}
