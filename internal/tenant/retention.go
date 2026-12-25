package tenant

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

const (
	DefaultTenantRetentionPeriod   = 30 * 24 * time.Hour
	DefaultTenantRetentionInterval = 24 * time.Hour
)

// RetentionPurger is what the tenant retention runner needs; the runner takes
// it instead of a *gorm.DB (ARC-014).
type RetentionPurger interface {
	// ExpiredTenantIDs lists the non-system tenants soft-deleted before cutoff.
	ExpiredTenantIDs(ctx context.Context, cutoff time.Time) ([]int64, error)
	// PurgeTenant hard-deletes one tenant, cascading to its tenant-scoped rows.
	PurgeTenant(ctx context.Context, tenantID int64) error
	// PruneSlugHistory frees the slugs released before releasedBefore.
	PruneSlugHistory(ctx context.Context, releasedBefore time.Time) error
}

// StartRetentionRunner purges expired tenants at start and on every interval
// until ctx is cancelled, on one replica at a time (PLT-035).
func StartRetentionRunner(ctx context.Context, lock database.JobLock, purger RetentionPurger, retentionPeriod, interval time.Duration) {
	if purger == nil {
		return
	}
	if retentionPeriod <= 0 {
		retentionPeriod = DefaultTenantRetentionPeriod
	}
	if interval <= 0 {
		interval = DefaultTenantRetentionInterval
	}

	run := func() {
		lock.Run(ctx, "tenant retention", func() { runTenantRetention(ctx, purger, retentionPeriod) })
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	runTenantRetentionLoop(ctx, run, ticker.C)
}

func runTenantRetentionLoop(ctx context.Context, run func(), ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			run()
		}
	}
}

func runTenantRetention(ctx context.Context, purger RetentionPurger, retentionPeriod time.Duration) {
	cutoff := time.Now().Add(-retentionPeriod)

	// Each tenant gets its own transaction so one that cannot be purged does not
	// keep every other expired tenant (and its users' PII) forever (DAT-006).
	ids, err := purger.ExpiredTenantIDs(ctx, cutoff)
	if err != nil {
		slog.ErrorContext(ctx, "tenant retention purge failed", "error", err)
		return
	}
	var purged int
	for _, id := range ids {
		if err := purger.PurgeTenant(ctx, id); err != nil {
			slog.ErrorContext(ctx, "tenant retention purge failed", "tenant_id", id, "error", err)
			continue
		}
		purged++
	}
	if purged > 0 {
		slog.InfoContext(ctx, "tenant retention purged deleted tenants", "count", purged)
	}
	// Released slugs past their reservation are free again (MTN-018).
	if err := purger.PruneSlugHistory(ctx, time.Now().Add(-SlugReservationPeriod)); err != nil {
		slog.ErrorContext(ctx, "tenant slug history prune failed", "error", err)
	}
}

// RetentionStore is the database side of tenant retention. The composition
// root builds it from the pool and hands it to the runner as a RetentionPurger.
type RetentionStore struct {
	db *gorm.DB
}

// NewRetentionStore returns a RetentionStore over db.
func NewRetentionStore(db *gorm.DB) *RetentionStore {
	return &RetentionStore{db: db}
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

func (s *RetentionStore) ExpiredTenantIDs(ctx context.Context, cutoff time.Time) ([]int64, error) {
	var ids []int64
	err := s.db.WithContext(ctx).Unscoped().Model(&Tenant{}).
		Where("deleted_at IS NOT NULL AND deleted_at < ? AND is_system = false", cutoff).
		Pluck("tenant_id", &ids).Error
	return ids, err
}

// PurgeTenant hard-deletes the tenant row, which cascades ON DELETE to every
// tenant-scoped table, including the append-only ones whose triggers block it
// unless the purge GUCs are set in the same transaction.
func (s *RetentionStore) PurgeTenant(ctx context.Context, tenantID int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, guc := range purgeGUCs {
			if err := tx.Exec("SELECT set_config(?, 'tenant_delete', true)", guc).Error; err != nil {
				return err
			}
		}
		return tx.Unscoped().Where("tenant_id = ? AND is_system = false", tenantID).Delete(&Tenant{}).Error
	})
}

func (s *RetentionStore) PruneSlugHistory(ctx context.Context, releasedBefore time.Time) error {
	return s.db.WithContext(ctx).Exec(`DELETE FROM tenant_slug_history WHERE released_at < ?`, releasedBefore).Error
}
