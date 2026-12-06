package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/client"
)

// authnClientRepoAdapter maps the client domain's rows to authn's projection;
// the shapes differ, so the adapter stays (ADR-0005). It carries only the calls
// authn makes.
type authnClientRepoAdapter struct {
	repo client.ClientRepository
}

func newAuthnClientRepoAdapter(repo client.ClientRepository) authn.ClientRepository {
	return &authnClientRepoAdapter{repo: repo}
}

func (a *authnClientRepoAdapter) FindSystem(ctx context.Context) (*authn.Client, error) {
	r, err := a.repo.FindSystem(ctx)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByIdentifier(ctx context.Context, identifier string) (*authn.Client, error) {
	r, err := a.repo.FindByIdentifier(ctx, identifier)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*authn.Client, error) {
	r, err := a.repo.FindSystemByTenantIdentifierAndName(ctx, tenantIdentifier, name)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByClientIDAndIdentityProvider(ctx context.Context, clientID, providerID string) (*authn.Client, error) {
	r, err := a.repo.FindByClientIDAndIdentityProvider(ctx, clientID, providerID)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64) (*authn.Client, error) {
	r, err := a.repo.FindByUUIDAndTenantID(ctx, id, tenantID)
	return toAuthnClient(r), err
}
