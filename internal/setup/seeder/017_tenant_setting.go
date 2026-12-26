package seeder

import (
	"errors"
	"log/slog"

	model "github.com/maintainerd/maintainerd-auth/internal/tenant"
	"gorm.io/gorm"
)

func SeedTenantSettings(db *gorm.DB, tenantID int64) error {
	var existing model.TenantSetting
	err := db.Where("tenant_id = ?", tenantID).First(&existing).Error
	if err == nil {
		slog.InfoContext(db.Statement.Context, "TenantSettings already exist, skipping", "tenant_id", tenantID)
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.ErrorContext(db.Statement.Context, "Error checking TenantSettings", "error", err)
		return err
	}

	setting := model.NewDefaultTenantSetting(tenantID)
	if err := db.Create(&setting).Error; err != nil {
		slog.ErrorContext(db.Statement.Context, "Failed to seed TenantSettings", "error", err)
		return err
	}

	slog.InfoContext(db.Statement.Context, "TenantSettings seeded", "tenant_id", tenantID)
	return nil
}
