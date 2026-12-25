package database

import (
	"context"
	"errors"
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

// DAT-024: CountCapped reads at most CountCap+1 rows, reports an exact total up
// to the cap and a capped lower bound past it, and honours include_total=false.
func TestCountCapped(t *testing.T) {
	open := func(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db, mock
	}
	count := func(n int64) *sqlmock.Rows { return sqlmock.NewRows([]string{"count"}).AddRow(n) }
	const sql = `SELECT count\(\*\) FROM \(SELECT 1 FROM "rows" WHERE .* LIMIT \$2\) AS capped`

	for _, c := range []struct {
		name     string
		counted  int64
		want     int64
		estimate bool
	}{
		{"small is exact", 42, 42, false},
		{"exactly the cap is exact", CountCap, CountCap, false},
		{"past the cap is a lower bound", CountCap + 1, CountCap, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, mock := open(t)
			mock.ExpectQuery(sql).WithArgs(sqlmock.AnyArg(), CountCap+1).WillReturnRows(count(c.counted))
			total, estimate, err := CountCapped(context.Background(), db.Model(&softRow{}).Where("row_id > ?", 0))
			require.NoError(t, err)
			assert.Equal(t, c.want, total)
			assert.Equal(t, c.estimate, estimate)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}

	// DAT-029: the filters belong to the subquery alone, and a dry run renders the
	// statement, which is how the load tier reads its plan.
	t.Run("a dry run renders the capped count", func(t *testing.T) {
		db, _ := open(t)
		var sent []string
		require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:sql", func(tx *gorm.DB) {
			if tx.Statement.Table != "rows" {
				sent = append(sent, tx.Statement.SQL.String())
			}
		}))
		_, _, err := CountCapped(context.Background(), db.Session(&gorm.Session{DryRun: true}).Model(&softRow{}).Where("row_id > ?", 0).Order("row_id"))
		require.NoError(t, err)
		require.Len(t, sent, 1)
		assert.Regexp(t, `^SELECT count\(\*\) FROM \(SELECT 1 FROM "rows" WHERE .* LIMIT \$2\) AS capped$`, sent[0])
	})

	t.Run("skipped when the caller opted out", func(t *testing.T) {
		db, mock := open(t)
		total, estimate, err := CountCapped(pagination.WithoutTotal(context.Background()), db.Model(&softRow{}))
		require.NoError(t, err)
		assert.EqualValues(t, pagination.TotalOmitted, total)
		assert.False(t, estimate)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("database error", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT count`).WillReturnError(errors.New("boom"))
		_, _, err := CountCapped(context.Background(), db.Model(&softRow{}))
		assert.Error(t, err)
	})
}
