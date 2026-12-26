package seeder

import (
	"encoding/json"
	"log/slog"

	model "github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"gorm.io/gorm"
)

// SeedSecuritySettings creates default security settings for a tenant.
func SeedSecuritySettings(db *gorm.DB, tenantID int64) error {
	// Check if security settings already exist for this tenant
	var existing model.SecuritySetting
	err := db.Where("tenant_id = ?", tenantID).First(&existing).Error
	if err == nil {
		if model.ApplySecuritySettingDefaults(&existing) {
			if err := db.Save(&existing).Error; err != nil {
				slog.ErrorContext(db.Statement.Context, "Failed to backfill security setting defaults", "tenant_id", tenantID, "error", err)
				return err
			}
		}
		slog.InfoContext(db.Statement.Context, "Security settings already exist, skipping", "tenant_id", tenantID)
		return nil
	}

	securitySetting := model.NewDefaultSecuritySetting(tenantID)

	// MTN-010: the root tenant is for platform IT, so it is closed to public
	// self-registration by default (like Keycloak's master realm). Regular
	// tenants keep the open default. The tenant's admins can still change it.
	_, isSystem, err := loadTenantHostInfo(db, tenantID)
	if err != nil {
		return err
	}
	if isSystem {
		var reg map[string]any
		if err := json.Unmarshal(securitySetting.RegistrationConfig, &reg); err != nil {
			return err
		}
		reg["self_registration_enabled"] = false
		if securitySetting.RegistrationConfig, err = json.Marshal(reg); err != nil {
			return err
		}
	}

	if err := db.Create(&securitySetting).Error; err != nil {
		slog.ErrorContext(db.Statement.Context, "Failed to create security settings", "tenant_id", tenantID, "error", err)
		return err
	}

	slog.InfoContext(db.Statement.Context, "Security settings seeded", "tenant_id", tenantID)
	return nil
}
