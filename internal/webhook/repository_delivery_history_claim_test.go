package webhook

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PLT-015: every replica runs a retrier. A plain SELECT handed the same due row
// to all of them, so each retry was POSTed N times and quarantine came N times
// sooner. The retry batch must be CLAIMED: locked with SKIP LOCKED and leased by
// pushing next_retry_time forward, in one statement.
func TestFindPendingRetries_ClaimsRows(t *testing.T) {
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	mock.ExpectQuery(`(?s)UPDATE webhook_delivery_history SET next_retry_time = .*FOR UPDATE SKIP LOCKED.*RETURNING \*`).
		WillReturnRows(sqlmock.NewRows([]string{"delivery_history_id", "final_status"}).AddRow(3, "pending"))

	rows, err := NewDeliveryHistoryRepository(db).FindPendingRetries(context.Background())
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, int64(3), rows[0].DeliveryHistoryID)
	assert.NoError(t, mock.ExpectationsWereMet())
}
