package seeder

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	model "github.com/maintainerd/maintainerd-auth/internal/iam"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// RootTenantAdministrationPolicy is the policy the root tenant's super-admin
// role carries so root IT can administer other tenants (MTN-004).
const RootTenantAdministrationPolicy = "root-tenant-administration"

// rootTenantAdministrationDocument allows tenant and tenant-setting
// administration on every tenant. The cross-tenant rule asks the PDP about the
// target's MRN (mrn:auth:<slug>::tenant/<uuid>); an operator narrows root IT
// to some tenants by editing the resources, e.g. "mrn:auth:acme::tenant/*".
const rootTenantAdministrationDocument = `{"version":"v1","statement":[{"sid":"AdministerTenants","effect":"allow","action":["tenant:*","tenant-setting:*"],"resource":["*"]}]}`

// SeedRootTenantAdministration attaches RootTenantAdministrationPolicy to the
// root tenant's super-admin role. Without it the cross-tenant rule refuses root
// IT on every other tenant. A regular tenant gets nothing. Idempotent.
func SeedRootTenantAdministration(db *gorm.DB, tenantID int64, superAdmin model.Role) error {
	if !isSystemTenant(db, tenantID) || superAdmin.RoleID == 0 {
		return nil
	}
	var policy model.Policy
	err := db.Where("name = ? AND tenant_id = ?", RootTenantAdministrationPolicy, tenantID).First(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		description := "Lets the root tenant's super-admin administer every tenant. Narrow the resources to limit root IT to some tenants."
		policy = model.Policy{
			PolicyUUID:  uuid.New(),
			TenantID:    tenantID,
			Name:        RootTenantAdministrationPolicy,
			Description: &description,
			Document:    datatypes.JSON(rootTenantAdministrationDocument),
			Version:     "v1",
			Status:      "active",
			IsSystem:    true,
		}
		if err := db.Create(&policy).Error; err != nil {
			return fmt.Errorf("create root tenant administration policy: %w", err)
		}
		slog.InfoContext(db.Statement.Context, "Root tenant administration policy seeded", "tenant_id", tenantID)
	} else if err != nil {
		return err
	}

	var attached int64
	if err := db.Model(&model.RolePolicy{}).Where("role_id = ? AND policy_id = ?", superAdmin.RoleID, policy.PolicyID).Count(&attached).Error; err != nil {
		return err
	}
	if attached > 0 {
		return nil
	}
	return db.Create(&model.RolePolicy{RolePolicyUUID: uuid.New(), RoleID: superAdmin.RoleID, PolicyID: policy.PolicyID}).Error
}
