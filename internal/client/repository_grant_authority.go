package client

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// GrantAuthorityRepository answers the two questions the client-grant
// escalation guard asks: what the acting user actually holds right now, and
// what a role would confer on the client it is attached to.
//
// Like the identity-provider connection repo, it is constructed inside
// NewClientService over the same *gorm.DB rather than injected: these two
// queries exist only for the guard, and injecting them would ripple through
// every NewClientService call site for no added value.
type GrantAuthorityRepository interface {
	WithTx(tx *gorm.DB) GrantAuthorityRepository
	// ActorPermissions returns the permission rows the acting user can actually
	// exercise in a tenant right now.
	ActorPermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
	// RolePermissions returns the permission rows a role would confer.
	RolePermissions(ctx context.Context, roleID int64) ([]shared.PermissionRef, error)
	// ServicePolicyDocuments returns the documents of every policy attached to a
	// service: what binding a client to that service would confer.
	ServicePolicyDocuments(ctx context.Context, serviceID int64) ([][]byte, error)
}

type grantAuthorityRepository struct {
	db *gorm.DB
}

func NewGrantAuthorityRepository(db *gorm.DB) GrantAuthorityRepository {
	return &grantAuthorityRepository{db: db}
}

func (r *grantAuthorityRepository) WithTx(tx *gorm.DB) GrantAuthorityRepository {
	if tx == nil {
		return r
	}
	return &grantAuthorityRepository{db: tx}
}

// ActorPermissions filters every hop exactly the way the request auth
// context is filtered, so a soft-deleted or deactivated role or permission
// cannot satisfy the escalation guard for an actor who can no longer exercise
// it.
func (r *grantAuthorityRepository) ActorPermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error) {
	var held []shared.PermissionRef
	err := r.db.WithContext(ctx).
		Table("user_roles").
		Joins("JOIN roles ON roles.role_id = user_roles.role_id").
		Joins("JOIN role_permissions ON role_permissions.role_id = roles.role_id").
		Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id").
		Where("user_roles.user_id = ?", userID).
		Where("roles.deleted_at IS NULL AND roles.status = ?", shared.StatusActive).Scopes(database.TenantScopeOn("roles", tenantID)).
		Where("permissions.deleted_at IS NULL AND permissions.status = ?", shared.StatusActive).
		Distinct("permissions.permission_id AS id", "permissions.name AS name").
		Scan(&held).Error
	return held, err
}

// RolePermissions deliberately does NOT filter on permissions.status, which
// is the opposite of ActorPermissions and is the fail-closed direction for
// each side.
//
// An inactive permission confers nothing today, so it must not count towards
// what the ACTOR holds. But it is still attached to the role, and reactivating
// it is a status flip on a different endpoint — so ignoring it here would let an
// actor smuggle tenant:delete onto a client inside a role while the permission
// is parked inactive, then have someone reactivate it. Only a soft-deleted
// permission is genuinely gone.
func (r *grantAuthorityRepository) RolePermissions(ctx context.Context, roleID int64) ([]shared.PermissionRef, error) {
	var conferred []shared.PermissionRef
	err := r.db.WithContext(ctx).
		Table("role_permissions").
		Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id").
		Where("role_permissions.role_id = ?", roleID).
		Where("permissions.deleted_at IS NULL").
		Distinct("permissions.permission_id AS id", "permissions.name AS name").
		Scan(&conferred).Error
	return conferred, err
}

// ServicePolicyDocuments deliberately ignores policies.status, for the same
// reason RolePermissions ignores permissions.status: a parked policy is still
// attached and reactivating it is a flip on another endpoint. Only a
// soft-deleted policy is gone.
func (r *grantAuthorityRepository) ServicePolicyDocuments(ctx context.Context, serviceID int64) ([][]byte, error) {
	var docs []string
	err := r.db.WithContext(ctx).
		Table("service_policies").
		Joins("JOIN policies ON policies.policy_id = service_policies.policy_id").
		Where("service_policies.service_id = ? AND policies.deleted_at IS NULL", serviceID).
		Pluck("policies.document", &docs).Error
	out := make([][]byte, len(docs))
	for i, d := range docs {
		out[i] = []byte(d)
	}
	return out, err
}
