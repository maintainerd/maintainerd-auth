package user

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Expired trusted devices are hard-deleted in bounded batches; a soft delete
// left them in the table to be re-scanned on every cleanup tick (DAT-008).
func TestUserTrustedDeviceRepository_DeleteExpired_HardDeletesInBatches(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "user_trusted_devices" WHERE user_trusted_device_id IN \(SELECT "user_trusted_device_id" FROM "user_trusted_devices" WHERE trusted_until < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	n, err := NewUserTrustedDeviceRepository(db).DeleteExpired(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}
