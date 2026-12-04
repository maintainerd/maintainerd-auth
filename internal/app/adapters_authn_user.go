package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

type authnUserRepoAdapter struct {
	repo user.UserRepository
}

func newAuthnUserRepoAdapter(repo user.UserRepository) authn.UserRepository {
	return &authnUserRepoAdapter{repo: repo}
}

func (a *authnUserRepoAdapter) WithTx(tx *gorm.DB) authn.UserRepository {
	return &authnUserRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnUserRepoAdapter) Create(ctx context.Context, e *authn.User) (*authn.User, error) {
	r, err := a.repo.Create(ctx, toUserUser(e))
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindAll(ctx context.Context, p ...string) ([]authn.User, error) {
	r, err := a.repo.FindAll(ctx, p...)
	return mapAuthnUsers(r), err
}

func (a *authnUserRepoAdapter) FindByUUID(ctx context.Context, id any, p ...string) (*authn.User, error) {
	r, err := a.repo.FindByUUID(ctx, id, p...)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindByUUIDs(ctx context.Context, ids []string, p ...string) ([]authn.User, error) {
	r, err := a.repo.FindByUUIDs(ctx, ids, p...)
	return mapAuthnUsers(r), err
}

func (a *authnUserRepoAdapter) FindByID(ctx context.Context, id any, p ...string) (*authn.User, error) {
	r, err := a.repo.FindByID(ctx, id, p...)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) UpdateByUUID(ctx context.Context, id, data any) (*authn.User, error) {
	r, err := a.repo.UpdateByUUID(ctx, id, data)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) UpdateByID(ctx context.Context, id, data any) (*authn.User, error) {
	r, err := a.repo.UpdateByID(ctx, id, data)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) DeleteByUUID(ctx context.Context, id any) error {
	return a.repo.DeleteByUUID(ctx, id)
}

func (a *authnUserRepoAdapter) DeleteByID(ctx context.Context, id any) error {
	return a.repo.DeleteByID(ctx, id)
}

func (a *authnUserRepoAdapter) Paginate(ctx context.Context, c map[string]any, page, limit int, p ...string) (*authn.PaginationResult[authn.User], error) {
	r, err := a.repo.Paginate(ctx, c, page, limit, p...)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.User]{Data: mapAuthnUsers(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnUserRepoAdapter) FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*authn.User, error) {
	r, err := a.repo.FindByEmailAndTenantID(ctx, email, tenantID)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*authn.User, error) {
	r, err := a.repo.FindByUsernameAndTenantID(ctx, username, tenantID)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindByPhoneAndTenantID(ctx context.Context, phone string, tenantID int64) (*authn.User, error) {
	r, err := a.repo.FindByPhoneAndTenantID(ctx, phone, tenantID)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindSuperAdmin(ctx context.Context) (*authn.User, error) {
	r, err := a.repo.FindSuperAdmin(ctx)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindRoles(ctx context.Context, userID int64) ([]authn.Role, error) {
	r, err := a.repo.FindRoles(ctx, userID)
	out := make([]authn.Role, len(r))
	for i := range r {
		out[i] = authn.Role{
			RoleID: r[i].RoleID, RoleUUID: r[i].RoleUUID, TenantID: r[i].TenantID, Name: r[i].Name,
			Description: r[i].Description, Status: r[i].Status, IsDefault: r[i].IsDefault, IsSystem: r[i].IsSystem,
			CreatedAt: r[i].CreatedAt, UpdatedAt: r[i].UpdatedAt,
		}
	}
	return out, err
}

func (a *authnUserRepoAdapter) FindBySubAndClientID(ctx context.Context, sub, clientID string) (*authn.User, error) {
	r, err := a.repo.FindBySubAndClientID(ctx, sub, clientID)
	return toAuthnUser(r), err
}

func (a *authnUserRepoAdapter) FindPaginated(ctx context.Context, f authn.UserRepositoryGetFilter) (*authn.PaginationResult[authn.User], error) {
	uf := user.UserRepositoryGetFilter{Page: f.Page, Limit: f.Limit, SortBy: f.SortBy, SortOrder: f.SortOrder}
	if f.TenantID > 0 {
		uf.TenantID = &f.TenantID
	}
	if f.Status != nil {
		uf.Status = []string{*f.Status}
	}
	r, err := a.repo.FindPaginated(ctx, uf)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.User]{Data: mapAuthnUsers(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnUserRepoAdapter) SetEmailVerified(ctx context.Context, id uuid.UUID, v bool) error {
	return a.repo.SetEmailVerified(ctx, id, v)
}

func (a *authnUserRepoAdapter) SetStatus(ctx context.Context, id uuid.UUID, s string) error {
	return a.repo.SetStatus(ctx, id, s)
}

func (a *authnUserRepoAdapter) SetForcePasswordChange(ctx context.Context, id uuid.UUID, f bool) error {
	return a.repo.SetForcePasswordChange(ctx, id, f)
}

func (a *authnUserRepoAdapter) UpdateEmail(ctx context.Context, id uuid.UUID, email string) error {
	return a.repo.UpdateEmail(ctx, id, email)
}

func (a *authnUserRepoAdapter) UpdateUsername(ctx context.Context, id uuid.UUID, username string) error {
	return a.repo.UpdateUsername(ctx, id, username)
}
