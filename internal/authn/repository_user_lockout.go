package authn

import (
	"context"
	"errors"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// userLockoutRepository deliberately ignores any transaction in ctx: a failed
// attempt must be counted even when the caller's transaction rolls back.
type userLockoutRepository struct {
	db    *gorm.DB
	clock clock.Clock
}

// NewUserLockoutRepository builds the lockout repository; clk (nil: the wall
// clock) decides lock windows and expiry.
func NewUserLockoutRepository(db *gorm.DB, clk clock.Clock) UserLockoutRepository {
	return &userLockoutRepository{db: db, clock: clk}
}

// IsLocked reports whether the identifier is currently locked. Two lock states
// count: a permanent lock (auto_unlock=false) and a timed lock whose expiry is
// still in the future.
func (r *userLockoutRepository) LockStatus(ctx context.Context, tenantID int64, identifier string) (LockStatus, error) {
	var lockout UserLockout
	err := r.db.WithContext(ctx).
		Where("identifier = ?", identifier).Scopes(database.TenantScope(tenantID)).
		First(&lockout).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return LockStatus{}, nil
	}
	if err != nil {
		return LockStatus{}, err
	}
	if !lockout.isCurrentlyLocked(clock.Now(r.clock)) {
		return LockStatus{}, nil
	}
	if lockout.Locked {
		return LockStatus{Locked: true}, nil
	}
	return LockStatus{Locked: true, Until: lockout.LockedUntil}, nil
}

func (l *UserLockout) isCurrentlyLocked(now time.Time) bool {
	if l.Locked {
		return true
	}
	return l.LockedUntil != nil && l.LockedUntil.After(now)
}

// RecordFailure records one failed attempt and applies the lockout policy.
//
// The whole read-modify-write runs inside a transaction with the row locked
// FOR UPDATE, so concurrent failed logins for the same identifier cannot lose
// increments and slip past max_failed_attempts (the previous read-then-Save had
// exactly that race). An INSERT ... ON CONFLICT DO NOTHING guarantees the row
// exists before it is locked, without failing when two requests race to create.
//
// It honors every lockout-policy field the old UpsertOnFailure ignored:
//   - observation_window: failures older than the window start a fresh count.
//   - progressive_lockout: each lock escalates the level; duration = level*base
//     capped at max_lockout_duration; the level resets after progression_reset.
//   - auto_unlock=false: a permanent lock (no expiry) instead of a timed one.
func (r *userLockoutRepository) RecordFailure(ctx context.Context, tenantID int64, identifier, ip string, rules LockoutRules) (LockoutResult, error) {
	var result LockoutResult
	txErr := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Ensure the row exists so the FOR UPDATE lock below has something to
		// grab, race-free.
		seed := UserLockout{TenantID: tenantID, Identifier: identifier}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return err
		}

		var lockout UserLockout
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("identifier = ?", identifier).Scopes(database.TenantScope(tenantID)).
			First(&lockout).Error; err != nil {
			return err
		}

		now := clock.Now(r.clock)
		wasLocked := lockout.isCurrentlyLocked(now)

		lockout.FailedCount = nextFailedCount(lockout.FailedCount, lockout.LastFailedAt, now, rules.ObservationWindow)
		lockout.LastFailedAt = &now
		if ip != "" {
			lockout.IPAddress = &ip
		}

		if rules.MaxAttempts > 0 && lockout.FailedCount >= rules.MaxAttempts {
			applyLockout(&lockout, now, rules)
			result.JustLocked = !wasLocked
		}

		if err := tx.Save(&lockout).Error; err != nil {
			return err
		}
		result.Locked = lockout.isCurrentlyLocked(now)
		return nil
	})
	return result, txErr
}

// nextFailedCount returns the failure count after this attempt, honoring the
// observation window: a failure arriving after the window has elapsed since the
// previous one begins a fresh count rather than adding to a stale one. Without
// this the count only ever grew, so once a user was locked every later failure
// re-locked them forever (the fix for the observation_window dead-config bug).
func nextFailedCount(current int, lastFailedAt *time.Time, now time.Time, window time.Duration) int {
	if window > 0 && lastFailedAt != nil && now.Sub(*lastFailedAt) > window {
		return 1
	}
	return current + 1
}

// applyLockout mutates the row to reflect a fresh lock, computing the escalated
// duration for progressive policies and choosing a permanent vs timed lock.
func applyLockout(lockout *UserLockout, now time.Time, rules LockoutRules) {
	level := 1
	if rules.Progressive {
		// The tier resets once progression_reset has elapsed since the last
		// lock; ProgressionReset<=0 means it never resets (always escalates),
		// mirroring the original Redis behavior which fell back to the
		// observation window and then to "no expiry".
		resetAfter := rules.ProgressionReset
		if resetAfter <= 0 {
			resetAfter = rules.ObservationWindow
		}
		escalate := lockout.LastLockedAt != nil &&
			(resetAfter <= 0 || now.Sub(*lockout.LastLockedAt) <= resetAfter)
		if escalate {
			level = lockout.LockoutLevel + 1
		}
	}
	lockout.LockoutLevel = level
	lockout.LastLockedAt = &now

	if !rules.AutoUnlock {
		// Permanent lock: only an admin ClearLockout releases it.
		lockout.Locked = true
		lockout.LockedUntil = nil
		return
	}

	duration := rules.BaseDuration
	if rules.Progressive {
		duration = time.Duration(level) * rules.BaseDuration
		if rules.MaxDuration > 0 && duration > rules.MaxDuration {
			duration = rules.MaxDuration
		}
	}
	until := now.Add(duration)
	lockout.Locked = false
	lockout.LockedUntil = &until
}

// ClearLockout fully releases an identifier: the failure count, both lock
// states, and the escalation level. Used on successful login (when the policy
// resets on success) and by an admin unlock.
func (r *userLockoutRepository) ClearLockout(ctx context.Context, tenantID int64, identifier string) error {
	return r.db.WithContext(ctx).
		Model(&UserLockout{}).
		Where("identifier = ?", identifier).Scopes(database.TenantScope(tenantID)).
		Updates(map[string]any{
			"failed_count":   0,
			"locked_until":   nil,
			"locked":         false,
			"lockout_level":  0,
			"last_locked_at": nil,
			"last_failed_at": nil,
		}).Error
}

// StaleLockoutAge is how long an unlocked user_lockouts row may sit idle before
// the cleanup runner deletes it; far beyond any failure window or progression
// reset.
const StaleLockoutAge = 30 * 24 * time.Hour

// DeleteStale hard-deletes rows that are not locked (permanently or by a
// running timed lock) and were last written before the cutoff. Permanent locks
// stay for an admin; recent rows keep their failure window and escalation level.
func (r *userLockoutRepository) DeleteStale(ctx context.Context, before time.Time) (int64, error) {
	return database.DeleteInBatches(r.db.WithContext(ctx), &UserLockout{}, "user_lockout_id", database.CleanupBatchSize,
		"locked = false AND (locked_until IS NULL OR locked_until < ?) AND updated_at < ?", before, before)
}

// ResetExpiredLockouts clears timed locks whose expiry has passed. Permanent
// locks (auto_unlock=false) are deliberately left for an admin to release.
func (r *userLockoutRepository) ResetExpiredLockouts(ctx context.Context) (int64, error) {
	result := r.db.WithContext(ctx).
		Model(&UserLockout{}).
		Where("locked = false AND locked_until IS NOT NULL AND locked_until < ?", clock.Now(r.clock)).
		Updates(map[string]any{
			"failed_count":   0,
			"locked_until":   nil,
			"last_failed_at": nil,
		})
	return result.RowsAffected, result.Error
}
