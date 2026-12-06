package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"gorm.io/gorm"
)

// tenantSeederAdapter satisfies tenant.TenantSeeder, letting the tenant service
// run the per-tenant baseline seed inside its create transaction. It lives in
// the app layer because the tenant package cannot import internal/setup/seeder
// directly (the seeder imports tenant, which would be an import cycle).
type tenantSeederAdapter struct{ db *gorm.DB }

// SeedTenant joins the transaction ctx carries; without one it opens its own,
// so a seed is never half-applied.
func (a tenantSeederAdapter) SeedTenant(ctx context.Context, tenantID int64) error {
	return database.RunInTx(ctx, a.db, func(txCtx context.Context) error {
		return seeder.SeedTenant(database.Conn(txCtx, a.db), tenantID, config.AppVersion)
	})
}
