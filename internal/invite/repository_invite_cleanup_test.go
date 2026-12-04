package invite

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Expired invites are hard-deleted in bounded batches; a soft delete left them
// in the table to be re-scanned on every cleanup tick (DAT-008).
func TestInviteRepository_DeleteExpired_HardDeletesInBatches(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "invites" WHERE invite_id IN \(SELECT "invite_id" FROM "invites" WHERE status = 'expired' OR expires_at < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()

	n, err := NewInviteRepository(db).DeleteExpired(context.Background(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}
