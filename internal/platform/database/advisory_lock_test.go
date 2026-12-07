package database

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// A periodic job runs on one replica: the loser of pg_try_advisory_lock skips
// the work, the winner runs it and unlocks on the same connection (DAT-008).
func TestRunExclusive(t *testing.T) {
	open := func(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db, mock
	}

	t.Run("lock held elsewhere skips the job", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT pg_try_advisory_lock\(\$1\)`).WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"pg_try_advisory_lock"}).AddRow(false))
		ran := false
		ok, err := RunExclusive(context.Background(), db, 42, func() { ran = true })
		require.NoError(t, err)
		assert.False(t, ok)
		assert.False(t, ran)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("winner runs the job and unlocks", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT pg_try_advisory_lock\(\$1\)`).WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"pg_try_advisory_lock"}).AddRow(true))
		mock.ExpectExec(`SELECT pg_advisory_unlock\(\$1\)`).WithArgs(int64(42)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		ran := false
		ok, err := RunExclusive(context.Background(), db, 42, func() { ran = true })
		require.NoError(t, err)
		assert.True(t, ok)
		assert.True(t, ran)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// Run hands the job to the lock and swallows a held lock or a lock failure:
// the next tick tries again (PLT-035).
func TestJobLockRun(t *testing.T) {
	for name, tc := range map[string]struct {
		ran     bool
		err     error
		wantRun bool
	}{
		"winner runs":      {ran: true, wantRun: true},
		"held elsewhere":   {},
		"lock query fails": {err: assert.AnError},
	} {
		t.Run(name, func(t *testing.T) {
			ran := false
			lock := JobLock(func(_ context.Context, fn func()) (bool, error) {
				if tc.ran {
					fn()
				}
				return tc.ran, tc.err
			})
			lock.Run(context.Background(), "job", func() { ran = true })
			assert.Equal(t, tc.wantRun, ran)
		})
	}
}

// NewJobLock takes the advisory lock on its own key.
func TestNewJobLock(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT pg_try_advisory_lock\(\$1\)`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"pg_try_advisory_lock"}).AddRow(false))

	ran, err := NewJobLock(db, 7)(context.Background(), func() { t.Fatal("ran without the lock") })
	require.NoError(t, err)
	assert.False(t, ran)
	assert.NoError(t, mock.ExpectationsWereMet())
}
