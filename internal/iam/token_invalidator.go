package iam

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"gorm.io/gorm"
)

// AuthorizationTokenInvalidator revokes sessions/tokens and clears cached
// authorization state for users affected by IAM changes.
type AuthorizationTokenInvalidator interface {
	InvalidateRoleChange(ctx context.Context, roleIDs ...int64) error
	InvalidatePermissionChange(ctx context.Context, permissionID int64) error
	// InvalidateAPIChange covers every permission of the given APIs, which an
	// API or service delete removes in one go.
	InvalidateAPIChange(ctx context.Context, apiIDs ...int64) error
	// InvalidateUsers covers users whose access changed outside IAM, such as
	// a tenant ownership transfer or member removal.
	InvalidateUsers(ctx context.Context, userIDs ...int64) error
	// InvalidatePolicySets retires every policy set the PDP cached (D3), for a
	// policy, role-policy or service-policy change. User changes reach it
	// through the user-context cache, which bumps the same version.
	InvalidatePolicySets(ctx context.Context)
}

// UserAccessStore is what an access change needs from the user domain, which
// owns user_roles, user_tokens and user_identities (ARC-004 row 6);
// user.UserAccessRepository serves it.
type UserAccessStore interface {
	// UserIDsByRoleIDs returns the distinct users holding any of the roles.
	UserIDsByRoleIDs(ctx context.Context, roleIDs []int64) ([]int64, error)
	// RevokeTokens marks every token of the users revoked.
	RevokeTokens(ctx context.Context, userIDs []int64) error
	// IdentitySubs returns the distinct non-empty identity subs of the users.
	IdentitySubs(ctx context.Context, userIDs []int64) ([]string, error)
}

type noopAuthorizationTokenInvalidator struct{}

func (noopAuthorizationTokenInvalidator) InvalidateRoleChange(context.Context, ...int64) error {
	return nil
}

func (noopAuthorizationTokenInvalidator) InvalidatePermissionChange(context.Context, int64) error {
	return nil
}

func (noopAuthorizationTokenInvalidator) InvalidateAPIChange(context.Context, ...int64) error {
	return nil
}

func (noopAuthorizationTokenInvalidator) InvalidateUsers(context.Context, ...int64) error {
	return nil
}

func (noopAuthorizationTokenInvalidator) InvalidatePolicySets(context.Context) {}

type dbAuthorizationTokenInvalidator struct {
	db               *gorm.DB
	users            UserAccessStore
	cacheInvalidator cache.Invalidator
	policySets       PolicySetInvalidator
}

// db serves iam's own role_permissions and permissions reads; users serves the rest.
func NewDBAuthorizationTokenInvalidator(db *gorm.DB, users UserAccessStore, cacheInvalidator cache.Invalidator, policySets PolicySetInvalidator) AuthorizationTokenInvalidator {
	if cacheInvalidator == nil {
		cacheInvalidator = cache.NopInvalidator{}
	}
	return &dbAuthorizationTokenInvalidator{
		db:               db,
		users:            users,
		cacheInvalidator: cacheInvalidator,
		policySets:       policySets,
	}
}

func (i *dbAuthorizationTokenInvalidator) InvalidatePolicySets(ctx context.Context) {
	if i != nil && i.policySets != nil {
		i.policySets.InvalidatePolicySets(ctx)
	}
}

func (i *dbAuthorizationTokenInvalidator) InvalidateRoleChange(ctx context.Context, roleIDs ...int64) error {
	if i == nil || i.users == nil || len(roleIDs) == 0 {
		return nil
	}
	// A role's permissions are part of its users' PDP policy sets (IAM-029).
	i.InvalidatePolicySets(ctx)

	userIDs, err := i.users.UserIDsByRoleIDs(ctx, roleIDs)
	if err != nil {
		return err
	}
	return i.invalidateUsers(ctx, userIDs)
}

func (i *dbAuthorizationTokenInvalidator) InvalidatePermissionChange(ctx context.Context, permissionID int64) error {
	if i == nil || i.db == nil {
		return nil
	}

	var roleIDs []int64
	if err := i.db.WithContext(ctx).
		Model(&RolePermission{}).
		Where("permission_id = ?", permissionID).
		Distinct().
		Pluck("role_id", &roleIDs).Error; err != nil {
		return err
	}
	return i.InvalidateRoleChange(ctx, roleIDs...)
}

func (i *dbAuthorizationTokenInvalidator) InvalidateAPIChange(ctx context.Context, apiIDs ...int64) error {
	if i == nil || i.db == nil || len(apiIDs) == 0 {
		return nil
	}

	// Soft-deleted permissions keep their role_permissions rows, so the roles
	// that held them are still found after the delete.
	var roleIDs []int64
	if err := i.db.WithContext(ctx).
		Model(&RolePermission{}).
		Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id").
		Where("permissions.api_id IN ?", apiIDs).
		Distinct().
		Pluck("role_permissions.role_id", &roleIDs).Error; err != nil {
		return err
	}
	return i.InvalidateRoleChange(ctx, roleIDs...)
}

func (i *dbAuthorizationTokenInvalidator) InvalidateUsers(ctx context.Context, userIDs ...int64) error {
	if i == nil || i.users == nil {
		return nil
	}
	return i.invalidateUsers(ctx, userIDs)
}

func (i *dbAuthorizationTokenInvalidator) invalidateUsers(ctx context.Context, userIDs []int64) error {
	if len(userIDs) == 0 {
		return nil
	}

	if err := i.users.RevokeTokens(ctx, userIDs); err != nil {
		return err
	}

	subs, err := i.users.IdentitySubs(ctx, userIDs)
	if err != nil {
		return err
	}
	for _, sub := range subs {
		i.cacheInvalidator.InvalidateUserAll(ctx, sub)
	}
	return nil
}
