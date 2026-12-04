package runner

import (
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"gorm.io/gorm"
)

var RunSeeders = runSeeders

func runSeeders(db *gorm.DB, appVersion string) error {
	return seeder.RunAll(db, appVersion)
}

// RefreshSystemBranding moves unedited system branding themes to the current
// defaults at startup (UIX-211); edited and tenant-created themes are kept.
var RefreshSystemBranding = seeder.RefreshSystemBranding
