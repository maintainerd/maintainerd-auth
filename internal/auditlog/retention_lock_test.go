package auditlog

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// The history purge runs only under its lock: the winner reaches the
// database, a replica that loses the lock does not (PLT-035).
func TestStartHistoryRetentionRunner_RunsUnderTheLock(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	run := func(lock database.JobLock) {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		var ticks atomic.Int32
		counted := database.JobLock(func(ctx context.Context, fn func()) (bool, error) {
			defer ticks.Add(1)
			return lock(ctx, fn)
		})
		go func() { StartHistoryRetentionRunner(ctx, counted, db, time.Millisecond); close(done) }()
		require.Eventually(t, func() bool { return ticks.Load() >= 1 }, 5*time.Second, time.Millisecond)
		cancel()
		<-done
	}

	// Held elsewhere: no statement reaches the database.
	run(func(context.Context, func()) (bool, error) { return false, nil })
	require.NoError(t, mock.ExpectationsWereMet())

	// Won: the purge starts its first batch transaction.
	mock.ExpectBegin().WillReturnError(assert.AnError)
	once := atomic.Bool{}
	run(func(_ context.Context, fn func()) (bool, error) {
		if once.CompareAndSwap(false, true) {
			fn()
		}
		return true, nil
	})
	assert.NoError(t, mock.ExpectationsWereMet())

	// Won with rows to delete: each table's batch runs and commits.
	for _, h := range historyTables {
		mock.ExpectBegin()
		if h.guc != "" {
			mock.ExpectExec(`SELECT set_config`).WillReturnResult(sqlmock.NewResult(0, 0))
		}
		mock.ExpectExec(`DELETE FROM ` + h.table).WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
	}
	once.Store(false)
	run(func(_ context.Context, fn func()) (bool, error) {
		if once.CompareAndSwap(false, true) {
			fn()
		}
		return true, nil
	})
	assert.NoError(t, mock.ExpectationsWereMet())

	// The zero interval falls back to the default and still stops on ctx.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	StartHistoryRetentionRunner(ctx, nil, db, 0)
}
