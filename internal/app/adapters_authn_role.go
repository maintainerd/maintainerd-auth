package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

type authnRoleRepoAdapter struct {
	repo iam.RoleRepository
}

func newAuthnRoleRepoAdapter(repo iam.RoleRepository) authn.RoleRepository {
	return &authnRoleRepoAdapter{repo: repo}
}

func (a *authnRoleRepoAdapter) WithTx(tx *gorm.DB) authn.RoleRepository {
	return &authnRoleRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnRoleRepoAdapter) FindAll(ctx context.Context, p ...string) ([]authn.Role, error) {
	r, err := a.repo.FindAll(ctx, p...)
	return mapAuthnRoles(r), err
}

func (a *authnRoleRepoAdapter) FindByUUID(ctx context.Context, id any, p ...string) (*authn.Role, error) {
	r, err := a.repo.FindByUUID(ctx, id, p...)
	return toAuthnRole(r), err
}

func (a *authnRoleRepoAdapter) FindByUUIDs(ctx context.Context, ids []string, p ...string) ([]authn.Role, error) {
	r, err := a.repo.FindByUUIDs(ctx, ids, p...)
	return mapAuthnRoles(r), err
}

func (a *authnRoleRepoAdapter) FindByID(ctx context.Context, id any, p ...string) (*authn.Role, error) {
	r, err := a.repo.FindByID(ctx, id, p...)
	return toAuthnRole(r), err
}

func (a *authnRoleRepoAdapter) UpdateByUUID(ctx context.Context, id, data any) (*authn.Role, error) {
	r, err := a.repo.UpdateByUUID(ctx, id, data)
	return toAuthnRole(r), err
}

func (a *authnRoleRepoAdapter) UpdateByID(ctx context.Context, id, data any) (*authn.Role, error) {
	r, err := a.repo.UpdateByID(ctx, id, data)
	return toAuthnRole(r), err
}

func (a *authnRoleRepoAdapter) DeleteByUUID(ctx context.Context, id any) error {
	return a.repo.DeleteByUUID(ctx, id)
}

func (a *authnRoleRepoAdapter) DeleteByID(ctx context.Context, id any) error {
	return a.repo.DeleteByID(ctx, id)
}

func (a *authnRoleRepoAdapter) Paginate(ctx context.Context, c map[string]any, page, limit int, p ...string) (*authn.PaginationResult[authn.Role], error) {
	r, err := a.repo.Paginate(ctx, c, page, limit, p...)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.Role]{Data: mapAuthnRoles(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnRoleRepoAdapter) FindPaginated(ctx context.Context, f authn.RoleRepositoryGetFilter) (*authn.PaginationResult[authn.Role], error) {
	var status []string
	if f.Status != nil {
		status = []string{*f.Status}
	}
	rf := iam.RoleRepositoryGetFilter{
		Name: f.Name, Description: f.Description, IsDefault: f.IsDefault, IsSystem: f.IsSystem,
		Status: status, TenantID: f.TenantID, Page: f.Page, Limit: f.Limit, SortBy: f.SortBy, SortOrder: f.SortOrder,
	}
	r, err := a.repo.FindPaginated(ctx, rf)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.Role]{Data: mapAuthnRoles(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnRoleRepoAdapter) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*authn.Role, error) {
	r, err := a.repo.FindByNameAndTenantID(ctx, name, tenantID)
	return toAuthnRole(r), err
}

type authnUserRoleRepoAdapter struct {
	repo user.UserRoleRepository
}

func newAuthnUserRoleRepoAdapter(repo user.UserRoleRepository) authn.UserRoleRepository {
	return &authnUserRoleRepoAdapter{repo: repo}
}

func (a *authnUserRoleRepoAdapter) WithTx(tx *gorm.DB) authn.UserRoleRepository {
	return &authnUserRoleRepoAdapter{repo: a.repo.WithTx(tx)}
}

func (a *authnUserRoleRepoAdapter) Create(ctx context.Context, e *authn.UserRole) (*authn.UserRole, error) {
	r, err := a.repo.Create(ctx, toUserUserRole(e))
	return toAuthnUserRole(r), err
}

func (a *authnUserRoleRepoAdapter) FindAll(ctx context.Context, p ...string) ([]authn.UserRole, error) {
	r, err := a.repo.FindAll(ctx, p...)
	return mapAuthnUserRoles(r), err
}

func (a *authnUserRoleRepoAdapter) FindByUUID(ctx context.Context, id any, p ...string) (*authn.UserRole, error) {
	r, err := a.repo.FindByUUID(ctx, id, p...)
	return toAuthnUserRole(r), err
}

func (a *authnUserRoleRepoAdapter) FindByUUIDs(ctx context.Context, ids []string, p ...string) ([]authn.UserRole, error) {
	r, err := a.repo.FindByUUIDs(ctx, ids, p...)
	return mapAuthnUserRoles(r), err
}

func (a *authnUserRoleRepoAdapter) FindByID(ctx context.Context, id any, p ...string) (*authn.UserRole, error) {
	r, err := a.repo.FindByID(ctx, id, p...)
	return toAuthnUserRole(r), err
}

func (a *authnUserRoleRepoAdapter) UpdateByUUID(ctx context.Context, id, data any) (*authn.UserRole, error) {
	r, err := a.repo.UpdateByUUID(ctx, id, data)
	return toAuthnUserRole(r), err
}

func (a *authnUserRoleRepoAdapter) UpdateByID(ctx context.Context, id, data any) (*authn.UserRole, error) {
	r, err := a.repo.UpdateByID(ctx, id, data)
	return toAuthnUserRole(r), err
}

func (a *authnUserRoleRepoAdapter) DeleteByUUID(ctx context.Context, id any) error {
	return a.repo.DeleteByUUID(ctx, id)
}

func (a *authnUserRoleRepoAdapter) DeleteByID(ctx context.Context, id any) error {
	return a.repo.DeleteByID(ctx, id)
}

func (a *authnUserRoleRepoAdapter) Paginate(ctx context.Context, c map[string]any, page, limit int, p ...string) (*authn.PaginationResult[authn.UserRole], error) {
	r, err := a.repo.Paginate(ctx, c, page, limit, p...)
	if err != nil || r == nil {
		return nil, err
	}
	return &authn.PaginationResult[authn.UserRole]{Data: mapAuthnUserRoles(r.Data), Total: r.Total, Page: r.Page, Limit: r.Limit, TotalPages: r.TotalPages}, nil
}

func (a *authnUserRoleRepoAdapter) FindByUserIDAndRoleID(ctx context.Context, userID, roleID int64) (*authn.UserRole, error) {
	r, err := a.repo.FindByUserIDAndRoleID(ctx, userID, roleID)
	return toAuthnUserRole(r), err
}
