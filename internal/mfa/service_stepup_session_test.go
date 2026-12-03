package mfa

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// UIX-103: a step-up raises the browser session row that OAuth codes read
// acr/amr/auth_time from, so an authorize request asking acr_values=2 gets an
// ID token that says acr 2 after the hosted login's step-up.
func TestMFAService_ElevateSession(t *testing.T) {
	db, mock := newMockGormDB(t)
	sid := uuid.New()
	mock.ExpectExec(`UPDATE user_sessions SET acr = .*auth_time = .*amr = .*WHERE user_session_uuid = .* AND user_id = .* AND revoked_at IS NULL`).
		WithArgs("2", sqlmock.AnyArg(), pq.StringArray{"otp"}, sid, int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	(&mfaService{db: db}).elevateSession(t.Context(), 7, sid.String(), []string{"otp"})

	require.NoError(t, mock.ExpectationsWereMet())
}

// A token with no session id (non-browser caller) has nothing to raise.
func TestMFAService_ElevateSession_NoSession(t *testing.T) {
	db, mock := newMockGormDB(t)
	(&mfaService{db: db}).elevateSession(t.Context(), 7, "", []string{"otp"})
	require.NoError(t, mock.ExpectationsWereMet())
}
