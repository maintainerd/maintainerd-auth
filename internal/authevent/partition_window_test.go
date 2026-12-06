package authevent

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PLT-023: the current month is always ensured (a restart in a later month
// used to leave it missing), and January 31 + 1 month is February, not March.
func TestPartitionsToEnsure(t *testing.T) {
	month := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC) }

	assert.Equal(t, []time.Time{month(2027, 1), month(2027, 2), month(2027, 3)},
		partitionsToEnsure(time.Date(2027, 1, 31, 23, 0, 0, 0, time.UTC)))
	assert.Equal(t, []time.Time{month(2026, 12), month(2027, 1), month(2027, 2)},
		partitionsToEnsure(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)))
	// 1 Feb 00:30 in UTC+2 is still 31 Jan in UTC: the bounds are UTC.
	east := time.FixedZone("UTC+2", 2*3600)
	assert.Equal(t, month(2027, 1), partitionsToEnsure(time.Date(2027, 2, 1, 0, 30, 0, 0, east))[0])
}

// PLT-009: partitions may be dropped only past the LONGEST tenant retention.
func TestPartitionDropCutoff_UsesLongestTenantRetention(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

	mock.ExpectQuery(`SELECT COALESCE\(MAX`).WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(3650))
	cutoff, err := NewPartitionStore(db).PartitionDropCutoff(context.Background(), now, DefaultRetentionPeriod)
	require.NoError(t, err)
	assert.Equal(t, now.Add(-3650*24*time.Hour), cutoff, "a 10-year tenant keeps its partitions")

	mock.ExpectQuery(`SELECT COALESCE\(MAX`).WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(90))
	cutoff, err = NewPartitionStore(db).PartitionDropCutoff(context.Background(), now, DefaultRetentionPeriod)
	require.NoError(t, err)
	assert.Equal(t, now.Add(-DefaultRetentionPeriod), cutoff, "never shorter than the default")
	assert.NoError(t, mock.ExpectationsWereMet())
}
