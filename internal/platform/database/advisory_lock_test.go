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
