package auditlog

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

const (
	// DefaultHistoryRetentionDays applies when a tenant has no
	// audit_config.retention_days (same 12-month default as auth events).
	DefaultHistoryRetentionDays = 365
	// DefaultHistoryRetentionInterval is how often the history retention runs.
	DefaultHistoryRetentionInterval = 24 * time.Hour
)

// historyTable is one append-only table aged out by the tenant's audit
// retention. guc names the trigger exemption the delete must set ("" when the
// table has no immutability trigger).
type historyTable struct {
	table, pk, timeColumn, guc string
}

// historyTables is the retention registry for audit/history tables (DAT-010).
// auth_events (authevent), the outbox and delivery history (event) and the
// ephemeral OAuth/session rows (oauth cleanup runner) have their own jobs; a
// new append-only table belongs here.
var historyTables = []historyTable{
	{"management_audit_log", "management_audit_log_id", "created_at", "maintainerd.allow_management_audit_log_delete"},
	{"security_settings_audit", "security_settings_audit_id", "created_at", ""},
	{"oauth_token_exchanges", "oauth_token_exchange_id", "created_at", "maintainerd.allow_oauth_token_exchange_delete"},
	{"policy_version_history", "policy_version_history_id", "snapshot_at", "maintainerd.allow_policy_version_history_delete"},
}

// PurgeExpiredHistory deletes history rows older than their tenant's
// tenant_settings.audit_config.retention_days (defaultDays when unset, never
// below one day), in bounded batches, one short transaction per batch.
func PurgeExpiredHistory(ctx context.Context, db *gorm.DB, now time.Time, defaultDays int) (int64, error) {
	var total int64
	for _, h := range historyTables {
		// #nosec G201 -- table/column names come from the constant registry above.
		query := fmt.Sprintf(`DELETE FROM %[1]s WHERE %[2]s IN (
			SELECT t.%[2]s FROM %[1]s t
			LEFT JOIN tenant_settings ts ON ts.tenant_id = t.tenant_id
			WHERE t.%[3]s < ?::timestamptz - GREATEST(COALESCE(
				CASE WHEN ts.audit_config->>'retention_days' ~ '^[0-9]{1,5}$'
					THEN (ts.audit_config->>'retention_days')::integer END, ?), 1) * INTERVAL '1 day'
			LIMIT ?)`, h.table, h.pk, h.timeColumn)
		for {
			var n int64
			err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				if h.guc != "" {
					if err := tx.Exec("SELECT set_config(?, 'retention', true)", h.guc).Error; err != nil {
						return err
					}
				}
				res := tx.Exec(query, now, defaultDays, database.CleanupBatchSize)
				n = res.RowsAffected
				return res.Error
			})
			if err != nil {
				return total, fmt.Errorf("%s retention: %w", h.table, err)
			}
			total += n
			if n < int64(database.CleanupBatchSize) {
				break
			}
		}
	}
	return total, nil
}

// StartHistoryRetentionRunner runs PurgeExpiredHistory every interval until ctx
// is cancelled, on one replica at a time (PLT-035).
func StartHistoryRetentionRunner(ctx context.Context, lock database.JobLock, db *gorm.DB, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultHistoryRetentionInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			lock.Run(ctx, "history retention", func() {
				n, err := PurgeExpiredHistory(ctx, db, time.Now().UTC(), DefaultHistoryRetentionDays)
				if err != nil {
					slog.ErrorContext(ctx, "history retention failed", "error", err)
				} else if n > 0 {
					slog.InfoContext(ctx, "history retention: deleted expired rows", "count", n)
				}
			})
		}
	}
}
