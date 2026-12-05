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

	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
)

// D2: include_total=false (pagination.WithoutTotal) skips the COUNT in both
// pagination helpers and reports pagination.TotalOmitted; the default counts.
func TestPagination_IncludeTotal(t *testing.T) {
	open := func(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db, mock
	}
	rows := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"row_id"}).AddRow(1).AddRow(2) }

	t.Run("default counts", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT count\(\*\)`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(12))
		mock.ExpectQuery(`SELECT \* FROM "rows"`).WillReturnRows(rows())
		got, err := PaginateQuery[softRow](db.WithContext(context.Background()).Model(&softRow{}), 1, 5)
		require.NoError(t, err)
		assert.Equal(t, int64(12), got.Total)
		assert.Equal(t, 3, got.TotalPages)
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("PaginateQuery skips the COUNT", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT \* FROM "rows"`).WillReturnRows(rows())
		got, err := PaginateQuery[softRow](db.WithContext(pagination.WithoutTotal(context.Background())).Model(&softRow{}), 1, 5)
		require.NoError(t, err)
		assert.Len(t, got.Data, 2)
		assert.Equal(t, int64(pagination.TotalOmitted), got.Total)
		assert.Equal(t, pagination.TotalOmitted, got.TotalPages)
		require.NoError(t, mock.ExpectationsWereMet(), "no COUNT reached the database")
	})
	t.Run("BaseRepository.Paginate skips the COUNT", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT \* FROM "rows"`).WillReturnRows(rows())
		got, err := NewBaseRepository[softRow](db, "row_uuid", "row_id").Paginate(pagination.WithoutTotal(context.Background()), nil, 1, 5)
		require.NoError(t, err)
		assert.Equal(t, int64(pagination.TotalOmitted), got.Total)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// TestBaseRepository_HonoursCancelledContext: the base CRUD runs its queries on
// the caller's context (DAT-012), so a cancelled request issues no statement
// and returns context.Canceled instead of finishing its database work.
func TestBaseRepository_HonoursCancelledContext(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	repo := NewBaseRepository[softRow](db, "row_uuid", "row_id")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repo.FindByID(ctx, 1)
	assert.ErrorIs(t, err, context.Canceled)
	_, err = repo.UpdateByID(ctx, 1, map[string]any{"expires_at": nil})
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorIs(t, repo.DeleteByID(ctx, 1), context.Canceled)
	require.NoError(t, mock.ExpectationsWereMet()) // no statement reached the database
}
