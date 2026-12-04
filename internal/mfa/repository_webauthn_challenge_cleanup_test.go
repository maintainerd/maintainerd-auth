package mfa

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-008: expired WebAuthn challenges are deleted in bounded batches.
func TestWebAuthnChallengeRepository_DeleteExpired_Batched(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "webauthn_challenges" WHERE webauthn_challenge_id IN \(SELECT "webauthn_challenge_id" FROM "webauthn_challenges" WHERE expires_at < \$1 LIMIT \$2\)`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	n, err := NewWebAuthnChallengeRepository(db).DeleteExpired(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assertExpectationsMet(t, mock)
}
