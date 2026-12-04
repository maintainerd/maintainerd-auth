package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"gorm.io/gorm"
)

type authnClientRepoAdapter struct {
	repo client.ClientRepository
}

func newAuthnClientRepoAdapter(repo client.ClientRepository) authn.ClientRepository {
	return &authnClientRepoAdapter{repo: repo}
}

func (a *authnClientRepoAdapter) WithTx(tx *gorm.DB) authn.ClientRepository {
	return &authnClientRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnClientRepoAdapter) FindAll(p ...string) ([]authn.Client, error) {
	r, err := a.repo.FindAll(context.TODO(), p...)
	return mapAuthnClients(r), err
}

func (a *authnClientRepoAdapter) FindByUUID(id any, p ...string) (*authn.Client, error) {
	r, err := a.repo.FindByUUID(context.TODO(), id, p...)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByUUIDs(ids []string, p ...string) ([]authn.Client, error) {
	r, err := a.repo.FindByUUIDs(context.TODO(), ids, p...)
	return mapAuthnClients(r), err
}

func (a *authnClientRepoAdapter) FindByID(id any, p ...string) (*authn.Client, error) {
	r, err := a.repo.FindByID(context.TODO(), id, p...)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) UpdateByUUID(id, data any) (*authn.Client, error) {
	r, err := a.repo.UpdateByUUID(context.TODO(), id, data)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) UpdateByID(id, data any) (*authn.Client, error) {
	r, err := a.repo.UpdateByID(context.TODO(), id, data)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) DeleteByUUID(id any) error {
	return a.repo.DeleteByUUID(context.TODO(), id)
}

func (a *authnClientRepoAdapter) DeleteByID(id any) error {
	return a.repo.DeleteByID(context.TODO(), id)
}

func (a *authnClientRepoAdapter) Paginate(c map[string]any, page, limit int, p ...string) (*authn.PaginationResult[authn.Client], error) {
	r, err := a.repo.Paginate(context.TODO(), c, page, limit, p...)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.Client]{Data: mapAuthnClients(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnClientRepoAdapter) FindSystem(ctx context.Context) (*authn.Client, error) {
	r, err := a.repo.FindSystem(ctx)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByIdentifier(ctx context.Context, identifier string) (*authn.Client, error) {
	r, err := a.repo.FindByIdentifier(ctx, identifier)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindSystemByTenantIdentifier(ctx context.Context, tenantIdentifier string) (*authn.Client, error) {
	r, err := a.repo.FindSystemByTenantIdentifier(ctx, tenantIdentifier)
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

func (a *authnClientRepoAdapter) FindByNameAndIdentityProvider(ctx context.Context, name string, ipID, tenantID int64) (*authn.Client, error) {
	r, err := a.repo.FindByNameAndIdentityProvider(ctx, name, ipID, tenantID)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*authn.Client, error) {
	r, err := a.repo.FindByNameAndTenantID(ctx, name, tenantID)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindByClientID(ctx context.Context, clientID string, tenantID int64) (*authn.Client, error) {
	r, err := a.repo.FindByClientID(ctx, clientID, tenantID)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindAllByTenantID(ctx context.Context, tenantID int64) ([]authn.Client, error) {
	r, err := a.repo.FindAllByTenantID(ctx, tenantID)
	return mapAuthnClients(r), err
}

func (a *authnClientRepoAdapter) FindDefaultByTenantID(ctx context.Context, tenantID int64) (*authn.Client, error) {
	r, err := a.repo.FindDefaultByTenantID(ctx, tenantID)
	return toAuthnClient(r), err
}

func (a *authnClientRepoAdapter) FindPaginated(ctx context.Context, f authn.ClientRepositoryGetFilter) (*authn.PaginationResult[authn.Client], error) {
	cf := client.ClientRepositoryGetFilter{TenantID: f.TenantID, Name: f.Name, Page: f.Page, Limit: f.Limit, SortBy: f.SortBy, SortOrder: f.SortOrder}
	if f.IdentityProviderID > 0 {
		cf.IdentityProviderID = &f.IdentityProviderID
	}
	if f.Status != nil {
		cf.Status = []string{*f.Status}
	}
	r, err := a.repo.FindPaginated(ctx, cf)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.Client]{Data: mapAuthnClients(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnClientRepoAdapter) SetStatusByUUID(ctx context.Context, id uuid.UUID, tenantID int64, status string) error {
	return a.repo.SetStatusByUUID(ctx, id, tenantID, status)
}

func (a *authnClientRepoAdapter) DeleteByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64) error {
	return a.repo.DeleteByUUIDAndTenantID(ctx, id, tenantID)
}
