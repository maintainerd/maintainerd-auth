package user

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func newAccountSvc(repos ...interface{}) *accountService {
	svc := &accountService{
		audit:            discardAudit(),
		authEventService: authevent.NoopService(),
		userTokenRepo:    &mockUserTokenRepo{},
	}
	for _, r := range repos {
		switch v := r.(type) {
		case UserRepository:
			svc.userRepo = v
		case *mockUserTokenRepo:
			svc.userTokenRepo = v
		case UserTokenRepository:
			svc.userTokenRepo = v
		case ProfileRepository:
			svc.profileRepo = v
		case UserSettingRepository:
			svc.userSettingRepo = v
		case ClientRepository:
			svc.clientRepo = v
		case BackupCodeRedeemer:
			svc.backupCodes = v
		case UserIdentityRepository:
			svc.userIdentityRepo = v
		case IdentityProviderReader:
			svc.providers = v
		case notifier.UserOTPRepository:
			svc.smsOtpRepo = v
		case UserAnonymizer:
			svc.anonymizer = v
		}
	}
	return svc
}

func TestNewAccountService(t *testing.T) {
	db, _ := newMockGormDB(t)
	deps := AccountServiceDeps{
		DB: db, UserRepo: &mockUserRepo{}, UserTokenRepo: &mockUserTokenRepo{}, ProfileRepo: &mockProfileRepo{},
		UserSettingRepo: &mockUserSettingRepo{}, ClientRepo: &mockClientRepo{},
		BackupCodes: &mockBackupCodes{}, UserIdentityRepo: &mockUserIdentityRepo{},
		Providers: &mockProviders{}, AuthEvents: authevent.NoopService(), SMSOTPRepo: &mockUserOTPRepo{},
		Sessions: &mockSessionService{}, Audit: discardAudit(),
	}
	svc, err := NewAccountService(deps)
	require.NoError(t, err)
	assert.NotNil(t, svc)

	noAudit := deps
	noAudit.Audit = nil
	_, err = NewAccountService(noAudit)
	assert.Error(t, err, "a missing audit recorder must fail at boot")
	noSessions := deps
	noSessions.Sessions = nil
	_, err = NewAccountService(noSessions)
	assert.Error(t, err, "a missing session service must fail at boot")
}

func TestAccountService_InitiateEmailChange(t *testing.T) {
	origSend := email.SendEmail
	email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error { return nil }
	t.Cleanup(func() { email.SendEmail = origSend })

	userID := int64(42)
	userUUID := uuid.New()
	hashedPassBytes, _ := security.HashPassword(context.Background(), []byte("correctpass"))
	hashedPass := string(hashedPassBytes)

	t.Run("user not found", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "pass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("FindByID repo error", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) { return nil, errors.New("db error") },
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "pass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "lookup failed")
	})

	t.Run("account has no password set", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "pass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no password set")
	})

	t.Run("invalid current password", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "wrongpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid current password")
	})

	t.Run("email already taken", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByEmailFn: func(_ string) (*User, error) {
				return &User{UserID: 99}, nil
			},
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already in use")
	})

	t.Run("FindByEmail repo error", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByEmailFn: func(_ string) (*User, error) { return nil, errors.New("db error") },
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to check email availability")
	})

	t.Run("OTP create repo error", func(t *testing.T) {
		orig := crypto.GenerateOTP
		crypto.GenerateOTP = func(int) (string, error) { return "123456", nil }
		defer func() { crypto.GenerateOTP = orig }()

		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByEmailFn: func(_ string) (*User, error) { return nil, nil },
		}, &mockUserOTPRepo{createFn: func(*notifier.UserOTP) (*notifier.UserOTP, error) {
			return nil, errors.New("create failed")
		}})
		svc.db = db

		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to store pending email")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("GenerateOTP error", func(t *testing.T) {
		orig := crypto.GenerateOTP
		crypto.GenerateOTP = func(int) (string, error) { return "", errors.New("otp error") }
		defer func() { crypto.GenerateOTP = orig }()

		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByEmailFn: func(_ string) (*User, error) { return nil, nil },
		})
		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to generate OTP")
	})

	t.Run("success", func(t *testing.T) {
		orig := crypto.GenerateOTP
		crypto.GenerateOTP = func(int) (string, error) { return "123456", nil }
		defer func() { crypto.GenerateOTP = orig }()

		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		// The send is synchronous, so the render path runs for real against the
		// mailer's sources (the notifier and branding domains in production).
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByEmailFn: func(_ string) (*User, error) { return nil, nil },
		}, &mockUserOTPRepo{})
		svc.db = db
		svc.mailer = email.NewMailer(
			stubMailConfigs{cfg: &email.Config{LogoURL: "https://logo.test/x.png"}},
			stubMailTemplates{tpl: &email.StoredTemplate{Subject: "Confirm your email", BodyHTML: "<p>{{.OTP}}</p>"}}, nil)

		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "correctpass")
		require.NoError(t, err)
	})

	// A delivery failure must reach the caller. The endpoint used to return
	// success while the send failed in the background, so the UI said "check
	// your inbox" for a mail that was never sent.
	t.Run("a send failure is returned, not swallowed", func(t *testing.T) {
		origSend := email.SendEmail
		email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error {
			return errors.New("smtp: connection refused")
		}
		defer func() { email.SendEmail = origSend }()

		orig := crypto.GenerateOTP
		crypto.GenerateOTP = func(int) (string, error) { return "123456", nil }
		defer func() { crypto.GenerateOTP = orig }()

		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		// Non-empty so GetLogoURL short-circuits its system-tenant fallback.
		mock.ExpectQuery(`FROM "email_config"`).
			WillReturnRows(sqlmock.NewRows([]string{"logo_url"}).AddRow("https://logo.test/x.png"))
		mock.ExpectQuery(`FROM "email_templates"`).
			WillReturnRows(sqlmock.NewRows([]string{"subject", "body_html", "body_plain"}).
				AddRow("Confirm your email", "<p>{{.OTP}}</p>", "{{.OTP}}"))

		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByEmailFn: func(_ string) (*User, error) { return nil, nil },
		}, &mockUserOTPRepo{})
		svc.db = db

		err := svc.InitiateEmailChange(context.Background(), userID, "new@example.com", "correctpass")
		require.Error(t, err, "the caller must learn the email did not go out")
	})
}

func TestAccountService_VerifyEmailChange(t *testing.T) {
	userID := int64(42)
	userUUID := uuid.New()
	pendingEmail := "new@example.com"
	validOTP := "123456"
	validHash := crypto.HashAuthorizationCode(validOTP)

	makeValidOTPRecord := func(hash string) *notifier.UserOTP {
		meta, _ := json.Marshal(map[string]string{"pending_email": pendingEmail})
		return &notifier.UserOTP{
			UserOTPID: 1,
			OTPHash:   hash,
			Metadata:  datatypes.JSON(meta),
		}
	}

	t.Run("user not found", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		err := svc.VerifyEmailChange(context.Background(), userID, validOTP)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("no pending email change (OTP lookup returns nil)", func(t *testing.T) {
		svc := newAccountSvc(
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
			},
			&mockUserOTPRepo{findValidByUserFn: func(int64, string) (*notifier.UserOTP, error) {
				return nil, nil
			}},
		)
		err := svc.VerifyEmailChange(context.Background(), userID, validOTP)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no pending email change")
	})

	t.Run("invalid OTP (hash mismatch)", func(t *testing.T) {
		svc := newAccountSvc(
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
			},
			&mockUserOTPRepo{
				findValidByUserFn: func(int64, string) (*notifier.UserOTP, error) {
					return makeValidOTPRecord(validHash), nil
				},
			},
		)
		err := svc.VerifyEmailChange(context.Background(), userID, "000000")
		require.Error(t, err)
		var unauthorized *apperror.UnauthorizedError
		assert.ErrorAs(t, err, &unauthorized)
	})

	t.Run("stored hash is not accepted as plaintext OTP", func(t *testing.T) {
		svc := newAccountSvc(
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
			},
			&mockUserOTPRepo{
				findValidByUserFn: func(int64, string) (*notifier.UserOTP, error) {
					return makeValidOTPRecord(validHash), nil
				},
			},
		)
		err := svc.VerifyEmailChange(context.Background(), userID, validHash)
		require.Error(t, err)
		var unauthorized *apperror.UnauthorizedError
		assert.ErrorAs(t, err, &unauthorized)
	})

	t.Run("mark used error", func(t *testing.T) {
		svc := newAccountSvc(
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
			},
			&mockUserOTPRepo{
				findValidByUserFn: func(int64, string) (*notifier.UserOTP, error) {
					return makeValidOTPRecord(validHash), nil
				},
				markUsedFn: func(int64) error { return errors.New("mark used failed") },
			},
		)
		err := svc.VerifyEmailChange(context.Background(), userID, validOTP)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to mark OTP used")
	})

	t.Run("UpdateEmail repo error", func(t *testing.T) {
		svc := newAccountSvc(
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
				updateEmailFn: func(_ uuid.UUID, _ string) error { return errors.New("db error") },
			},
			&mockUserOTPRepo{
				findValidByUserFn: func(int64, string) (*notifier.UserOTP, error) {
					return makeValidOTPRecord(validHash), nil
				},
			},
		)
		err := svc.VerifyEmailChange(context.Background(), userID, validOTP)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to update email")
	})

	t.Run("success marks OTP used and updates email", func(t *testing.T) {
		var updatedEmail string
		var markedUsed bool
		svc := newAccountSvc(
			&mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
				updateEmailFn: func(id uuid.UUID, email string) error {
					assert.Equal(t, userUUID, id)
					updatedEmail = email
					return nil
				},
			},
			&mockUserOTPRepo{
				findValidByUserFn: func(int64, string) (*notifier.UserOTP, error) {
					return makeValidOTPRecord(validHash), nil
				},
				markUsedFn: func(id int64) error {
					assert.Equal(t, int64(1), id)
					markedUsed = true
					return nil
				},
			},
		)

		err := svc.VerifyEmailChange(context.Background(), userID, validOTP)

		require.NoError(t, err)
		assert.Equal(t, pendingEmail, updatedEmail)
		assert.True(t, markedUsed)
	})
}

func TestAccountService_ChangeUsername(t *testing.T) {
	userID := int64(42)
	userUUID := uuid.New()
	hashedPassBytes, _ := security.HashPassword(context.Background(), []byte("correctpass"))
	hashedPass := string(hashedPassBytes)

	t.Run("user not found", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "pass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("no password set", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID}, nil
			},
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "pass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no password set")
	})

	t.Run("invalid current password", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "wrongpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid current password")
	})

	t.Run("FindByUsername repo error", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByUsernameFn: func(_ string) (*User, error) { return nil, errors.New("db error") },
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to check username availability")
	})

	t.Run("username already taken by another user", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByUsernameFn: func(_ string) (*User, error) {
				return &User{UserID: 99}, nil
			},
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already taken")
	})

	t.Run("username taken by same user is allowed", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByUsernameFn: func(_ string) (*User, error) {
				return &User{UserID: userID}, nil
			},
			updateUsernameFn: func(_ uuid.UUID, _ string) error { return nil },
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "correctpass")
		require.NoError(t, err)
	})

	// IDP-022: a changed sign-in identifier signs the account out everywhere
	// else; the caller's own session stays.
	t.Run("success revokes the other sessions", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByUsernameFn: func(_ string) (*User, error) { return nil, nil },
			updateUsernameFn: func(_ uuid.UUID, _ string) error { return nil },
		})
		sessions := &stubSessionRevoker{}
		svc.sessionRepo = sessions
		callerSession := uuid.New()
		ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{SessionID: callerSession.String()})

		require.NoError(t, svc.ChangeUsername(ctx, userID, "newuser", "correctpass"))
		require.True(t, sessions.revokeExceptCalled)
		assert.Equal(t, callerSession, *sessions.revokedExceptUUID)
		assert.False(t, sessions.revokeAllCalled)
	})

	t.Run("UpdateUsername repo error", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByUsernameFn: func(_ string) (*User, error) { return nil, nil },
			updateUsernameFn: func(_ uuid.UUID, _ string) error { return errors.New("db error") },
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "correctpass")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to update username")
	})

	t.Run("success", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Password: &hashedPass}, nil
			},
			findByUsernameFn: func(_ string) (*User, error) { return nil, nil },
			updateUsernameFn: func(_ uuid.UUID, _ string) error { return nil },
		})
		err := svc.ChangeUsername(context.Background(), userID, "newuser", "correctpass")
		require.NoError(t, err)
	})
}

// exportRecordsDB answers each accountExportSources query with one row.
func exportRecordsDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, mock := newMockGormDB(t)
	for _, src := range accountExportSources {
		mock.ExpectQuery(`FROM "` + src.table + `" WHERE ` + src.userColumn + ` = \$1`).
			WillReturnRows(sqlmock.NewRows([]string{"category_row"}).AddRow(src.key))
	}
	t.Cleanup(func() { assert.NoError(t, mock.ExpectationsWereMet()) })
	return gdb
}

// IDP-021: the export covers every personal-data category, and the column
// inventory never selects secret material.
func TestAccountService_ExportAccountData_AllCategoriesNoSecrets(t *testing.T) {
	svc := newAccountSvc(&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
		return &User{UserID: 42, UserUUID: uuid.New(), Username: "alice", IsEmailVerified: true}, nil
	}})
	svc.db = exportRecordsDB(t)
	data, err := svc.ExportAccountData(context.Background(), 42)
	require.NoError(t, err)
	assert.True(t, data.IsEmailVerified)
	for _, key := range []string{"identities", "profiles", "sessions", "consents", "trusted_devices",
		"mfa_totp", "mfa_webauthn", "mfa_phones", "mfa_emails", "account_link_requests", "oauth_consents", "auth_events"} {
		require.Len(t, data.Records[key], 1, key)
	}
	for _, src := range accountExportSources {
		cols := strings.ToLower(src.columns)
		for _, secret := range []string{"password", "secret,", "public_key", "token", "hash", "code", "provider_claims"} {
			assert.NotContains(t, cols, secret, src.table)
		}
	}
}

func TestAccountService_ExportAccountData(t *testing.T) {
	userID := int64(42)
	userUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) { return nil, nil },
		})
		data, err := svc.ExportAccountData(context.Background(), userID)
		require.Error(t, err)
		assert.Nil(t, data)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success without profile or settings", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{
					UserID:   userID,
					UserUUID: userUUID,
					Username: "alice",
					Email:    "alice@example.com",
				}, nil
			},
		})
		svc.db = exportRecordsDB(t)
		data, err := svc.ExportAccountData(context.Background(), userID)
		require.NoError(t, err)
		assert.Equal(t, "alice", data.Username)
		assert.Nil(t, data.Profile)
		assert.Nil(t, data.Settings)
	})

	t.Run("success with profile and settings", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{
					UserID:      userID,
					UserUUID:    userUUID,
					Username:    "alice",
					Email:       "alice@example.com",
					Roles:       []Role{{Name: "admin"}, {Name: "user"}},
					Profile:     &Profile{FirstName: "Alice"},
					UserSetting: &UserSetting{PreferredLanguage: strPtr("en")},
				}, nil
			},
		})
		svc.db = exportRecordsDB(t)
		data, err := svc.ExportAccountData(context.Background(), userID)
		require.NoError(t, err)
		assert.Equal(t, "alice", data.Username)
		// D11: DTOs, never the models (whose User back-reference holds the hash).
		assert.IsType(t, &ProfileResponseDTO{}, data.Profile)
		assert.IsType(t, UserSettingResponseDTO{}, data.Settings)
		assert.Len(t, data.Roles, 2)
	})
}

// TestAccountService_NoBackupCodeGeneration is the INVERSION of the former
// TestAccountService_GenerateBackupCodes, which asserted that accountService
// minted 10 bcrypt-hashed codes.
//
// The behaviour it locked in was wrong at the policy layer, not the crypto
// layer: the generator hardcoded 10 codes and never consulted the tenant's MFA
// policy, so a tenant that forbids the backup_code method or configures a
// different recovery_codes_count had that decision bypassed by whoever called
// POST /account/backup-codes (which no SPA did). Generation is now owned solely
// by mfaService.RegenerateBackupCodes, which checks both. What this asserts is
// that accountService can no longer mint codes at all — only verify them.
func TestAccountService_NoBackupCodeGeneration(t *testing.T) {
	_, mints := reflect.TypeOf((*AccountService)(nil)).Elem().MethodByName("GenerateBackupCodes")
	assert.False(t, mints, "backup-code generation must live only on mfaService.RegenerateBackupCodes, which enforces tenant MFA policy")
}

func TestAccountService_VerifyBackupCode(t *testing.T) {
	initJWTKeys(t)

	userUUID := uuid.New()
	userID := int64(42)
	clientIDStr := "test-client"
	providerID := "test-provider"
	code := "12345678"
	// Backup-code recovery is now password + code, so every fixture user needs a
	// real password hash and every request a matching password.
	password := "correct-horse-battery"
	passwordHashBytes, pwErr := security.HashPassword(context.Background(), []byte(password))
	require.NoError(t, pwErr)
	passwordHash := string(passwordHashBytes)
	domain := "example.com"
	identifier := "client-id"

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		user := &User{
			UserID:   userID,
			UserUUID: userUUID,
			Email:    "test@example.com",
			Password: &passwordHash,
			Status:   shared.StatusActive,
		}
		userIdentity := &UserIdentity{
			UserIdentityUUID:   uuid.New(),
			UserID:             userID,
			IdentityProviderID: 1,
			Sub:                "test-sub",
		}

		svc := &accountService{
			audit:         discardAudit(),
			db:            db,
			recoveryLogin: &stubRecoveryLogin{},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return user, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			userIdentityRepo: &mockUserIdentityRepo{
				findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return userIdentity, nil },
			},
			backupCodes: &mockBackupCodes{
				redeemFn: func(uid int64, c string) (bool, error) { return uid == userID && c == code, nil },
			},
			authEventService: authevent.NoopService(),
		}

		res, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.NoError(t, err)
		assert.NotNil(t, res)
		assert.NotEmpty(t, res.AccessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity provider not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userRepo:         &mockUserRepo{},
			clientRepo:       &mockClientRepo{},
			userIdentityRepo: &mockUserIdentityRepo{},
			backupCodes:      &mockBackupCodes{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return false, nil },
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("client not active", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userRepo:         &mockUserRepo{},
			userIdentityRepo: &mockUserIdentityRepo{},
			backupCodes:      &mockBackupCodes{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return &Client{Status: shared.StatusInactive}, nil
				},
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user not found by email", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userIdentityRepo: &mockUserIdentityRepo{},
			backupCodes:      &mockBackupCodes{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return nil, nil },
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid email, password, or backup code")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("find user by email error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userIdentityRepo: &mockUserIdentityRepo{},
			backupCodes:      &mockBackupCodes{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return nil, assert.AnError },
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to look up user")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user status not active", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userIdentityRepo: &mockUserIdentityRepo{},
			backupCodes:      &mockBackupCodes{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) {
					return &User{UserID: userID, Status: shared.StatusInactive}, nil
				},
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "account is not active")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("backup code lookup error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		user := &User{
			UserID:   userID,
			Email:    "test@example.com",
			Password: &passwordHash,
			Status:   shared.StatusActive,
		}
		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userIdentityRepo: &mockUserIdentityRepo{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return user, nil },
			},
			backupCodes: &mockBackupCodes{
				redeemFn: func(int64, string) (bool, error) {
					return false, apperror.NewInternal("failed to verify backup code", assert.AnError)
				},
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to verify backup code")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("backup code not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		user := &User{
			UserID:   userID,
			Email:    "test@example.com",
			Password: &passwordHash,
			Status:   shared.StatusActive,
		}
		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userIdentityRepo: &mockUserIdentityRepo{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return user, nil },
			},
			backupCodes: &mockBackupCodes{
				redeemFn: func(int64, string) (bool, error) { return false, nil },
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid email, password, or backup code")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("mark backup code used error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		user := &User{
			UserID:   userID,
			UserUUID: userUUID,
			Email:    "test@example.com",
			Password: &passwordHash,
			Status:   shared.StatusActive,
		}
		svc := &accountService{
			audit:            discardAudit(),
			db:               db,
			userIdentityRepo: &mockUserIdentityRepo{},
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return user, nil },
			},
			backupCodes: &mockBackupCodes{
				redeemFn: func(int64, string) (bool, error) {
					return false, apperror.NewInternal("failed to mark backup code as used", assert.AnError)
				},
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to mark backup code as used")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("user identity not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		client := &Client{
			ClientID:   1,
			Domain:     &domain,
			Identifier: &identifier,
			Status:     shared.StatusActive,
			IdentityProvider: &IdentityProvider{
				Identifier: identifier,
			},
		}
		user := &User{
			UserID:   userID,
			UserUUID: userUUID,
			Email:    "test@example.com",
			Password: &passwordHash,
			Status:   shared.StatusActive,
		}
		svc := &accountService{
			audit: discardAudit(),
			db:    db,
			providers: &mockProviders{
				existsFn: func(string) (bool, error) { return true, nil },
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return client, nil },
			},
			userRepo: &mockUserRepo{
				findByEmailFn: func(_ string) (*User, error) { return user, nil },
			},
			backupCodes: &mockBackupCodes{
				redeemFn: func(int64, string) (bool, error) { return true, nil },
			},
			userIdentityRepo: &mockUserIdentityRepo{
				findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil },
			},
			authEventService: authevent.NoopService(),
		}

		_, err := svc.VerifyBackupCode(context.Background(), VerifyBackupCodeDTO{
			Email:      "test@example.com",
			Password:   password,
			Code:       code,
			ClientID:   clientIDStr,
			ProviderID: providerID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func initJWTKeys(t *testing.T) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&priv.PublicKey)})
	config.JWTPrivateKey = privPEM
	config.JWTPublicKey = pubPEM
	require.NoError(t, jwt.InitJWTKeys())
}

func TestAccountService_SendPhoneVerification(t *testing.T) {
	const testUserID int64 = 42
	const testPhone = "+15550001111"

	t.Run("phone missing returns validation error", func(t *testing.T) {
		svc := newAccountSvc()
		err := svc.SendPhoneVerification(context.Background(), testUserID, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "phone is required")
	})

	t.Run("user not found returns not found", func(t *testing.T) {
		svc := newAccountSvc(&mockUserRepo{
			findByIDFn: func(any, ...string) (*User, error) { return nil, nil },
		})
		err := svc.SendPhoneVerification(context.Background(), testUserID, testPhone)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("store error returns internal error", func(t *testing.T) {
		orig := accountNewSMSProvider
		t.Cleanup(func() { accountNewSMSProvider = orig })
		accountNewSMSProvider = func(context.Context, *sms.Messenger, int64) (sms.Provider, error) {
			t.Fatal("provider must not be reached when store fails")
			return nil, nil
		}
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`FROM "user_otps"`).WillReturnRows(sqlmock.NewRows([]string{"user_otp_id"}))
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		svc := newAccountSvc(
			&mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: testUserID, TenantID: tenantID}, nil
			}},
			&mockUserOTPRepo{createFn: func(*notifier.UserOTP) (*notifier.UserOTP, error) {
				return nil, errors.New("db down")
			}},
		)
		svc.db = db

		err := svc.SendPhoneVerification(context.Background(), testUserID, testPhone)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to store SMS OTP")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// IDP-022: one code per user per minute.
	t.Run("a code sent within the last minute is throttled", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`FROM "user_otps"`).WillReturnRows(sqlmock.NewRows([]string{"user_otp_id", "created_at"}).
			AddRow(int64(7), time.Now().Add(-10*time.Second)))
		created := false
		svc := newAccountSvc(
			&mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: testUserID, TenantID: tenantID}, nil
			}},
			&mockUserOTPRepo{createFn: func(o *notifier.UserOTP) (*notifier.UserOTP, error) { created = true; return o, nil }},
		)
		svc.db = db

		err := svc.SendPhoneVerification(context.Background(), testUserID, testPhone)
		var throttled *apperror.TooManyRequestsError
		require.ErrorAs(t, err, &throttled)
		assert.Greater(t, throttled.RetryAfter, time.Duration(0))
		assert.False(t, created)
	})

	t.Run("a code that could not be sent is not reported as sent (AUN-033)", func(t *testing.T) {
		orig := accountNewSMSProvider
		t.Cleanup(func() { accountNewSMSProvider = orig })
		accountNewSMSProvider = func(context.Context, *sms.Messenger, int64) (sms.Provider, error) {
			return nil, errors.New("no sms config")
		}
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`FROM "user_otps"`).WillReturnRows(sqlmock.NewRows([]string{"user_otp_id"}))
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		var stored *notifier.UserOTP
		svc := newAccountSvc(
			&mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: testUserID, TenantID: tenantID}, nil
			}},
			&mockUserOTPRepo{createFn: func(o *notifier.UserOTP) (*notifier.UserOTP, error) {
				stored = o
				return o, nil
			}},
		)
		svc.db = db

		err := svc.SendPhoneVerification(context.Background(), testUserID, testPhone)
		assert.Equal(t, apperror.KindUnavailable, apperror.Classify(err).Kind)
		require.NotNil(t, stored)
		assert.Equal(t, phoneVerifyChannel, stored.Channel)
		assert.Equal(t, testPhone, stored.Recipient)
		assert.Equal(t, testUserID, stored.UserID)
		assert.NotEmpty(t, stored.OTPHash)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success sends via provider using fallback message", func(t *testing.T) {
		orig := accountNewSMSProvider
		t.Cleanup(func() { accountNewSMSProvider = orig })
		fake := &fakeSMSProvider{}
		accountNewSMSProvider = func(context.Context, *sms.Messenger, int64) (sms.Provider, error) {
			return fake, nil
		}
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`FROM "user_otps"`).WillReturnRows(sqlmock.NewRows([]string{"user_otp_id"}))
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "user_otps"`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		// No messenger, so RenderTemplate fails and the fallback message goes out.

		svc := newAccountSvc(
			&mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: testUserID, TenantID: tenantID}, nil
			}},
			&mockUserOTPRepo{},
		)
		svc.db = db

		err := svc.SendPhoneVerification(context.Background(), testUserID, testPhone)
		require.NoError(t, err)
		assert.Equal(t, testPhone, fake.sentTo)
		assert.Contains(t, fake.sentBody, "Your phone verification code is:")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// fakeSMSProvider records the last message sent for assertions.
type fakeSMSProvider struct {
	sentTo   string
	sentBody string
	sendErr  error
}

func (f *fakeSMSProvider) Send(_ context.Context, to, body string) error {
	f.sentTo = to
	f.sentBody = body
	return f.sendErr
}

func TestAccountService_VerifyPhone(t *testing.T) {
	const testUserID int64 = 42
	const testPhone = "+15550001111"
	const testCode = "123456"

	t.Run("no matching OTP returns unauthorized", func(t *testing.T) {
		svc := newAccountSvc(&mockUserOTPRepo{
			findValidFn: func(string, string) (*notifier.UserOTP, error) { return nil, nil },
		})
		err := svc.VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired verification code")
	})

	t.Run("wrong code records failure and returns unauthorized", func(t *testing.T) {
		var recorded bool
		svc := newAccountSvc(&mockUserOTPRepo{
			findValidFn: func(string, string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("999999")}, nil
			},
			recordFailFn: func(id int64, maxAttempts int) error {
				recorded = true
				assert.Equal(t, int64(1), id)
				assert.Equal(t, phoneVerifyMaxFailed, maxAttempts)
				return nil
			},
		})
		err := svc.VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid verification code")
		assert.True(t, recorded, "RecordFailure must be called on a wrong code")
	})

	t.Run("mark used error returns internal error", func(t *testing.T) {
		svc := newAccountSvc(&mockUserOTPRepo{
			findValidFn: func(string, string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode(testCode)}, nil
			},
			markUsedFn: func(int64) error { return errors.New("db error") },
		})
		err := svc.VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to mark verification code used")
	})

	t.Run("update error returns internal error", func(t *testing.T) {
		svc := newAccountSvc(
			&mockUserOTPRepo{
				findValidFn: func(string, string) (*notifier.UserOTP, error) {
					return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode(testCode)}, nil
				},
			},
			&mockUserRepo{updateByIDFn: func(any, any) (*User, error) {
				return nil, errors.New("db error")
			}},
		)
		err := svc.VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to update phone")
	})

	// AUN-015: the code is looked up for the verifying user only.
	t.Run("looks the code up for this user", func(t *testing.T) {
		otps := &mockUserOTPRepo{findValidFn: func(string, string) (*notifier.UserOTP, error) { return nil, nil }}
		_ = newAccountSvc(otps).VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		assert.Equal(t, testUserID, otps.gotUserID)
	})

	// AUN-010: a code consumed by a racing request is a failed verification.
	t.Run("already consumed code is unauthorized", func(t *testing.T) {
		svc := newAccountSvc(&mockUserOTPRepo{
			findValidFn: func(string, string) (*notifier.UserOTP, error) {
				return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode(testCode)}, nil
			},
			markUsedFn: func(int64) error { return notifier.ErrOTPAlreadyUsed },
		})
		err := svc.VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauthorized)
	})

	t.Run("success marks phone verified", func(t *testing.T) {
		var markedUsed bool
		var gotID any
		var gotData any
		svc := newAccountSvc(
			&mockUserOTPRepo{
				findValidFn: func(channel, recipient string) (*notifier.UserOTP, error) {
					assert.Equal(t, phoneVerifyChannel, channel)
					assert.Equal(t, testPhone, recipient)
					return &notifier.UserOTP{UserOTPID: 7, OTPHash: crypto.HashAuthorizationCode(testCode)}, nil
				},
				markUsedFn: func(id int64) error {
					markedUsed = true
					assert.Equal(t, int64(7), id)
					return nil
				},
			},
			&mockUserRepo{updateByIDFn: func(id, data any) (*User, error) {
				gotID = id
				gotData = data
				return &User{UserID: testUserID, IsPhoneVerified: true}, nil
			}},
		)
		err := svc.VerifyPhone(context.Background(), testUserID, testPhone, testCode)
		require.NoError(t, err)
		assert.True(t, markedUsed, "MarkUsed must be called on success")
		assert.Equal(t, testUserID, gotID)
		updates, ok := gotData.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, true, updates["is_phone_verified"])
		assert.Equal(t, testPhone, updates["phone"])
	})
}

// stubMailConfigs and stubMailTemplates are the notifier and branding sources a
// mailer reads in production.
type stubMailConfigs struct{ cfg *email.Config }

func (s stubMailConfigs) ActiveConfig(context.Context, int64) (*email.Config, error) {
	return s.cfg, nil
}
func (s stubMailConfigs) SystemConfig(context.Context) (*email.Config, error) { return s.cfg, nil }

type stubMailTemplates struct{ tpl *email.StoredTemplate }

func (s stubMailTemplates) ActiveTemplate(context.Context, int64, string) (*email.StoredTemplate, error) {
	return s.tpl, nil
}
