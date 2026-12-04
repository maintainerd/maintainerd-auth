package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"gorm.io/gorm"
)

type authnIDPRepoAdapter struct {
	repo idp.IdentityProviderRepository
}

func newAuthnIDPRepoAdapter(repo idp.IdentityProviderRepository) authn.IdentityProviderRepository {
	return &authnIDPRepoAdapter{repo: repo}
}

func (a *authnIDPRepoAdapter) WithTx(tx *gorm.DB) authn.IdentityProviderRepository {
	return &authnIDPRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnIDPRepoAdapter) FindAll(ctx context.Context, p ...string) ([]authn.IdentityProvider, error) {
	r, err := a.repo.FindAll(ctx, p...)
	return mapAuthnIDPs(r), err
}

func (a *authnIDPRepoAdapter) FindByUUID(ctx context.Context, id any, p ...string) (*authn.IdentityProvider, error) {
	r, err := a.repo.FindByUUID(ctx, id, p...)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) FindByUUIDs(ctx context.Context, ids []string, p ...string) ([]authn.IdentityProvider, error) {
	r, err := a.repo.FindByUUIDs(ctx, ids, p...)
	return mapAuthnIDPs(r), err
}

func (a *authnIDPRepoAdapter) FindByID(ctx context.Context, id any, p ...string) (*authn.IdentityProvider, error) {
	r, err := a.repo.FindByID(ctx, id, p...)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) UpdateByUUID(ctx context.Context, id, data any) (*authn.IdentityProvider, error) {
	r, err := a.repo.UpdateByUUID(ctx, id, data)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) UpdateByID(ctx context.Context, id, data any) (*authn.IdentityProvider, error) {
	r, err := a.repo.UpdateByID(ctx, id, data)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) DeleteByUUID(ctx context.Context, id any) error {
	return a.repo.DeleteByUUID(ctx, id)
}

func (a *authnIDPRepoAdapter) DeleteByID(ctx context.Context, id any) error {
	return a.repo.DeleteByID(ctx, id)
}

func (a *authnIDPRepoAdapter) Paginate(ctx context.Context, c map[string]any, page, limit int, p ...string) (*authn.PaginationResult[authn.IdentityProvider], error) {
	r, err := a.repo.Paginate(ctx, c, page, limit, p...)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.IdentityProvider]{Data: mapAuthnIDPs(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnIDPRepoAdapter) FindByIdentifier(ctx context.Context, identifier string) (*authn.IdentityProvider, error) {
	r, err := a.repo.FindByIdentifier(ctx, identifier)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) FindByName(ctx context.Context, name string, tenantID int64) (*authn.IdentityProvider, error) {
	r, err := a.repo.FindByName(ctx, name, tenantID)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) FindDefaultByTenantID(ctx context.Context, tenantID int64) (*authn.IdentityProvider, error) {
	r, err := a.repo.FindDefaultByTenantID(ctx, tenantID)
	return toAuthnIDPFromIdp(r), err
}

func (a *authnIDPRepoAdapter) FindPaginated(ctx context.Context, f authn.IdentityProviderRepositoryGetFilter) (*authn.PaginationResult[authn.IdentityProvider], error) {
	df := idp.IdentityProviderRepositoryGetFilter{Page: f.Page, Limit: f.Limit, SortBy: f.SortBy, SortOrder: f.SortOrder}
	if f.TenantID > 0 {
		df.TenantID = &f.TenantID
	}
	if f.Status != nil {
		df.Status = []string{*f.Status}
	}
	r, err := a.repo.FindPaginated(ctx, df)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.IdentityProvider]{Data: mapAuthnIDPs(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnIDPRepoAdapter) FindAllByTenantID(ctx context.Context, tenantID int64) ([]authn.IdentityProvider, error) {
	r, err := a.repo.FindAllByTenantID(ctx, tenantID)
	return mapAuthnIDPs(r), err
}

func (a *authnIDPRepoAdapter) FindByTenantAndProvider(ctx context.Context, tenantID int64, provider string) (*authn.IdentityProvider, error) {
	r, err := a.repo.FindByTenantAndProvider(ctx, tenantID, provider)
	return toAuthnIDPFromIdp(r), err
}
