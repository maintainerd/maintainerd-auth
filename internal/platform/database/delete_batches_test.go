package database

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type softRow struct {
	RowID     int64 `gorm:"column:row_id;primaryKey"`
	ExpiresAt time.Time
	DeletedAt gorm.DeletedAt
}

func (softRow) TableName() string { return "rows" }

// Each statement is bounded by a key subquery (Postgres ignores LIMIT on a
// DELETE), it is a hard delete even for a soft-delete model, and the loop stops
// on the first short batch (DAT-008).
func TestDeleteInBatches(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	stmt := `DELETE FROM "rows" WHERE row_id IN \(SELECT "row_id" FROM "rows" WHERE expires_at < \$1 LIMIT \$2\)`
	for _, n := range []int64{2, 2, 1} {
		mock.ExpectBegin()
		mock.ExpectExec(stmt).WithArgs(sqlmock.AnyArg(), 2).WillReturnResult(sqlmock.NewResult(0, n))
		mock.ExpectCommit()
	}

	total, err := DeleteInBatches(db, &softRow{}, "row_id", 2, "expires_at < ?", time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(5), total)
	assert.NoError(t, mock.ExpectationsWereMet())
}
