package oauth

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The participants of a session are the clients holding a code or a refresh
// token minted from it; the rows are oauth's own, the client rules are not.
func TestSessionParticipantRepository(t *testing.T) {
	cols := []string{"client_id", "user_id", "user_session_uuid"}
	sid := uuid.New()

	t.Run("by session reads both tables for that session", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`FROM oauth_refresh_tokens WHERE user_session_uuid = .* UNION .*FROM oauth_authorization_codes WHERE user_session_uuid = `).
			WithArgs(sid, sid).
			WillReturnRows(sqlmock.NewRows(cols).AddRow(int64(10), int64(1), sid))
		got, err := NewSessionParticipantRepository(db).FindBySession(context.Background(), sid)
		require.NoError(t, err)
		assert.Equal(t, []SessionParticipant{{ClientID: 10, UserID: 1, SessionUUID: sid}}, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("by user reads the user's sessions that have one", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`FROM oauth_refresh_tokens WHERE user_id = .* AND user_session_uuid IS NOT NULL UNION .*FROM oauth_authorization_codes WHERE user_id = .* AND user_session_uuid IS NOT NULL`).
			WithArgs(int64(7), int64(7)).
			WillReturnRows(sqlmock.NewRows(cols).AddRow(int64(10), int64(7), sid).AddRow(int64(11), int64(7), uuid.New()))
		got, err := NewSessionParticipantRepository(db).FindByUser(context.Background(), 7)
		require.NoError(t, err)
		assert.Len(t, got, 2)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a read error is returned", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`oauth_refresh_tokens`).WillReturnError(errors.New("db down"))
		_, err := NewSessionParticipantRepository(db).FindBySession(context.Background(), sid)
		assert.Error(t, err)
	})
}
