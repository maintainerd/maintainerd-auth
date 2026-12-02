package database

import (
	"context"

	"gorm.io/gorm"
)

// RunExclusive runs fn only if this process wins the session-level advisory
// lock key, so a periodic job runs on one replica at a time. The lock lives on
// one pinned connection (a pooled lock/unlock pair can land on two). It returns
// false without running fn when another holder has the lock.
func RunExclusive(ctx context.Context, db *gorm.DB, key int64, fn func()) (bool, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return false, err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()

	var acquired bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&acquired); err != nil {
		return false, err
	}
	if !acquired {
		return false, nil
	}
	// Unlock with a fresh context: a cancelled ctx must not leave the lock held
	// on a connection that goes back to the pool.
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", key) }()
	fn()
	return true, nil
}
