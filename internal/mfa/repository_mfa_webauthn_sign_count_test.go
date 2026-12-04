package mfa

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-005: the counter write is the single-use guard, so a concurrent assertion
// that lost the race (no row advanced) must fail, not succeed silently.
func TestUserMFAWebAuthnCredentialRepository_UpdateSignCount_Guarded(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "user_mfa_webauthn_credentials" SET .* WHERE credential_id = \$\d+ AND \(sign_count < \$\d+ OR \(sign_count = 0 AND \$\d+ = 0\)\)`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	err := NewUserMFAWebAuthnCredentialRepository(db).UpdateSignCount(context.Background(), 1, 5)
	require.Error(t, err)
	var unauthorized *apperror.UnauthorizedError
	assert.ErrorAs(t, err, &unauthorized)
	assertExpectationsMet(t, mock)
}
