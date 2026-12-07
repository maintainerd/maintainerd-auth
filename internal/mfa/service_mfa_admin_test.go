package mfa

import (
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMFAService_AdminResetMFA(t *testing.T) {
	t.Run("success clears all factors", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		// AUN-018: a reset withdraws every "trusted device" MFA skip.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		users := &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 1}
		svc := &mfaService{
			audit:               discardRecorder(t),
			db:                  db,
			users:               users,
			mfaTotpRepo:         &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.AdminResetMFA(t.Context(), mfaTestUserUUID.String(), 99, 1))

		// first_mfa_enrolled_at is set-once, so the reset leaves it alone.
		assert.Equal(t, []userUpdate{{userID: mfaTestUserID, fields: map[string]any{
			"is_totp_enabled": false, "is_webauthn_enabled": false,
		}}}, users.updates)

		require.Len(t, events.inputs, 1)
		// PLT-013: labelled as an MFA reset, not "token created".
		assert.Equal(t, "authn_mfa_reset", events.inputs[0].EventType)
		assertExpectationsMet(t, mock)
	})

	tests := []struct {
		name    string
		user    *shared.UserAccount
		userErr error
		totpErr error
		codeErr error
		webErr  error
		dbErr   bool
		wantErr string
	}{
		{name: "missing user", wantErr: "target user not found"},
		{name: "user error", userErr: errors.New("db down"), wantErr: "target user not found"},
		{name: "totp error", user: &shared.UserAccount{UserID: mfaTestUserID}, totpErr: errors.New("db down"), wantErr: "failed to disable target TOTP"},
		{name: "backup code error", user: &shared.UserAccount{UserID: mfaTestUserID}, codeErr: errors.New("db down"), wantErr: "failed to delete target backup codes"},
		{name: "webauthn error", user: &shared.UserAccount{UserID: mfaTestUserID}, webErr: errors.New("db down"), wantErr: "failed to delete target WebAuthn credentials"},
		{name: "db update error", user: &shared.UserAccount{UserID: mfaTestUserID}, dbErr: true, wantErr: "failed to reset user MFA status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			// A resolvable target user reaches the (now fail-closed) tenant guard,
			// which requires the target's tenant to match the caller's.
			users := &mockUserAccounts{findByUUID: tt.user, findUUIDErr: tt.userErr, tenantID: 1}
			if tt.dbErr {
				users.updateErr = errors.New("db down")
			}
			svc := &mfaService{
				audit:               discardRecorder(t),
				db:                  db,
				users:               users,
				mfaTotpRepo:         &mockMFATOTPSecretRepo{disableErr: tt.totpErr},
				mfaBackupCodeRepo:   &mockMFABackupCodeRepo{deleteAllErr: tt.codeErr},
				mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{deleteAllErr: tt.webErr},
				mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
				authEventService: &mockAuthEventService{},
			}

			err := svc.AdminResetMFA(t.Context(), mfaTestUserUUID.String(), 99, 1)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assertExpectationsMet(t, mock)
		})
	}
}

func TestMFAService_AdminResetMFAMethod(t *testing.T) {
	t.Run("success resets a single factor and syncs state", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		// AUN-018: a reset withdraws every "trusted device" MFA skip.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		users := &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 1}
		svc := &mfaService{
			audit:               discardRecorder(t),
			db:                  db,
			users:               users,
			mfaTotpRepo:         &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1))

		// SyncMFAState only purges backup codes, so there is a single users write.
		assert.Equal(t, []userUpdate{{userID: mfaTestUserID, fields: map[string]any{"is_totp_enabled": false}}}, users.updates)
		assert.Len(t, events.inputs, 1)
		assertExpectationsMet(t, mock)
	})

	t.Run("missing user", func(t *testing.T) {
		svc := &mfaService{audit: discardRecorder(t), users: &mockUserAccounts{findByUUID: nil}}
		err := svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "target user not found")
	})

	t.Run("unsupported method", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		svc := &mfaService{audit: discardRecorder(t), db: db, users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 1}}
		err := svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "carrier-pigeon", 99, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported MFA method")
		assertExpectationsMet(t, mock)
	})

	tests := []struct {
		name    string
		method  string
		totpErr error
		webErr  error
		smsErr  error
		codeErr error
		wantErr string
	}{
		{name: "totp error", method: "totp", totpErr: errors.New("db down"), wantErr: "failed to disable target TOTP"},
		{name: "webauthn error", method: "webauthn", webErr: errors.New("db down"), wantErr: "failed to delete target WebAuthn credentials"},
		{name: "sms error", method: "sms", smsErr: errors.New("db down"), wantErr: "failed to delete target SMS phone"},
		{name: "backup code error", method: "backup_code", codeErr: errors.New("db down"), wantErr: "failed to delete target backup codes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			svc := &mfaService{
				audit:               discardRecorder(t),
				db:                  db,
				users:               &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 1},
				mfaTotpRepo:         &mockMFATOTPSecretRepo{disableErr: tt.totpErr},
				mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{deleteAllErr: tt.webErr},
				mfaPhoneRepo:        &mockMFAPhoneRepo{deleteErr: tt.smsErr}, emailOTPRepo: &mockMFAEmailRepo{},
				mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: tt.codeErr},
				authEventService:  &mockAuthEventService{},
			}
			err := svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), tt.method, 99, 1)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assertExpectationsMet(t, mock)
		})
	}
}

// A failed flag write on the user row stops a single-factor reset before the
// trusted devices are withdrawn.
func TestMFAService_AdminResetMFAMethod_FlagWriteFails(t *testing.T) {
	for method, want := range map[string]string{
		"totp":     "failed to update target TOTP state",
		"webauthn": "failed to update target WebAuthn state",
	} {
		t.Run(method, func(t *testing.T) {
			users := &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 1, updateErr: errors.New("db down")}
			svc := &mfaService{
				audit:               discardRecorder(t),
				users:               users,
				mfaTotpRepo:         &mockMFATOTPSecretRepo{},
				mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
				authEventService:    &mockAuthEventService{},
			}
			err := svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), method, 99, 1)
			require.Error(t, err)
			assert.Contains(t, err.Error(), want)
			require.Len(t, users.updates, 1)
			assert.Equal(t, map[string]any{"is_" + method + "_enabled": false}, users.updates[0].fields)
		})
	}
}

func TestMFAService_SelfResetMFA(t *testing.T) {
	t.Run("success clears all own factors", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		// AUN-018: a reset withdraws every "trusted device" MFA skip.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		users := &mockUserAccounts{tenantID: 4}
		svc := &mfaService{
			audit:               discardRecorder(t),
			db:                  db,
			users:               users,
			mfaTotpRepo:         &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.SelfResetMFA(t.Context(), mfaTestUserID))

		assert.Equal(t, []userUpdate{{userID: mfaTestUserID, fields: map[string]any{
			"is_totp_enabled": false, "is_webauthn_enabled": false,
		}}}, users.updates)
		require.Len(t, events.inputs, 1)
		assert.Equal(t, int64(4), events.inputs[0].TenantID, "the event is logged under the user's tenant")
		assertExpectationsMet(t, mock)
	})

	tests := []struct {
		name    string
		totpErr error
		codeErr error
		webErr  error
		smsErr  error
		dbErr   bool
		wantErr string
	}{
		{name: "totp error", totpErr: errors.New("db down"), wantErr: "failed to disable TOTP"},
		{name: "backup code error", codeErr: errors.New("db down"), wantErr: "failed to delete backup codes"},
		{name: "webauthn error", webErr: errors.New("db down"), wantErr: "failed to delete WebAuthn credentials"},
		{name: "sms error", smsErr: errors.New("db down"), wantErr: "failed to delete SMS phone"},
		{name: "db update error", dbErr: true, wantErr: "failed to reset MFA status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			users := &mockUserAccounts{}
			if tt.dbErr {
				users.updateErr = errors.New("db down")
			}
			svc := &mfaService{
				audit:               discardRecorder(t),
				db:                  db,
				users:               users,
				mfaTotpRepo:         &mockMFATOTPSecretRepo{disableErr: tt.totpErr},
				mfaBackupCodeRepo:   &mockMFABackupCodeRepo{deleteAllErr: tt.codeErr},
				mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{deleteAllErr: tt.webErr},
				mfaPhoneRepo:        &mockMFAPhoneRepo{deleteErr: tt.smsErr}, emailOTPRepo: &mockMFAEmailRepo{},
				authEventService: &mockAuthEventService{},
			}

			err := svc.SelfResetMFA(t.Context(), mfaTestUserID)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assertExpectationsMet(t, mock)
		})
	}
}

// TST-009 case 1 (M39b): an admin of tenant 1 must not reset the MFA of a user
// who belongs to tenant 2. Every factor store is wired to fail, so a missing
// tenant guard surfaces as a factor-deletion error instead of the refusal.
//
// MTN-020: the refusal is the same 404 as for a user that does not exist. It
// was a 403 "does not belong to your tenant", which confirmed the UUID exists
// in another tenant.
func TestMFAService_AdminReset_CrossTenantRefused(t *testing.T) {
	newSvc := func(t *testing.T, target *shared.UserAccount) *mfaService {
		db, mock := newMockGormDB(t)
		t.Cleanup(func() { assertExpectationsMet(t, mock) })
		touched := errors.New("a factor store was touched across tenants")
		return &mfaService{
			audit:               discardRecorder(t),
			db:                  db,
			users:               &mockUserAccounts{findByUUID: target, findByID: target, tenantID: 2},
			mfaTotpRepo:         &mockMFATOTPSecretRepo{disableErr: touched},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{deleteAllErr: touched},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{deleteAllErr: touched},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: &mockAuthEventService{},
		}
	}
	foreign := &shared.UserAccount{UserID: mfaTestUserID}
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
