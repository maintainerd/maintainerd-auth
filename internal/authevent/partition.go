package authevent

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// partitionMonthsAhead is how many months after the current one are kept
// pre-created, so a process that was down across month ends still has room.
const partitionMonthsAhead = 2

// partitionsToEnsure returns the first day (UTC) of the current month and the
// next partitionMonthsAhead months. It builds dates from year/month directly:
// time.AddDate(0, 1, 0) on 29-31 January lands in March and skipped February,
// and local time disagreed with the UTC bounds at month edges (PLT-023).
func partitionsToEnsure(now time.Time) []time.Time {
	now = now.UTC()
	months := make([]time.Time, 0, partitionMonthsAhead+1)
	for i := 0; i <= partitionMonthsAhead; i++ {
		months = append(months, time.Date(now.Year(), now.Month()+time.Month(i), 1, 0, 0, 0, 0, time.UTC))
	}
	return months
}

// PartitionStore manages auth_events' monthly partitions. The composition root
// builds it from the pool; the workers see it only through PartitionEnsurer and
// PartitionDropper, so none of them takes a *gorm.DB (ARC-014).
type PartitionStore struct {
	db *gorm.DB
}

// NewPartitionStore returns a PartitionStore over db. A nil db makes every
// method a no-op.
func NewPartitionStore(db *gorm.DB) *PartitionStore {
	return &PartitionStore{db: db}
}

// PartitionEnsurer is what the partition manager needs.
type PartitionEnsurer interface {
	EnsurePartitions(ctx context.Context) error
}

// PartitionDropper is what the retention runner needs to drop whole months.
type PartitionDropper interface {
	PartitionDropCutoff(ctx context.Context, now time.Time, retention time.Duration) (time.Time, error)
	DropExpiredPartitions(ctx context.Context, cutoff time.Time) (int64, error)
}

// EnsurePartitions creates the auth_events partitions for the current month and
// the next partitionMonthsAhead months when missing. auth_events has no DEFAULT
// partition, so a missing current month makes every insert fail.
func (p *PartitionStore) EnsurePartitions(ctx context.Context) error {
	db := p.db
	if db == nil {
		return nil
	}
	for _, partStart := range partitionsToEnsure(time.Now()) {
		partName := partitionName(partStart)
		sql := fmt.Sprintf( // nosemgrep
			`CREATE TABLE IF NOT EXISTS %s PARTITION OF auth_events FOR VALUES FROM ('%s') TO ('%s')`,
			partName,
			partStart.Format("2006-01-02 15:04:05"),
			partStart.AddDate(0, 1, 0).Format("2006-01-02 15:04:05"),
		)
		if err := db.WithContext(ctx).Exec(sql).Error; err != nil {
			slog.ErrorContext(ctx, "partition manager: failed to create partition", "partition", partName, "error", err)
			return err
		}
	}
	return nil
}

// StartPartitionManager re-ensures the partitions on every tick until ctx is
// cancelled. It blocks; cmd/server runs EnsurePartitions once before serving,
// so the server never starts without the current month. One replica runs the
// DDL per tick (PLT-035).
func StartPartitionManager(ctx context.Context, lock database.JobLock, partitions PartitionEnsurer, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			lock.Run(ctx, "partition manager", func() {
				if err := partitions.EnsurePartitions(ctx); err != nil {
					slog.WarnContext(ctx, "partition manager: ensure failed", "error", err)
				}
			})
		}
	}
}

// DropExpiredPartitions drops partitions that are entirely before the given
// cutoff. Returns the total number of partitions dropped.
func (p *PartitionStore) DropExpiredPartitions(ctx context.Context, cutoff time.Time) (int64, error) {
	db := p.db
	if db == nil {
		return 0, nil
	}
	var partitions []string
	err := db.WithContext(ctx).Raw(`
		SELECT tablename
		FROM pg_tables
		WHERE schemaname = 'public'
		  AND tablename LIKE 'auth_events_y%m%'
		ORDER BY tablename
	`).Scan(&partitions).Error
	if err != nil {
		return 0, err
	}

	var dropped int64
	for _, partName := range partitions {
		partEnd, err := partitionEndDate(partName)
		if err != nil {
			slog.WarnContext(ctx, "partition manager: cannot parse partition name", "partition", partName, "error", err)
			continue
		}
		if partEnd.Before(cutoff) || partEnd.Equal(cutoff) {
			sql := fmt.Sprintf("DROP TABLE IF EXISTS %s", partName) // nosemgrep
			if err := db.WithContext(ctx).Exec(sql).Error; err != nil {
				return dropped, err
			}
			dropped++
			slog.InfoContext(ctx, "partition manager: dropped expired partition", "partition", partName)
		}
	}
	return dropped, nil
}

// PartitionDropCutoff is now minus the longest retention any tenant configured
// (audit_config.retention_days), and never less than the default retention.
func (p *PartitionStore) PartitionDropCutoff(ctx context.Context, now time.Time, retention time.Duration) (time.Time, error) {
	var maxDays int64
	if p.db != nil {
		if err := p.db.WithContext(ctx).Raw(`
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

func partitionName(t time.Time) string {
	return fmt.Sprintf("auth_events_y%04dm%02d", t.Year(), t.Month())
}

func partitionEndDate(name string) (time.Time, error) {
	var y, m int
	_, err := fmt.Sscanf(name, "auth_events_y%04dm%02d", &y, &m)
	if err != nil {
		return time.Time{}, err
	}
	end := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	return end, nil
}
