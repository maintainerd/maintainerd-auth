package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// UIX-103: the step-up UPDATE moved here from mfa (ARC-004 row 13) unchanged.
func TestUserSessionRepository_Elevate(t *testing.T) {
	sid := uuid.New()
	at := time.Now()

	t.Run("raises the user's live session", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectExec(`UPDATE user_sessions SET acr = .*auth_time = .*amr = .*WHERE user_session_uuid = .* AND user_id = .* AND revoked_at IS NULL`).
			WithArgs("2", at, pq.StringArray{"otp"}, sid, int64(7)).
			WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, NewUserSessionRepository(db).Elevate(context.Background(), 7, sid, "2", at, []string{"otp"}))
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("database error is returned", func(t *testing.T) {
		db, mock := newMockGormDBRegex(t)
		mock.ExpectExec(`UPDATE user_sessions`).WillReturnError(errors.New("db down"))
		require.Error(t, NewUserSessionRepository(db).Elevate(context.Background(), 7, sid, "2", at, nil))
	})
}

type elevateRecorder struct {
	UserSessionRepository
	calls  int
	userID int64
	sid    uuid.UUID
	acr    string
	amr    []string
	err    error
}

func (r *elevateRecorder) Elevate(_ context.Context, userID int64, sid uuid.UUID, acr string, _ time.Time, amr []string) error {
	r.calls++
	r.userID, r.sid, r.acr, r.amr = userID, sid, acr, amr
	return r.err
}

func TestSessionElevationService_ElevateSession(t *testing.T) {
	sid := uuid.New()

	t.Run("passes the step-up to the session repository", func(t *testing.T) {
		repo := &elevateRecorder{}
		require.NoError(t, NewSessionElevationService(repo).ElevateSession(context.Background(), 7, sid, "2", time.Now(), []string{"otp"}))
		assert.Equal(t, 1, repo.calls)
		assert.Equal(t, int64(7), repo.userID)
		assert.Equal(t, sid, repo.sid)
		assert.Equal(t, "2", repo.acr)
		assert.Equal(t, []string{"otp"}, repo.amr)
	})

	t.Run("a nil session uuid touches nothing", func(t *testing.T) {
		repo := &elevateRecorder{}
		require.NoError(t, NewSessionElevationService(repo).ElevateSession(context.Background(), 7, uuid.Nil, "2", time.Now(), nil))
		assert.Zero(t, repo.calls)
	})

	t.Run("a repository error is returned", func(t *testing.T) {
		repo := &elevateRecorder{err: errors.New("db down")}
		require.Error(t, NewSessionElevationService(repo).ElevateSession(context.Background(), 7, sid, "2", time.Now(), nil))
	})
}
