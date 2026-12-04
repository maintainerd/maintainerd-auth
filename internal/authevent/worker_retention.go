package authevent

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

const (
	// DefaultRetentionPeriod is the default maximum age for auth events.
	// PCI DSS 10.7.1 requires at least 12 months of audit trail history.
	DefaultRetentionPeriod = 365 * 24 * time.Hour

	// DefaultRetentionInterval is how often the retention job runs.
	DefaultRetentionInterval = 24 * time.Hour
)

// RetentionDeleter is the subset of AuthEventService that the retention runner
// needs. Defined here to avoid an import cycle (service ↔ runner).
type RetentionDeleter interface {
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

type auditConfigRetentionDeleter interface {
	DeleteExpiredByAuditConfig(ctx context.Context, now time.Time) (int64, error)
}

// StartRetentionRunner starts a background goroutine that periodically deletes
// auth events older than the configured retention period. It respects context
// cancellation for graceful shutdown.
func StartRetentionRunner(ctx context.Context, deleter RetentionDeleter, db *gorm.DB, retention, interval time.Duration) {
	if retention <= 0 {
		retention = DefaultRetentionPeriod
	}
	if interval <= 0 {
		interval = DefaultRetentionInterval
	}

	slog.Info("retention: starting auth event retention runner",
		"retention_days", int(retention.Hours()/24),
		"interval_hours", int(interval.Hours()),
	)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("retention: shutting down")
			return
		case <-ticker.C:
			now := time.Now().UTC()
			count, cutoff, err := deleteExpiredAuthEvents(ctx, deleter, now, retention)
			if err != nil {
				slog.Error("retention: failed to delete old auth events", "error", err)
			} else if count > 0 {
				slog.Info("retention: deleted old auth events",
					"count", count,
					"cutoff", cutoff.Format(time.RFC3339),
				)
			}

			// A partition is dropped only when every tenant's retention allows
			// it: a fixed global cutoff dropped the history of tenants that keep
			// events longer than the default (PLT-009).
			cutoffForPartitions, err := partitionDropCutoff(ctx, db, now, retention)
			if err != nil {
				slog.Error("retention: cannot read tenant retention; not dropping partitions", "error", err)
				continue
			}
			dropped, err := DropExpiredPartitions(ctx, db, cutoffForPartitions)
			if err != nil {
				slog.Error("retention: failed to drop expired partitions", "error", err)
			} else if dropped > 0 {
				slog.Info("retention: dropped expired partitions", "count", dropped)
			}
		}
	}
}

func deleteExpiredAuthEvents(ctx context.Context, deleter RetentionDeleter, now time.Time, retention time.Duration) (int64, time.Time, error) {
	if configured, ok := deleter.(auditConfigRetentionDeleter); ok {
		count, err := configured.DeleteExpiredByAuditConfig(ctx, now)
		return count, time.Time{}, err
	}

	cutoff := now.Add(-retention)
	count, err := deleter.DeleteOlderThan(ctx, cutoff)
	return count, cutoff, err
}

// partitionDropCutoff is now minus the longest retention any tenant configured
// (audit_config.retention_days), and never less than the default retention.
func partitionDropCutoff(ctx context.Context, db *gorm.DB, now time.Time, retention time.Duration) (time.Time, error) {
	var maxDays int64
	if db != nil {
		if err := db.WithContext(ctx).Raw(`
			SELECT COALESCE(MAX(CASE WHEN audit_config->>'retention_days' ~ '^[0-9]{1,5}$'
				THEN (audit_config->>'retention_days')::integer END), 0)
			FROM tenant_settings`).Scan(&maxDays).Error; err != nil {
			return time.Time{}, err
		}
	}
	if longest := time.Duration(maxDays) * 24 * time.Hour; longest > retention {
		retention = longest
	}
	return now.Add(-retention), nil
}
