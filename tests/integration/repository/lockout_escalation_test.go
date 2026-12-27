//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
)

type lockoutRow struct {
	FailedCount  int
	LockoutLevel int
	Locked       bool
	LockedUntil  *time.Time
}

func readLockout(t *testing.T, tenant int64, identifier string) lockoutRow {
	t.Helper()
	var r lockoutRow
	require.NoError(t, env.DB.Raw(`SELECT failed_count, lockout_level, locked, locked_until FROM user_lockouts
		WHERE tenant_id = ? AND identifier = ?`, tenant, identifier).Scan(&r).Error)
	return r
}

// expireLock moves a timed lock into the past, as if its duration had run out.
func expireLock(t *testing.T, tenant int64, identifier string) {
	t.Helper()
	require.NoError(t, env.DB.Exec(`UPDATE user_lockouts SET locked_until = now() - interval '1 second'
		WHERE tenant_id = ? AND identifier = ?`, tenant, identifier).Error)
}

// TestLockout_ProgressiveEscalationIsCapped (TST-001 case 9): on real rows,
// each lock inside the progression window raises the level and the duration
// is level × base, capped at max_lockout_duration.
func TestLockout_ProgressiveEscalationIsCapped(t *testing.T) {
	a := seedTenant(t)
	repo := authn.NewUserLockoutRepository(env.DB, nil)
	ctx := context.Background()
	rules := authn.LockoutRules{MaxAttempts: 2, BaseDuration: time.Minute, ObservationWindow: time.Hour,
		Progressive: true, MaxDuration: 3 * time.Minute, ProgressionReset: time.Hour, AutoUnlock: true}
	id := "esc-" + uuid.NewString()[:8]

	res, err := repo.RecordFailure(ctx, a.tenant, id, "", rules)
	require.NoError(t, err)
	require.False(t, res.Locked, "one failure is under the threshold")

	steps := []struct {
		level int
		want  time.Duration
	}{{1, time.Minute}, {2, 2 * time.Minute}, {3, 3 * time.Minute}, {4, 3 * time.Minute}}
	for _, s := range steps {
		before := time.Now()
		res, err := repo.RecordFailure(ctx, a.tenant, id, "", rules)
		require.NoError(t, err)
		require.True(t, res.Locked)
		assert.True(t, res.JustLocked, "level %d is a new lock", s.level)
		row := readLockout(t, a.tenant, id)
		assert.Equal(t, s.level, row.LockoutLevel)
		require.NotNil(t, row.LockedUntil)
		got := row.LockedUntil.Sub(before)
		assert.InDelta(t, s.want.Seconds(), got.Seconds(), 5, "level %d lasts %s (capped at 3m), got %s", s.level, s.want, got)
		assert.False(t, row.Locked, "a timed lock, not a permanent one")
		expireLock(t, a.tenant, id)
	}

	t.Run("the level resets once progression_reset has passed", func(t *testing.T) {
		require.NoError(t, env.DB.Exec(`UPDATE user_lockouts SET last_locked_at = now() - interval '2 hours'
			WHERE tenant_id = ? AND identifier = ?`, a.tenant, id).Error)
		_, err := repo.RecordFailure(ctx, a.tenant, id, "", rules)
		require.NoError(t, err)
		assert.Equal(t, 1, readLockout(t, a.tenant, id).LockoutLevel)
	})
}

// TestLockout_ResetExpiredLockoutsClearsOnlyExpired (TST-001 case 9): the
// sweeper clears timed locks whose expiry has passed, and leaves a running
// timed lock and a permanent (auto_unlock=false) lock alone.
func TestLockout_ResetExpiredLockoutsClearsOnlyExpired(t *testing.T) {
	a := seedTenant(t)
	repo := authn.NewUserLockoutRepository(env.DB, nil)
	ctx := context.Background()
	timed := authn.LockoutRules{MaxAttempts: 1, BaseDuration: 15 * time.Minute, ObservationWindow: time.Hour, AutoUnlock: true}
	permanent := timed
	permanent.AutoUnlock = false

	expired, running, perm := "exp-"+uuid.NewString()[:8], "run-"+uuid.NewString()[:8], "perm-"+uuid.NewString()[:8]
	for id, rules := range map[string]authn.LockoutRules{expired: timed, running: timed, perm: permanent} {
		res, err := repo.RecordFailure(ctx, a.tenant, id, "", rules)
		require.NoError(t, err)
		require.True(t, res.Locked, id)
	}
	expireLock(t, a.tenant, expired)
	// A permanent lock has no expiry; give it a past one too, to prove the
	// sweeper keys on locked = false and not on the timestamp alone.
	require.NoError(t, env.DB.Exec(`UPDATE user_lockouts SET locked_until = now() - interval '1 second'
		WHERE tenant_id = ? AND identifier = ?`, a.tenant, perm).Error)

	n, err := repo.ResetExpiredLockouts(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, n, int64(1))

	e := readLockout(t, a.tenant, expired)
	assert.Zero(t, e.FailedCount)
	assert.Nil(t, e.LockedUntil)
	assert.Equal(t, 1, e.LockoutLevel, "the escalation level survives the sweep (progression_reset decides it)")
	locked, err := repo.LockStatus(ctx, a.tenant, expired)
	require.NoError(t, err)
	assert.False(t, locked.Locked)

	r := readLockout(t, a.tenant, running)
	assert.Equal(t, 1, r.FailedCount)
	require.NotNil(t, r.LockedUntil)
	assert.True(t, r.LockedUntil.After(time.Now()))

	p := readLockout(t, a.tenant, perm)
	assert.True(t, p.Locked)
	locked, err = repo.LockStatus(ctx, a.tenant, perm)
	require.NoError(t, err)
	assert.True(t, locked.Locked, "only an admin releases a permanent lock")
}
