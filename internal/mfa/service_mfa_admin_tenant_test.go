package mfa

import (
	"errors"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-009 case 1 (M39b): an admin of tenant 1 must not reset the MFA of a user
// who belongs to tenant 2. Every factor store is wired to fail, so a missing
// tenant guard surfaces as a factor-deletion error instead of the 403.
func TestMFAService_AdminReset_CrossTenantRefused(t *testing.T) {
	newSvc := func(t *testing.T) *mfaService {
		db, mock := newMockGormDB(t)
		expectUserTenantIDLookup(mock, 2)
		t.Cleanup(func() { assertExpectationsMet(t, mock) })
		touched := errors.New("a factor store was touched across tenants")
		return &mfaService{
			db:                  db,
			userRepo:            &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID}},
			mfaTotpRepo:         &mockMFATOTPSecretRepo{disableErr: touched},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{deleteAllErr: touched},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{deleteAllErr: touched},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: &mockAuthEventService{},
		}
	}
	assertForbidden := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		var forbidden *apperror.ForbiddenError
		assert.ErrorAs(t, err, &forbidden)
		assert.Contains(t, err.Error(), "does not belong to your tenant")
	}

	t.Run("AdminResetMFA", func(t *testing.T) {
		assertForbidden(t, newSvc(t).AdminResetMFA(t.Context(), mfaTestUserUUID.String(), 99, 1))
	})
	t.Run("AdminResetMFAMethod", func(t *testing.T) {
		assertForbidden(t, newSvc(t).AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1))
	})
}
