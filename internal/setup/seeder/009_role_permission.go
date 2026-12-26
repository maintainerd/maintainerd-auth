package seeder

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	model "github.com/maintainerd/maintainerd-auth/internal/iam"
	"gorm.io/gorm"
)

// registeredAccountPermissions are the self-service / own-account permissions
// granted to the "registered" role. Every user gets the registered role by
// default (including admins), so these are intentionally EXCLUDED from the
// super-admin role to avoid duplicate grants — an admin already has them via
// registered. The registered role holds ONLY account-scoped permissions; it must
// never carry administrative permissions.
//
// This must stay in step with the non-elevated half of defaultPermissions: a
// self permission seeded but missing here is granted to super-admin instead of
// to every user, which locks ordinary users out of their own account.
// TestRegisteredRoleCoversEverySelfPermission holds that.
var registeredAccountPermissions = []string{
	// Account permissions
	"account:change-password:self",
	"account:mfa:read:self",
	"account:mfa:enroll:self",
	"account:mfa:disable:self",
	"account:mfa:verify:self",
	"account:mfa:reset:self",
	// Sessions
	"account:session:read:self",
	"account:session:terminate:self",
	// Linked identities (SSO / federation)
	"account:identity:read:self",
	"account:identity:link:self",
	"account:identity:unlink:self",
	// User data permissions
	"account:user:read:self",
	"account:user:update:self",
	"account:user:delete:self",
	// Profile permissions
	"account:profile:read:self",
	"account:profile:update:self",
	"account:profile:delete:self",
	// Personal settings
	"settings:read:self",
	"settings:update:self",
}

func SeedRolePermissions(db *gorm.DB, roles map[string]model.Role) error {
	// Permissions are tenant-bound. Scope to the tenant of the roles being
	// seeded so a newly created tenant is granted ONLY its own permissions —
	// without this filter a second tenant would inherit every other tenant's
	// permissions (cross-tenant leak). All roles in the map share one tenant.
	var tenantID int64
	for _, r := range roles {
		tenantID = r.TenantID
		break
	}

	var permissions []model.Permission
	if err := db.Where("tenant_id = ?", tenantID).Find(&permissions).Error; err != nil {
		return fmt.Errorf("failed to fetch permissions: %w", err)
	}

	// Assign account (self-service) permissions to the registered role.
	if registeredRole, exists := roles["registered"]; exists {
		for _, permission := range permissions {
			if !slices.Contains(registeredAccountPermissions, permission.Name) {
				continue
			}
			if err := assignRolePermission(db, registeredRole, permission); err != nil {
				return err
			}
		}
		slog.InfoContext(db.Statement.Context, "Account permissions assigned to registered role")
	} else {
		slog.WarnContext(db.Statement.Context, "Registered role not found, skipping account permission assignment")
	}

	// Assign administrative permissions to the super-admin role — i.e. every
	// permission EXCEPT the registered account/self permissions. Admins also hold
	// the registered role, so granting the self permissions here too would just be
	// a redundant, repeated set of rows.
	superAdminRole, exists := roles["super-admin"]
	if !exists {
		slog.WarnContext(db.Statement.Context, "Super-admin role not found, skipping permission assignment")
		return nil
	}

	for _, permission := range permissions {
		if slices.Contains(registeredAccountPermissions, permission.Name) {
			continue // already granted via the registered role every admin also has
		}
		if err := assignRolePermission(db, superAdminRole, permission); err != nil {
			return err
		}
	}

	slog.InfoContext(db.Statement.Context, "Administrative permissions assigned to super-admin role (account/self permissions excluded)")
	return nil
}

// assignRolePermission idempotently links a permission to a role, skipping the
// insert when the row already exists.
func assignRolePermission(db *gorm.DB, role model.Role, permission model.Permission) error {
	var existing model.RolePermission
	err := db.
		Where("role_id = ? AND permission_id = ?", role.RoleID, permission.PermissionID).
		First(&existing).Error
	if err == nil {
		return nil // already assigned
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("error checking role permission %q for %q: %w", permission.Name, role.Name, err)
	}

	if err := db.Create(&model.RolePermission{
		RoleID:       role.RoleID,
		PermissionID: permission.PermissionID,
	}).Error; err != nil {
		return fmt.Errorf("failed to assign permission %q to role %q: %w", permission.Name, role.Name, err)
	}
	return nil
}
