package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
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
		// Like the real repository: no identities unless they are asked for.
		ur.findByUUIDFn = func(_ any, preloads ...string) (*User, error) {
			u := &User{UserUUID: userUUID, UserID: 100}
			if len(preloads) > 0 {
				u.UserIdentities = []UserIdentity{{TenantID: 1}}
			}
			return u, nil
		}
		ur.setForcePasswordChangeFn = func(uuid.UUID, bool) error { return nil }
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		mock.ExpectBegin()
		mock.ExpectCommit()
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
		assert.Contains(t, err.Error(), "not found")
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

func TestUserService_SetPassword(t *testing.T) {
	targetUUID := uuid.New()
	actorUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		ur := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil }}
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{})
		err := svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("cross-tenant target is refused", func(t *testing.T) {
		other := adminTargetUser()
		other.UserIdentities = []UserIdentity{{TenantID: 99, Tenant: &Tenant{TenantID: 99}}}
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, other)
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{})
		err := svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("password below tenant policy is rejected", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{})
		err := svc.SetPassword(context.Background(), targetUUID, 1, "short", false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least")
	})

	t.Run("a password that restates the account's own email is rejected", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{})
		err := svc.SetPassword(context.Background(), targetUUID, 1, "target@example.com-x", false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "must not contain")
	})

	// Fail CLOSED: the shipped default policy keeps 5 passwords of history, so a
	// missing history repo is a wiring fault, never licence to skip the check.
	t.Run("policy requires history but none is configured", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, nil)
		err := svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "password history is required by policy")
	})

	t.Run("an unreadable history is not an empty history", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{findErr: errors.New("db down")})
		err := svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to read password history")
	})

	t.Run("a recently used password is refused", func(t *testing.T) {
		prior, hErr := security.HashPasswordWithPolicy(context.Background(), []byte(adminSetPlaintext),
			security.PasswordPolicy{HashAlgorithm: "bcrypt"})
		require.NoError(t, hErr)

		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		_, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{recent: []string{string(prior)}})
		err := svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "used recently")
	})

	t.Run("permanent set writes the password and evicts every credential", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		var written map[string]any
		ur.updateByIDFn = func(_ any, data any) (*User, error) {
			written, _ = data.(map[string]any)
			return &User{}, nil
		}
		history := &stubPasswordHistoryRepo{}
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, history)
		mock.ExpectBegin()
		// An admin set is the remedy for a suspected compromise, so unlike
		// self-service rotation it spares nothing.
		expectCredentialRevocation(mock)
		mock.ExpectCommit()

		require.NoError(t, svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID))
		require.NoError(t, mock.ExpectationsWereMet())

		require.NotNil(t, written)
		assert.NotEmpty(t, written["password"])
		assert.Equal(t, false, written["force_password_change"])
		assert.Nil(t, written["temporary_password_expires_at"],
			"a permanent password must stop being subject to temp-password expiry")
		assert.Len(t, history.added, 1, "the new hash must enter history or reuse detection has a hole")
	})

	t.Run("temporary set forces a change and starts the expiry clock", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		var written map[string]any
		ur.updateByIDFn = func(_ any, data any) (*User, error) {
			written, _ = data.(map[string]any)
			return &User{}, nil
		}
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{})
		mock.ExpectBegin()
		expectCredentialRevocation(mock)
		mock.ExpectCommit()

		require.NoError(t, svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, true, actorUUID))
		assert.Equal(t, true, written["force_password_change"])
		assert.NotNil(t, written["temporary_password_expires_at"])
	})

	t.Run("a failed revoke rolls the password back", func(t *testing.T) {
		ur := &mockUserRepo{}
		adminTargetAndActor(ur, adminTargetUser())
		ur.updateByIDFn = func(any, any) (*User, error) { return &User{}, nil }
		mock, svc := adminUserSvc(t, ur, &mockUserIdentityRepo{}, &stubPasswordHistoryRepo{})
		svc.(*userService).sessions = &recordingCredentialRevoker{sessionErr: errors.New("revoke boom")}
		mock.ExpectBegin()
		mock.ExpectRollback()

		// Reporting a reset that left the attacker's session spendable is worse
		// than reporting a failure, so the write does not survive.
		err := svc.SetPassword(context.Background(), targetUUID, 1, adminSetPlaintext, false, actorUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to revoke sessions")
	})
}
