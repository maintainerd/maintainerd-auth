package tenant

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

const (
	DefaultTenantRetentionPeriod   = 30 * 24 * time.Hour
	DefaultTenantRetentionInterval = 24 * time.Hour
)

func StartRetentionRunner(ctx context.Context, db *gorm.DB, retentionPeriod, interval time.Duration) {
	if db == nil {
		return
	}
	if retentionPeriod <= 0 {
		retentionPeriod = DefaultTenantRetentionPeriod
	}
	if interval <= 0 {
		interval = DefaultTenantRetentionInterval
	}

	runTenantRetention(ctx, db, retentionPeriod)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	runTenantRetentionLoop(ctx, db, retentionPeriod, ticker.C)
}

func runTenantRetentionLoop(ctx context.Context, db *gorm.DB, retentionPeriod time.Duration, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			runTenantRetention(ctx, db, retentionPeriod)
		}
	}
}

// purgeGUCs are the transaction-local flags that let a tenant purge cascade
// through the append-only tables' immutability triggers (migrations 010, 057,
// 060, 071). Missing one rolls the whole purge back.
var purgeGUCs = []string{
	"maintainerd.allow_auth_event_delete",
	"maintainerd.allow_management_audit_log_delete",
	"maintainerd.allow_policy_version_history_delete",
	"maintainerd.allow_oauth_token_exchange_delete",
}

func runTenantRetention(ctx context.Context, db *gorm.DB, retentionPeriod time.Duration) {
	cutoff := time.Now().Add(-retentionPeriod)

	// The physical purge hard-deletes the tenant row, which cascades ON DELETE to
	// every tenant-scoped table, including the append-only ones whose triggers
	// block it unless the purge GUCs are set. Each tenant gets its own
	// transaction so one that cannot be purged does not keep every other expired
	// tenant (and its users' PII) forever (DAT-006).
	var ids []int64
	if err := db.WithContext(ctx).Unscoped().Model(&Tenant{}).
		Where("deleted_at IS NOT NULL AND deleted_at < ? AND is_system = false", cutoff).
		Pluck("tenant_id", &ids).Error; err != nil {
		slog.Error("tenant retention purge failed", "error", err)
		return
	}
	var purged int
	for _, id := range ids {
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			for _, guc := range purgeGUCs {
				if err := tx.Exec("SELECT set_config(?, 'tenant_delete', true)", guc).Error; err != nil {
					return err
				}
			}
			return tx.Unscoped().Where("tenant_id = ? AND is_system = false", id).Delete(&Tenant{}).Error
		})
		if err != nil {
			slog.Error("tenant retention purge failed", "tenant_id", id, "error", err)
			continue
		}
		purged++
	}
	if purged > 0 {
		slog.Info("tenant retention purged deleted tenants", "count", purged)
	}
	// Released slugs past their reservation are free again (MTN-018).
	if err := db.WithContext(ctx).Exec(`DELETE FROM tenant_slug_history WHERE released_at < ?`,
		time.Now().Add(-SlugReservationPeriod)).Error; err != nil {
		slog.Error("tenant slug history prune failed", "error", err)
	}
}
