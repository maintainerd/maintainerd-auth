package authn

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-010: user_lockouts kept one row per identifier anyone typed, forever.
// Idle, unlocked rows are now deleted in batches; permanent and running timed
// locks stay.
func TestUserLockoutRepository_DeleteStale(t *testing.T) {
	db, mock := newMockGormDBRegex(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "user_lockouts" WHERE user_lockout_id IN \(SELECT "user_lockout_id" FROM "user_lockouts" WHERE locked = false AND \(locked_until IS NULL OR locked_until < \$1\) AND updated_at < \$2 LIMIT \$3\)`).
		WillReturnResult(sqlmock.NewResult(0, 5))
	mock.ExpectCommit()

	n, err := NewUserLockoutRepository(db, nil).DeleteStale(context.Background(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(5), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// DAT-010: expired link requests were only flipped to 'expired' and kept the
// upstream email and claims forever.
func TestAccountLinkRequestRepository_DeleteExpired(t *testing.T) {
	db, mock := newMockGormDBRegex(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "account_link_requests" WHERE account_link_request_id IN \(SELECT "account_link_request_id" FROM "account_link_requests" WHERE expires_at < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	n, err := NewAccountLinkRequestRepository(db).DeleteExpired(context.Background(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}
