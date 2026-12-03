package database

import (
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The tenant condition is applied when the statement runs, so it lands after
// every chained Where whatever the call order.
func TestTenantScope(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "rows" WHERE row_id = $1 AND tenant_id = $2 AND "rows"."deleted_at" IS NULL`)).
		WithArgs(1, int64(9)).WillReturnRows(sqlmock.NewRows([]string{"row_id"}))
	var rows []softRow
	require.NoError(t, db.Scopes(TenantScope(9)).Where("row_id = ?", 1).Find(&rows).Error)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "rows" WHERE rows.tenant_id = $1 AND "rows"."deleted_at" IS NULL`)).
		WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"row_id"}))
	require.NoError(t, db.Scopes(TenantScopeOn("rows", 9)).Find(&rows).Error)

	require.NoError(t, mock.ExpectationsWereMet())
}
