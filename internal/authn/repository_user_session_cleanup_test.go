package authn

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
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

// The brokered-session read behind upstream back-channel logout (TOK-015):
// tenant-scoped, live rows of one provider, by upstream sid or else by user.
func TestUserSessionRepository_FindLiveBrokered(t *testing.T) {
	sessionUUID := uuid.New()
	t.Run("by upstream session id", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT user_id, user_session_uuid FROM "user_sessions" WHERE \(identity_provider_id = \$1 AND revoked_at IS NULL\) AND idp_session_id = \$2 AND tenant_id = \$3$`).
			WithArgs(int64(2), "upstream-sid", int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_session_uuid"}).AddRow(int64(30), sessionUUID))
		got, err := NewUserSessionRepository(db).FindLiveBrokered(context.Background(), 1, 2, "upstream-sid", 0)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, int64(30), got[0].UserID)
		assert.Equal(t, sessionUUID, got[0].UserSessionUUID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("by user without an upstream session id", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT user_id, user_session_uuid FROM "user_sessions" WHERE \(identity_provider_id = \$1 AND revoked_at IS NULL\) AND user_id = \$2 AND tenant_id = \$3$`).
			WithArgs(int64(2), int64(30), int64(1)).
			WillReturnError(assert.AnError)
		_, err := NewUserSessionRepository(db).FindLiveBrokered(context.Background(), 1, 2, "", 30)
		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
