package authn

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-008: session cleanup was one unbounded DELETE with an OR no index could
// serve. It is now two batched, index-backed hard deletes.
func TestUserSessionRepository_DeleteExpired_Batched(t *testing.T) {
	db, mock := newMockGormDBRegex(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "user_sessions" WHERE user_session_id IN \(SELECT "user_session_id" FROM "user_sessions" WHERE expires_at < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "user_sessions" WHERE user_session_id IN \(SELECT "user_session_id" FROM "user_sessions" WHERE revoked_at IS NOT NULL AND revoked_at < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	n, err := NewUserSessionRepository(db).DeleteExpired(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(5), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}
