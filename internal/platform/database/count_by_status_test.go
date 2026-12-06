package database

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestCountByStatus(t *testing.T) {
	open := func(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		t.Cleanup(func() { _ = sqlDB.Close() })
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
		require.NoError(t, err)
		return db, mock
	}

	t.Run("empty status counts every row", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "things" WHERE tenant_id = \$1$`).
			WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
		n, err := CountByStatus(db.Table("things").Where("tenant_id = ?", 7), "status", "")
		require.NoError(t, err)
		assert.Equal(t, int64(5), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("status filters on the given column", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "things" WHERE tenant_id = \$1 AND things.status = \$2$`).
			WithArgs(7, "active").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		n, err := CountByStatus(db.Table("things").Where("tenant_id = ?", 7), "things.status", "active")
		require.NoError(t, err)
		assert.Equal(t, int64(3), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error is returned", func(t *testing.T) {
		db, mock := open(t)
		mock.ExpectQuery(`SELECT count`).WillReturnError(errors.New("boom"))
		_, err := CountByStatus(db.Table("things"), "status", "active")
		require.Error(t, err)
	})
}
