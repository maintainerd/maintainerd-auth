package notifier

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Expired OTPs are deleted in bounded batches; GORM drops LIMIT on a Postgres
// DELETE, so the old loop ran one statement over the whole table (DAT-008).
func TestUserOTPRepository_DeleteExpired_DeletesInBatches(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "user_otps" WHERE user_otp_id IN \(SELECT "user_otp_id" FROM "user_otps" WHERE expires_at < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectCommit()

	n, err := NewUserOTPRepository(db).DeleteExpired(context.Background(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(4), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}
