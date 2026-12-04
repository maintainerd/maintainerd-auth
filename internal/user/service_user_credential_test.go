package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserService_ForcePasswordChange(t *testing.T) {
	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(any, ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		err := svc.ForcePasswordChange(context.Background(), uuid.New(), 1, true, uuid.New())
		require.Error(t, err)
	})

	// TST-013: another tenant's user answers exactly like a missing one.
	t.Run("wrong tenant answers like a missing user", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		userUUID := uuid.New()
		ur.findByUUIDFn = func(any, ...string) (*User, error) {
			return &User{UserUUID: userUUID, UserID: 100}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		err := svc.ForcePasswordChange(context.Background(), userUUID, 1, true, userUUID)
		require.Error(t, err)

		ur.findByUUIDFn = func(any, ...string) (*User, error) { return nil, nil }
		missing := svc.ForcePasswordChange(context.Background(), userUUID, 1, true, userUUID)
		assert.Equal(t, missing, err)
	})

	t.Run("success", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		userUUID := uuid.New()
		ur.findByUUIDFn = func(any, ...string) (*User, error) {
			return &User{
				UserUUID: userUUID,
				UserID:   100,
				UserIdentities: []UserIdentity{
					{TenantID: 1},
				},
			}, nil
		}
		ur.setForcePasswordChangeFn = func(uuid.UUID, bool) error { return nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		err := svc.ForcePasswordChange(context.Background(), userUUID, 1, true, userUUID)
		require.NoError(t, err)
	})

	t.Run("repo error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		userUUID := uuid.New()
		ur.findByUUIDFn = func(any, ...string) (*User, error) {
			return &User{
				UserUUID: userUUID,
				UserID:   100,
				UserIdentities: []UserIdentity{
					{TenantID: 1},
				},
			}, nil
		}
		ur.setForcePasswordChangeFn = func(uuid.UUID, bool) error { return errors.New("db error") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		err := svc.ForcePasswordChange(context.Background(), userUUID, 1, true, userUUID)
		require.Error(t, err)
	})
}

func TestUserService_GetUserMFA(t *testing.T) {
	uid := uuid.New()
	userID := int64(42)

	t.Run("user not found", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, nil }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("FindByUUID db error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) { return nil, errors.New("db error") }
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("tenant access denied", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: userID, UserIdentities: []UserIdentity{{TenantID: 99}}}, nil
		}
		_, svc := fullUserSvc(t, ur, ui, urr, rr, tr, idp, cr)
		_, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "access denied")
	})

	t.Run("backup codes count error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: userID, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "user_mfa_backup_codes" WHERE user_id = \$1 AND used = false`).
			WithArgs(userID).
			WillReturnError(errors.New("db error"))
		_, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to count backup codes")
	})

	t.Run("webauthn query error", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{UserID: userID, UserIdentities: []UserIdentity{{TenantID: 1}}}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "user_mfa_backup_codes" WHERE user_id = \$1 AND used = false`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`SELECT credential_uuid, name, transport, last_used_at, created_at FROM "user_mfa_webauthn_credentials" WHERE user_id = \$1`).
			WithArgs(userID).
			WillReturnError(errors.New("db error"))
		_, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to query webauthn credentials")
	})

	t.Run("success with MFA configured", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		mfaAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{
				UserID:             userID,
				IsTOTPEnabled:      true,
				IsWebAuthnEnabled:  true,
				IsPhoneVerified:    true,
				FirstMFAEnrolledAt: &mfaAt,
				UserIdentities:     []UserIdentity{{TenantID: 1}},
			}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "user_mfa_backup_codes" WHERE user_id = \$1 AND used = false`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
		mock.ExpectQuery(`SELECT credential_uuid, name, transport, last_used_at, created_at FROM "user_mfa_webauthn_credentials" WHERE user_id = \$1`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"credential_uuid", "name", "transport", "last_used_at", "created_at"}).
				AddRow("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "Phone Key", "internal", time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)))
		mock.ExpectQuery(`SELECT is_verified FROM "user_mfa_phones" WHERE user_id = \$1`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"is_verified"}).AddRow(true))
		res, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.NoError(t, err)
		assert.NotNil(t, res)
		assert.True(t, res.IsTOTPEnabled)
		assert.True(t, res.IsWebAuthnEnabled)
		assert.True(t, res.IsSMSEnabled)
		assert.Equal(t, 5, res.BackupCodesCount)
		assert.NotNil(t, res.FirstMFAEnrolledAt)
		assert.Len(t, res.WebAuthnKeys, 1)
		assert.Equal(t, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", res.WebAuthnKeys[0].CredentialUUID)
		assert.Equal(t, "Phone Key", res.WebAuthnKeys[0].Name)
	})

	t.Run("success with no MFA configured", func(t *testing.T) {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			return &User{
				UserID:         userID,
				UserIdentities: []UserIdentity{{TenantID: 1}},
			}, nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "user_mfa_backup_codes" WHERE user_id = \$1 AND used = false`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`SELECT credential_uuid, name, transport, last_used_at, created_at FROM "user_mfa_webauthn_credentials" WHERE user_id = \$1`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"credential_uuid", "name", "transport", "last_used_at", "created_at"}))
		mock.ExpectQuery(`SELECT is_verified FROM "user_mfa_phones" WHERE user_id = \$1`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"is_verified"}).AddRow(false))
		res, err := svc.GetUserMFA(context.Background(), uid, 1)
		require.NoError(t, err)
		assert.NotNil(t, res)
		assert.False(t, res.IsTOTPEnabled)
		assert.False(t, res.IsWebAuthnEnabled)
		assert.False(t, res.IsSMSEnabled)
		assert.Equal(t, 0, res.BackupCodesCount)
		assert.Nil(t, res.FirstMFAEnrolledAt)
		assert.Empty(t, res.WebAuthnKeys)
	})
}
