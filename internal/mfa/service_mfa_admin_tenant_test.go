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
// tenant guard surfaces as a factor-deletion error instead of the refusal.
//
// MTN-020: the refusal is the same 404 as for a user that does not exist. It
// was a 403 "does not belong to your tenant", which confirmed the UUID exists
// in another tenant.
func TestMFAService_AdminReset_CrossTenantRefused(t *testing.T) {
	newSvc := func(t *testing.T, target *User) *mfaService {
		db, mock := newMockGormDB(t)
		if target != nil {
			expectUserTenantIDLookup(mock, 2)
		}
		t.Cleanup(func() { assertExpectationsMet(t, mock) })
		touched := errors.New("a factor store was touched across tenants")
		return &mfaService{
			db:                  db,
			userRepo:            &mockUserRepo{findByUUID: target, findByID: target},
			mfaTotpRepo:         &mockMFATOTPSecretRepo{disableErr: touched},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{deleteAllErr: touched},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{deleteAllErr: touched},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: &mockAuthEventService{},
		}
	}
	foreign := &User{UserID: mfaTestUserID}
	assertSameAsMissing := func(t *testing.T, crossTenant, missing error) {
		t.Helper()
		require.Error(t, crossTenant)
		var notFound *apperror.NotFoundError
		assert.ErrorAs(t, crossTenant, &notFound)
		assert.Equal(t, missing.Error(), crossTenant.Error(), "another tenant's user must look missing")
	}

	t.Run("AdminResetMFA", func(t *testing.T) {
		assertSameAsMissing(t,
			newSvc(t, foreign).AdminResetMFA(t.Context(), mfaTestUserUUID.String(), 99, 1),
			newSvc(t, nil).AdminResetMFA(t.Context(), mfaTestUserUUID.String(), 99, 1))
	})
	t.Run("AdminResetMFAMethod", func(t *testing.T) {
		assertSameAsMissing(t,
			newSvc(t, foreign).AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1),
			newSvc(t, nil).AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1))
	})
}
