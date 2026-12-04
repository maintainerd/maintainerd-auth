package mfa

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/go-webauthn/webauthn/protocol"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	authjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func TestValidateTOTPAndStep(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	at := time.Unix(1_700_000_000, 0).UTC()
	code, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{
		Period:    totpPeriod,
		Skew:      1,
		Digits:    totpDigits,
		Algorithm: otp.AlgorithmSHA1,
	})
	require.NoError(t, err)

	step, ok, err := validateTOTPAndStep(code, secret, at, totpDigits, totpPeriod)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, at.Unix()/int64(totpPeriod), step)
}

func TestValidateTOTPAndStepRejectsInvalidCode(t *testing.T) {
	step, ok, err := validateTOTPAndStep("000000", "JBSWY3DPEHPK3PXP", time.Unix(1_700_000_000, 0).UTC(), totpDigits, totpPeriod)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Zero(t, step)

	step, ok, err = validateTOTPAndStep("000000", "JBSWY3DPEHPK3PXP", time.Unix(-1, 0).UTC(), totpDigits, totpPeriod)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Zero(t, step)
}

func TestStepUpMethodAllowed(t *testing.T) {
	tests := []struct {
		name   string
		raw    any
		method string
		want   bool
	}{
		{name: "empty method rejected", raw: []any{"totp"}, method: "", want: false},
		// INVERTED (both cases below): these used to expect true, on a
		// "backward-compatible token" reading. A challenge token whose
		// allowed_methods claim is absent or the wrong type authorises nothing —
		// treating it as authorising EVERYTHING let through a method the tenant
		// policy had disallowed. authn.loginMFAMethodAllowed already fails closed
		// on the identical parse, and the two must not disagree about what a
		// challenge authorises.
		{name: "non-list claim rejected", raw: "totp", method: "totp", want: false},
		{name: "missing claim rejected", raw: nil, method: "totp", want: false},
		{name: "listed method allowed", raw: []any{"totp", "backup_code"}, method: "backup_code", want: true},
		{name: "unlisted method rejected", raw: []any{"totp"}, method: "backup_code", want: false},
		{name: "non-string list values ignored", raw: []any{123, "totp"}, method: "backup_code", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, stepUpMethodAllowed(tt.raw, tt.method))
		})
	}
}

func TestMFAMethodAllowedPolicy(t *testing.T) {
	tests := []struct {
		name   string
		policy *secpolicy.MFAPolicy
		method string
		want   bool
	}{
		{name: "nil policy allows configured method", method: "totp", want: true},
		{name: "disabled mode blocks configured method", policy: &secpolicy.MFAPolicy{Mode: "disabled", AllowedMethods: []string{"totp"}}, method: "totp", want: false},
		{name: "sms requires explicit sms permission flag", policy: &secpolicy.MFAPolicy{AllowedMethods: []string{"sms"}, AllowSMS: false}, method: "sms", want: false},
		{name: "sms gate applies even without allowed method list", policy: &secpolicy.MFAPolicy{AllowSMS: false}, method: "sms", want: false},
		{name: "allowed method passes", policy: &secpolicy.MFAPolicy{AllowedMethods: []string{"webauthn"}}, method: "webauthn", want: true},
		{name: "unlisted method blocked", policy: &secpolicy.MFAPolicy{AllowedMethods: []string{"totp"}}, method: "webauthn", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, methodAllowed(tt.policy, tt.method))
		})
	}
}

// bcryptHash produces a stored-backup-code hash in the one format the verifiers
// (and the count endpoint) accept.
func bcryptHash(t *testing.T, code string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.MinCost)
	require.NoError(t, err)
	return string(h)
}

func TestMFAService_GetBackupCodesCount(t *testing.T) {
	bcryptHash := func(code string) string { return bcryptHash(t, code) }

	tests := []struct {
		name    string
		codes   []UserMFABackupCode
		err     error
		want    int
		wantErr string
	}{
		{
			// Fixtures now carry real bcrypt hashes: the count reports codes the
			// verifier can actually redeem, and a hash-less row is not one.
			name:  "counts unused codes",
			codes: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: bcryptHash("aaa")}, {BackupCodeID: 2, CodeHash: bcryptHash("bbb")}},
			want:  2,
		},
		{
			// Regression: backup codes were briefly written under two schemes on
			// one table. A SHA-256 row can never satisfy the bcrypt verifier, so
			// reporting it as "remaining" told the user they had a recovery path
			// that could not work.
			name: "unredeemable non-bcrypt rows are not counted",
			codes: []UserMFABackupCode{
				{BackupCodeID: 1, CodeHash: bcryptHash("aaa")},
				{BackupCodeID: 2, CodeHash: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"},
			},
			want: 1,
		},
		{name: "repo error", err: errors.New("db down"), wantErr: "backup code lookup failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: tt.codes, findUnusedErr: tt.err}}

			got, err := svc.GetBackupCodesCount(t.Context(), 42)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMFAService_GetMFAStatus(t *testing.T) {
	enabledAt := time.Unix(1_700_000_000, 0).UTC()
	lastUsed := enabledAt.Add(time.Hour)
	credUUID := uuid.MustParse("00000000-0000-0000-0000-000000000099")

	tests := []struct {
		name       string
		user       *User
		userErr    error
		codes      []UserMFABackupCode
		creds      []UserMFAWebAuthnCredential
		credsErr   error
		wantErr    string
		assertResp func(*testing.T, *MFAStatusResponseDTO)
	}{
		{
			name:  "success maps factors and timestamps",
			user:  &User{UserID: 42, IsTOTPEnabled: true, IsWebAuthnEnabled: true, FirstMFAEnrolledAt: &enabledAt},
			codes: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: bcryptHash(t, "aaa")}, {BackupCodeID: 2, CodeHash: bcryptHash(t, "bbb")}},
			creds: []UserMFAWebAuthnCredential{{
				CredentialUUID: credUUID,
				Name:           "Laptop",
				Transport:      pq.StringArray{"usb"},
				LastUsedAt:     &lastUsed,
				CreatedAt:      enabledAt,
			}},
			assertResp: func(t *testing.T, got *MFAStatusResponseDTO) {
				t.Helper()
				assert.True(t, got.IsTOTPEnabled)
				assert.True(t, got.IsWebAuthnEnabled)
				assert.Equal(t, 2, got.BackupCodesCount)
				require.Len(t, got.WebAuthnKeys, 1)
				assert.Equal(t, credUUID.String(), got.WebAuthnKeys[0].CredentialUUID)
				assert.Equal(t, "Laptop", got.WebAuthnKeys[0].Name)
				require.NotNil(t, got.WebAuthnKeys[0].LastUsedAt)
				require.NotNil(t, got.FirstMFAEnrolledAt)
			},
		},
		{name: "missing user", user: nil, wantErr: "user not found"},
		{name: "user repo error", userErr: errors.New("db down"), wantErr: "user not found"},
		{name: "credential repo error", user: &User{UserID: 42}, credsErr: errors.New("db down"), wantErr: "credential lookup failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{
				userRepo:            &mockUserRepo{findByID: tt.user, findByIDErr: tt.userErr},
				mfaBackupCodeRepo:   &mockMFABackupCodeRepo{findUnused: tt.codes},
				mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{findByUserID: tt.creds, findByUserIDErr: tt.credsErr},
				mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			}

			got, err := svc.GetMFAStatus(t.Context(), 42)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.assertResp(t, got)
		})
	}
}

func TestMFAService_GetMFAPolicy(t *testing.T) {
	tests := []struct {
		name    string
		setting *secpolicy.SecuritySetting
		err     error
		want    *MFAPolicyDTO
	}{
		{
			name:    "repo miss uses default policy",
			setting: nil,
			want:    &MFAPolicyDTO{Required: false, AllowedMethods: []string{"totp", "webauthn", "backup_code"}},
		},
		{
			name: "valid json policy",
			setting: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"required":true,"allowed_methods":["totp"]}`)),
			},
			want: &MFAPolicyDTO{Required: true, AllowedMethods: []string{"totp"}},
		},
		{
			name: "invalid json uses default policy",
			setting: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{bad json`)),
			},
			want: &MFAPolicyDTO{Required: false, AllowedMethods: []string{"totp", "webauthn", "backup_code"}},
		},
		{
			name: "missing allowed methods keeps required flag with default methods",
			setting: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"required":true}`)),
			},
			want: &MFAPolicyDTO{Required: true, AllowedMethods: []string{"totp", "webauthn", "backup_code"}},
		},
		{
			name: "canonical mode and recovery code are normalized",
			setting: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"enforced","allowed_methods":["totp","recovery_code"]}`)),
			},
			want: &MFAPolicyDTO{Required: true, AllowedMethods: []string{"totp", "backup_code"}},
		},
		{
			name: "disabled mode exposes no usable methods",
			setting: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"disabled","allowed_methods":["totp","webauthn"]}`)),
			},
			want: &MFAPolicyDTO{Required: false, AllowedMethods: []string{}},
		},
		{
			name: "repo error uses default policy",
			err:  errors.New("db down"),
			want: &MFAPolicyDTO{Required: false, AllowedMethods: []string{"totp", "webauthn", "backup_code"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{secSettingRepo: &mockSecuritySettingRepo{findByTenantID: tt.setting, findByTenantIDErr: tt.err}}

			got, err := svc.GetMFAPolicy(t.Context(), 7)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMFAService_IsMFARequired(t *testing.T) {
	svc := &mfaService{secSettingRepo: &mockSecuritySettingRepo{
		findByTenantID: &secpolicy.SecuritySetting{
			MFAConfig: datatypes.JSON([]byte(`{"required":true,"allowed_methods":["totp"]}`)),
		},
	}}

	required, err := svc.IsMFARequired(t.Context(), 7)

	require.NoError(t, err)
	assert.True(t, required)
}

func TestMFAService_UserHasMFA(t *testing.T) {
	tests := []struct {
		name     string
		user     *User
		userErr  error
		phone    *UserMFAPhone
		phoneErr error
		email    *UserMFAEmail
		emailErr error
		want     bool
		wantErr  bool
	}{
		{name: "totp enabled", user: &User{IsTOTPEnabled: true}, want: true},
		{name: "webauthn enabled", user: &User{IsWebAuthnEnabled: true}, want: true},
		// INVERTED. These two used to report "no MFA" — the check only read the
		// users.is_totp_enabled / is_webauthn_enabled columns. The enrollment gate
		// reads a "no" as permission to bootstrap a first factor without a
		// step-up, so an SMS-only or email-OTP-only account was a free
		// second-factor enrollment for a hijacked acr=1 session.
		{name: "verified sms phone counts as MFA", user: &User{}, phone: &UserMFAPhone{IsVerified: true}, want: true},
		{name: "verified email OTP counts as MFA", user: &User{}, email: &UserMFAEmail{IsVerified: true}, want: true},
		{name: "unverified sms phone is not MFA", user: &User{}, phone: &UserMFAPhone{}, want: false},
		{name: "unverified email OTP is not MFA", user: &User{}, email: &UserMFAEmail{}, want: false},
		{name: "no factors", user: &User{}, want: false},
		// INVERTED. These three used to return (false, nil) — indistinguishable
		// from a genuinely unprotected account, so a database blip read as "this
		// user has no MFA" and opened the enrollment gate. A security decision on
		// unreadable state must fail CLOSED, which here means surfacing the error.
		{name: "missing user errors rather than reporting no MFA", user: nil, wantErr: true},
		{name: "user lookup error fails closed", userErr: errors.New("db down"), wantErr: true},
		{name: "phone lookup error fails closed", user: &User{}, phoneErr: errors.New("db down"), wantErr: true},
		{name: "email lookup error fails closed", user: &User{}, emailErr: errors.New("db down"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{
				userRepo:     &mockUserRepo{findByID: tt.user, findByIDErr: tt.userErr},
				mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: tt.phone, findByUserIDErr: tt.phoneErr},
				emailOTPRepo: &mockMFAEmailRepo{findByUserID: tt.email, findByUserIDErr: tt.emailErr},
			}

			got, err := svc.UserHasMFA(t.Context(), 42)

			if tt.wantErr {
				require.Error(t, err)
				assert.False(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMFAService_SensitiveActionStepUpRequired(t *testing.T) {
	settingWith := func(cfg string) *mockSecuritySettingRepo {
		return &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
			MFAConfig: datatypes.JSON([]byte(cfg)),
		}}
	}
	newSvc := func(repo *mockSecuritySettingRepo, user *User, userErr error) *mfaService {
		return &mfaService{
			secSettingRepo:      repo,
			userRepo:            &mockUserRepo{findByID: user, findByIDErr: userErr},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{},
			emailOTPRepo:        &mockMFAEmailRepo{},
		}
	}

	t.Run("policy off is not required", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":false}`), &User{UserID: mfaTestUserID, IsTOTPEnabled: true}, nil)

		required, err := svc.SensitiveActionStepUpRequired(t.Context(), mfaTestUserID)

		require.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("policy on with an enrolled factor is required", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":true}`), &User{UserID: mfaTestUserID, IsTOTPEnabled: true}, nil)

		required, err := svc.SensitiveActionStepUpRequired(t.Context(), mfaTestUserID)

		require.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("policy on with no enrolled factor is not required", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":true}`), &User{UserID: mfaTestUserID}, nil)

		required, err := svc.SensitiveActionStepUpRequired(t.Context(), mfaTestUserID)

		require.NoError(t, err)
		assert.False(t, required)
	})

	// INVERTED. An enrollment-state lookup failure used to be swallowed into
	// (false, nil), which RequirePolicyStepUp cannot tell apart from "the policy
	// does not apply" — so its fail-closed 503 branch could never fire and a
	// transient DB fault silently dropped the step-up gate on email / username /
	// password change.
	t.Run("an enrollment-state lookup error fails closed", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":true}`), nil, errors.New("db down"))

		required, err := svc.SensitiveActionStepUpRequired(t.Context(), mfaTestUserID)

		require.Error(t, err)
		assert.False(t, required)
	})
}

func TestNewMFAService(t *testing.T) {
	db, _ := newMockGormDB(t)
	svc := NewMFAService(db, &mockUserRepo{}, &mockMFATOTPSecretRepo{}, &mockMFAWebAuthnCredentialRepo{}, &mockWebAuthnService{}, &mockMFABackupCodeRepo{}, &mockMFAPhoneRepo{}, &mockMFAEmailRepo{}, &mockSMSOtpRepo{}, &mockSecuritySettingRepo{}, &mockAuthEventService{}, authjwt.Minter{})
	require.NotNil(t, svc)
	assert.IsType(t, &mfaService{}, svc)
}

func TestMFAService_BeginTOTPEnrollment(t *testing.T) {
	originalKey := config.AppEncryptionKey
	config.AppEncryptionKey = []byte("12345678901234567890123456789012")
	t.Cleanup(func() { config.AppEncryptionKey = originalKey })

	tests := []struct {
		name    string
		user    *User
		userErr error
		upsert  error
		wantErr string
	}{
		{name: "success", user: &User{UserID: mfaTestUserID, Email: "user@example.com"}},
		{name: "missing user", wantErr: "user not found"},
		{name: "user repo error", userErr: errors.New("db down"), wantErr: "user not found"},
		{name: "upsert error", user: &User{UserID: mfaTestUserID, Email: "user@example.com"}, upsert: errors.New("db down"), wantErr: "failed to store TOTP secret"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{
				userRepo:    &mockUserRepo{findByID: tt.user, findByIDErr: tt.userErr},
				mfaTotpRepo: &mockMFATOTPSecretRepo{upsertErr: tt.upsert},
			}

			got, err := svc.BeginTOTPEnrollment(t.Context(), mfaTestUserID)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, got.Secret)
			assert.Contains(t, got.QRCodeURL, "otpauth://totp/")
		})
	}

	t.Run("totp generation error", func(t *testing.T) {
		original := generateTOTPKey
		t.Cleanup(func() { generateTOTPKey = original })
		generateTOTPKey = func(totp.GenerateOpts) (*otp.Key, error) {
			return nil, errors.New("totp down")
		}
		svc := &mfaService{userRepo: &mockUserRepo{findByID: &User{UserID: mfaTestUserID, Email: "user@example.com"}}}

		_, err := svc.BeginTOTPEnrollment(t.Context(), mfaTestUserID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "TOTP key generation failed")
	})

	t.Run("encryption error", func(t *testing.T) {
		originalKey := config.AppEncryptionKey
		config.AppEncryptionKey = []byte("bad-key")
		t.Cleanup(func() { config.AppEncryptionKey = originalKey })
		svc := &mfaService{
			userRepo:    &mockUserRepo{findByID: &User{UserID: mfaTestUserID, Email: "user@example.com"}},
			mfaTotpRepo: &mockMFATOTPSecretRepo{},
		}

		_, err := svc.BeginTOTPEnrollment(t.Context(), mfaTestUserID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to encrypt TOTP secret")
	})
}

func TestMFAService_FinishTOTPEnrollment(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)

	t.Run("success enables TOTP updates user and creates backup codes", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		svc := &mfaService{
			db:                db,
			mfaTotpRepo:       &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: false}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			authEventService:  events,
		}

		got, err := svc.FinishTOTPEnrollment(t.Context(), mfaTestUserID, code)

		require.NoError(t, err)
		assert.Len(t, got, mfaBackupCodeCount)
		assert.Len(t, events.inputs, 1)
		assertExpectationsMet(t, mock)
	})

	tests := []struct {
		name    string
		record  *UserMFATOTPSecret
		repoErr error
		enable  error
		dbErr   bool
		wantErr string
	}{
		{name: "lookup error", repoErr: errors.New("db down"), wantErr: "TOTP secret lookup failed"},
		{name: "no pending record", wantErr: "no pending TOTP enrollment found"},
		{name: "already enabled", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, wantErr: "no pending TOTP enrollment found"},
		{name: "invalid code", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret)}, wantErr: "invalid TOTP code"},
		{name: "enable error", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret)}, enable: errors.New("db down"), wantErr: "failed to enable TOTP"},
		{name: "user update error", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret)}, dbErr: true, wantErr: "failed to update user MFA status"},
		{name: "backup code delete error", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret)}, wantErr: "failed to delete existing backup codes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			if tt.dbErr || tt.name == "backup code delete error" {
				mock.ExpectBegin()
				if tt.dbErr {
					expectMFAUpdate(mock, "users").WillReturnError(errors.New("db down"))
					mock.ExpectRollback()
				} else {
					expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
					mock.ExpectCommit()
				}
			}
			svc := &mfaService{
				db:                db,
				mfaTotpRepo:       &mockMFATOTPSecretRepo{findByUserID: tt.record, findByUserIDErr: tt.repoErr, enableErr: tt.enable},
				mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: map[bool]error{true: errors.New("db down")}[tt.name == "backup code delete error"]},
				authEventService:  &mockAuthEventService{},
			}
			useCode := code
			if tt.name == "invalid code" {
				useCode = "000000"
			}

			_, err := svc.FinishTOTPEnrollment(t.Context(), mfaTestUserID, useCode)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assertExpectationsMet(t, mock)
		})
	}
}

func TestMFAService_VerifyTOTP(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)

	tests := []struct {
		name     string
		record   *UserMFATOTPSecret
		repoErr  error
		accepted bool
		markErr  error
		code     string
		want     bool
		wantErr  string
	}{
		{name: "valid code accepted", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, accepted: true, code: code, want: true},
		{name: "replay rejected without error", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, accepted: false, code: code, want: false},
		{name: "invalid code", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, code: "000000", want: false},
		{name: "lookup error", repoErr: errors.New("db down"), wantErr: "TOTP lookup failed"},
		{name: "not enabled", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: false}, wantErr: "TOTP is not enabled"},
		{name: "mark step error", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, code: code, markErr: errors.New("db down"), wantErr: "failed to update TOTP last-used step"},
		{name: "invalid secret", record: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, "%"), IsEnabled: true}, code: code, wantErr: "invalid TOTP code"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{mfaTotpRepo: &mockMFATOTPSecretRepo{findByUserID: tt.record, findByUserIDErr: tt.repoErr, markAccepted: tt.accepted, markStepErr: tt.markErr}}

			got, err := svc.VerifyTOTP(t.Context(), mfaTestUserID, tt.code)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("rate limited", func(t *testing.T) {
		original := checkMFARateLimit
		t.Cleanup(func() { checkMFARateLimit = original })
		checkMFARateLimit = func(string) error { return errors.New("locked") }
		svc := &mfaService{mfaTotpRepo: &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}}}

		_, err := svc.VerifyTOTP(t.Context(), mfaTestUserID, code)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "too many attempts")
	})
}

func TestMFAService_SyncMFAState(t *testing.T) {
	t.Run("no-op while a primary factor remains", func(t *testing.T) {
		// No DB ops expected: a TOTP factor is still active.
		db, mock := newMockGormDB(t)
		svc := &mfaService{
			db:                db,
			userRepo:          &mockUserRepo{findByID: &User{UserID: mfaTestUserID, IsTOTPEnabled: true}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: errors.New("must not be called")},
			mfaPhoneRepo:      &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
		}

		require.NoError(t, svc.SyncMFAState(t.Context(), mfaTestUserID))
		assertExpectationsMet(t, mock)
	})

	t.Run("purges backup codes when no factor remains; leaves first_mfa_enrolled_at intact", func(t *testing.T) {
		// first_mfa_enrolled_at is set-once and never cleared, so SyncMFAState
		// issues no UPDATE on users — it only purges backup codes via the repo.
		db, mock := newMockGormDB(t)
		svc := &mfaService{
			db:                db,
			userRepo:          &mockUserRepo{findByID: &User{UserID: mfaTestUserID}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			mfaPhoneRepo:      &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
		}

		require.NoError(t, svc.SyncMFAState(t.Context(), mfaTestUserID))
		assertExpectationsMet(t, mock)
	})

	t.Run("backup code delete error surfaces", func(t *testing.T) {
		svc := &mfaService{
			userRepo:          &mockUserRepo{findByID: &User{UserID: mfaTestUserID}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: errors.New("db down")},
			mfaPhoneRepo:      &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
		}

		err := svc.SyncMFAState(t.Context(), mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to delete backup codes")
	})
}

func TestMFAService_EnrolledMFAMethods(t *testing.T) {
	t.Run("returns all active factors in canonical order", func(t *testing.T) {
		svc := &mfaService{
			userRepo:     &mockUserRepo{findByID: &User{UserID: mfaTestUserID, IsTOTPEnabled: true, IsWebAuthnEnabled: true}},
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{Phone: "+15550001111", IsVerified: true}}, emailOTPRepo: &mockMFAEmailRepo{},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: bcryptHash(t, "aaa")}}},
		}
		got, err := svc.EnrolledMFAMethods(t.Context(), mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, []string{"totp", "webauthn", "sms", "backup_code"}, got)
	})

	t.Run("no active factor returns empty", func(t *testing.T) {
		svc := &mfaService{
			userRepo:     &mockUserRepo{findByID: &User{UserID: mfaTestUserID}},
			mfaPhoneRepo: &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
		}
		got, err := svc.EnrolledMFAMethods(t.Context(), mfaTestUserID)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestMFAService_VerifyFactorSMS(t *testing.T) {
	originalRL := checkMFARateLimit
	t.Cleanup(func() { checkMFARateLimit = originalRL })
	checkMFARateLimit = func(string) error { return nil }

	t.Run("policy disabled blocks stale SMS verification", func(t *testing.T) {
		svc := &mfaService{secSettingRepo: &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
			MFAConfig: datatypes.JSON([]byte(`{"mode":"disabled","allowed_methods":["sms"],"allow_sms":true}`)),
		}}}

		_, err := svc.verifyFactor(t.Context(), mfaTestUserID, "sms", "123456", nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "sms MFA is not permitted by tenant policy")
	})

	t.Run("verifies against the MFA phone record, not users.phone", func(t *testing.T) {
		svc := &mfaService{
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{Phone: "+15550001111", IsVerified: true}}, emailOTPRepo: &mockMFAEmailRepo{},
			smsOtpRepo: &mockSMSOtpRepo{findValid: &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("123456")}},
		}
		amr, err := svc.verifyFactor(t.Context(), mfaTestUserID, "sms", "123456", nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"pwd", "sms"}, amr)
	})

	t.Run("no verified MFA phone is rejected", func(t *testing.T) {
		svc := &mfaService{mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: nil}, emailOTPRepo: &mockMFAEmailRepo{}}
		_, err := svc.verifyFactor(t.Context(), mfaTestUserID, "sms", "123456", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no verified phone on file")
	})

	// AUN-015: the code is looked up for this user under the MFA purpose, so
	// another account's code for the same number, or an SMS-login code, misses.
	t.Run("looks the code up by owner and MFA purpose", func(t *testing.T) {
		otps := &mockSMSOtpRepo{findValid: &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("123456")}}
		svc := &mfaService{
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{Phone: "+15550001111", IsVerified: true}}, emailOTPRepo: &mockMFAEmailRepo{},
			smsOtpRepo: otps,
		}
		_, err := svc.verifyFactor(t.Context(), mfaTestUserID, "sms", "123456", nil)
		require.NoError(t, err)
		assert.Equal(t, mfaTestUserID, otps.gotUserID)
		assert.Equal(t, "sms", otps.gotChannel)
	})

	// AUN-010: losing the consume race is a failed verification, not a 500.
	t.Run("already consumed code is unauthorized", func(t *testing.T) {
		svc := &mfaService{
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{Phone: "+15550001111", IsVerified: true}}, emailOTPRepo: &mockMFAEmailRepo{},
			smsOtpRepo: &mockSMSOtpRepo{findValid: &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("123456")}, markUsedErr: notifier.ErrOTPAlreadyUsed},
		}
		_, err := svc.verifyFactor(t.Context(), mfaTestUserID, "sms", "123456", nil)
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauthorized)
	})

	t.Run("invalid code is rejected", func(t *testing.T) {
		svc := &mfaService{
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{Phone: "+15550001111", IsVerified: true}}, emailOTPRepo: &mockMFAEmailRepo{},
			smsOtpRepo: &mockSMSOtpRepo{findValid: &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("999999")}},
		}
		_, err := svc.verifyFactor(t.Context(), mfaTestUserID, "sms", "123456", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid SMS code")
	})
}

func TestMFAService_BeginWebAuthnLoginPolicyGate(t *testing.T) {
	t.Run("disabled policy blocks login ceremony", func(t *testing.T) {
		svc := &mfaService{
			secSettingRepo: &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"disabled","allowed_methods":["webauthn"]}`)),
			}},
			webAuthnSvc: &mockWebAuthnService{beginAuthenticationFn: func(context.Context, int64) (*protocol.CredentialAssertion, error) {
				t.Fatal("WebAuthn ceremony should not start when disabled")
				return nil, nil
			}},
		}

		_, err := svc.BeginWebAuthnLogin(t.Context(), mfaTestUserID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "WebAuthn MFA is not permitted by tenant policy")
	})

	t.Run("allowed policy starts login ceremony", func(t *testing.T) {
		svc := &mfaService{
			secSettingRepo: &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"optional","allowed_methods":["webauthn"]}`)),
			}},
			webAuthnSvc: &mockWebAuthnService{beginAuthenticationFn: func(_ context.Context, userID int64) (*protocol.CredentialAssertion, error) {
				assert.Equal(t, mfaTestUserID, userID)
				return &protocol.CredentialAssertion{}, nil
			}},
		}

		got, err := svc.BeginWebAuthnLogin(t.Context(), mfaTestUserID)

		require.NoError(t, err)
		assert.NotEmpty(t, got)
	})
}

// IDP-005: adding or removing a sign-in factor mails the account holder.
func TestMFAService_FactorChangesNotifyTheOwner(t *testing.T) {
	orig := email.SendEmail
	t.Cleanup(func() { email.SendEmail = orig })
	var sent []email.SendEmailParams
	email.SendEmail = func(_ context.Context, _ *gorm.DB, p email.SendEmailParams) error {
		sent = append(sent, p)
		return nil
	}
	owner := &User{UserID: mfaTestUserID, TenantID: 4, Email: "owner@example.com", IsTOTPEnabled: true}
	svc := &mfaService{
		userRepo:     &mockUserRepo{findByID: owner},
		mfaPhoneRepo: &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
	}

	require.NoError(t, svc.DisableSMS(t.Context(), mfaTestUserID))
	require.NoError(t, svc.DisableEmailOTP(t.Context(), mfaTestUserID))

	require.Len(t, sent, 2)
	for _, m := range sent {
		assert.Equal(t, "owner@example.com", m.To)
		assert.Equal(t, int64(4), m.TenantID)
		assert.Contains(t, m.BodyPlain, email.NoticeMFARemoved)
	}
}

func TestMFAService_DisableAndRegenerateBackupCodes(t *testing.T) {
	t.Run("disable success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		// DisableTOTP writes is_totp_enabled = false. SyncMFAState then only
		// purges backup codes (via the repo) — it no longer clears
		// first_mfa_enrolled_at, so there is a single users UPDATE.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		svc := &mfaService{
			db:                db,
			userRepo:          &mockUserRepo{findByID: &User{UserID: mfaTestUserID}},
			mfaTotpRepo:       &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			mfaPhoneRepo:      &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.DisableTOTP(t.Context(), mfaTestUserID))

		assert.Len(t, events.inputs, 1)
		assertExpectationsMet(t, mock)
	})

	for _, tt := range []struct {
		name    string
		totpErr error
		codeErr error
		dbErr   bool
		wantErr string
	}{
		{name: "disable repo error", totpErr: errors.New("db down"), wantErr: "failed to disable TOTP"},
		{name: "delete codes error", codeErr: errors.New("db down"), wantErr: "failed to delete backup codes"},
		{name: "update user error", dbErr: true, wantErr: "failed to update user TOTP state"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			if tt.dbErr {
				mock.ExpectBegin()
				expectMFAUpdate(mock, "users").WillReturnError(errors.New("db down"))
				mock.ExpectRollback()
			}
			svc := &mfaService{db: db, mfaTotpRepo: &mockMFATOTPSecretRepo{disableErr: tt.totpErr}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: tt.codeErr}, authEventService: &mockAuthEventService{}}

			err := svc.DisableTOTP(t.Context(), mfaTestUserID)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assertExpectationsMet(t, mock)
		})
	}

	t.Run("regenerate success and generator error", func(t *testing.T) {
		original := generateBackupCodeString
		t.Cleanup(func() { generateBackupCodeString = original })
		generateBackupCodeString = func(int) (string, error) { return "backup-code", nil }
		svc := &mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{}}
		got, err := svc.RegenerateBackupCodes(t.Context(), mfaTestUserID)
		require.NoError(t, err)
		assert.Len(t, got, mfaBackupCodeCount)

		generateBackupCodeString = func(int) (string, error) { return "", errors.New("rng down") }
		_, err = svc.RegenerateBackupCodes(t.Context(), mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "backup code generation failed")
	})

	t.Run("regenerate hash error", func(t *testing.T) {
		original := hashBackupCodePassword
		t.Cleanup(func() { hashBackupCodePassword = original })
		hashBackupCodePassword = func([]byte, int) ([]byte, error) { return nil, errors.New("bcrypt down") }

		_, err := (&mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{}}).RegenerateBackupCodes(t.Context(), mfaTestUserID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "backup code hashing failed")
	})

	t.Run("regenerate delete and storage errors", func(t *testing.T) {
		_, err := (&mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: errors.New("db down")}}).RegenerateBackupCodes(t.Context(), mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to delete existing backup codes")

		_, err = (&mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{createBulkErr: errors.New("db down")}}).RegenerateBackupCodes(t.Context(), mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "backup code storage failed")
	})
}

func TestMFAService_AdminResetMFA(t *testing.T) {
	t.Run("success clears all factors", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectUserTenantIDLookup(mock, 1)
		mock.ExpectBegin()
		expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		// AUN-018: a reset withdraws every "trusted device" MFA skip.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		svc := &mfaService{
			db:                  db,
			userRepo:            &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}},
			mfaTotpRepo:         &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.AdminResetMFA(t.Context(), mfaTestUserUUID.String(), 99, 1))

		require.Len(t, events.inputs, 1)
		// PLT-013: labelled as an MFA reset, not "token created".
		assert.Equal(t, "authn_mfa_reset", events.inputs[0].EventType)
		assertExpectationsMet(t, mock)
	})

	tests := []struct {
		name    string
		user    *User
		userErr error
		totpErr error
		codeErr error
		webErr  error
		dbErr   bool
		wantErr string
	}{
		{name: "missing user", wantErr: "target user not found"},
		{name: "user error", userErr: errors.New("db down"), wantErr: "target user not found"},
		{name: "totp error", user: &User{UserID: mfaTestUserID}, totpErr: errors.New("db down"), wantErr: "failed to disable target TOTP"},
		{name: "backup code error", user: &User{UserID: mfaTestUserID}, codeErr: errors.New("db down"), wantErr: "failed to delete target backup codes"},
		{name: "webauthn error", user: &User{UserID: mfaTestUserID}, webErr: errors.New("db down"), wantErr: "failed to delete target WebAuthn credentials"},
		{name: "db update error", user: &User{UserID: mfaTestUserID}, dbErr: true, wantErr: "failed to reset user MFA status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newMockGormDB(t)
			// A resolvable target user reaches the (now fail-closed) tenant guard,
			// which requires the target's tenant to match the caller's.
			if tt.user != nil {
				expectUserTenantIDLookup(mock, 1)
			}
			if tt.dbErr {
				mock.ExpectBegin()
				expectMFAUpdate(mock, "users").WillReturnError(errors.New("db down"))
				mock.ExpectRollback()
			}
			svc := &mfaService{
				db:                  db,
				userRepo:            &mockUserRepo{findByUUID: tt.user, findUUIDErr: tt.userErr},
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
		expectUserTenantIDLookup(mock, 1)
		// AdminResetMFAMethod writes is_totp_enabled = false. SyncMFAState then
		// only purges backup codes (via the repo) — it no longer clears
		// first_mfa_enrolled_at, so there is a single users UPDATE.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		// AUN-018: a reset withdraws every "trusted device" MFA skip.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		svc := &mfaService{
			db:                  db,
			userRepo:            &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID}},
			mfaTotpRepo:         &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1))

		assert.Len(t, events.inputs, 1)
		assertExpectationsMet(t, mock)
	})

	t.Run("missing user", func(t *testing.T) {
		svc := &mfaService{userRepo: &mockUserRepo{findByUUID: nil}}
		err := svc.AdminResetMFAMethod(t.Context(), mfaTestUserUUID.String(), "totp", 99, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "target user not found")
	})

	t.Run("unsupported method", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectUserTenantIDLookup(mock, 1)
		svc := &mfaService{db: db, userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}}}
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
			expectUserTenantIDLookup(mock, 1)
			svc := &mfaService{
				db:                  db,
				userRepo:            &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}},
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

func TestMFAService_SelfResetMFA(t *testing.T) {
	t.Run("success clears all own factors", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expectMFAUpdate(mock, "users").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		// AUN-018: a reset withdraws every "trusted device" MFA skip.
		mock.ExpectBegin()
		expectMFAUpdate(mock, "user_trusted_devices").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		events := &mockAuthEventService{}
		svc := &mfaService{
			db:                  db,
			mfaTotpRepo:         &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.SelfResetMFA(t.Context(), mfaTestUserID))

		assert.Len(t, events.inputs, 1)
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
			if tt.dbErr {
				mock.ExpectBegin()
				expectMFAUpdate(mock, "users").WillReturnError(errors.New("db down"))
				mock.ExpectRollback()
			}
			svc := &mfaService{
				db:                  db,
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

func TestMFAService_StepUp(t *testing.T) {
	t.Run("issue challenge success and error", func(t *testing.T) {
		original := generateStepUpChallengeToken
		t.Cleanup(func() { generateStepUpChallengeToken = original })
		generateStepUpChallengeToken = func(_ context.Context, userUUID string, ttl time.Duration, allowedMethods ...[]string) (string, error) {
			assert.Equal(t, mfaTestUserUUID.String(), userUUID)
			assert.Equal(t, stepUpChallengeTTL, ttl)
			assert.Equal(t, []string{"totp"}, allowedMethods[0])
			return "challenge", nil
		}
		svc := &mfaService{userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}}}
		got, err := svc.IssueStepUpChallenge(t.Context(), mfaTestUserUUID.String(), []string{"totp"})
		require.NoError(t, err)
		assert.Equal(t, "challenge", got.ChallengeToken)

		generateStepUpChallengeToken = func(context.Context, string, time.Duration, ...[]string) (string, error) {
			return "", errors.New("jwt down")
		}
		_, err = svc.IssueStepUpChallenge(t.Context(), mfaTestUserUUID.String(), []string{"totp"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "step-up challenge generation failed")
	})

	t.Run("issue challenge filters disabled methods and prefers configured method", func(t *testing.T) {
		original := generateStepUpChallengeToken
		t.Cleanup(func() { generateStepUpChallengeToken = original })
		generateStepUpChallengeToken = func(_ context.Context, userUUID string, ttl time.Duration, allowedMethods ...[]string) (string, error) {
			assert.Equal(t, mfaTestUserUUID.String(), userUUID)
			assert.Equal(t, []string{"webauthn", "totp"}, allowedMethods[0])
			return "challenge", nil
		}
		svc := &mfaService{
			userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}},
			secSettingRepo: &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"optional","allowed_methods":["totp","webauthn"],"preferred_method":"webauthn"}`)),
			}},
		}

		got, err := svc.IssueStepUpChallenge(t.Context(), mfaTestUserUUID.String(), []string{"totp", "sms", "webauthn"})

		require.NoError(t, err)
		assert.Equal(t, []string{"webauthn", "totp"}, got.AllowedMethods)
	})

	t.Run("issue challenge rejects when policy disables every requested method", func(t *testing.T) {
		svc := &mfaService{
			userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}},
			secSettingRepo: &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"disabled","allowed_methods":["totp"]}`)),
			}},
		}

		_, err := svc.IssueStepUpChallenge(t.Context(), mfaTestUserUUID.String(), []string{"totp"})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "no MFA methods are permitted by tenant policy")
	})

	t.Run("verify backup code success and errors", func(t *testing.T) {
		hash, err := bcrypt.GenerateFromPassword([]byte("backup-code"), bcrypt.DefaultCost)
		require.NoError(t, err)
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		var issued *authjwt.AccessTokenOptions
		stepUpMint := &mockAccessTokenMinter{mintFn: func(_ context.Context, req authjwt.AccessTokenRequest) (string, error) {
			opts := req.Options
			issued = opts
			return "access", nil
		}}
		events := &mockAuthEventService{}
		svc := &mfaService{
			minter:            stepUpMint,
			userRepo:          &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: string(hash)}}},
			authEventService:  events,
		}

		got, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, "access", got.AccessToken)
		// AUN-021: the step-up gates measure freshness from auth_time, so the
		// elevated token must carry the time the factor was just proven.
		require.NotNil(t, issued)
		assert.WithinDuration(t, time.Now(), issued.AuthTime, 5*time.Second)
		assert.Len(t, events.inputs, 1)

		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) { return nil, errors.New("bad token") }
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "bad", Method: "backup_code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired")

		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) { return jwtlib.MapClaims{}, nil }
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing sub")
	})

	t.Run("verify step-up rejects subject and method problems", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
		}

		svc := &mfaService{userRepo: &mockUserRepo{findByUUID: nil}}
		_, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown user")

		svc.userRepo = &mockUserRepo{findByUUID: &User{UserID: 99}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not match")

		svc.userRepo = &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "method not allowed")
	})

	t.Run("verify totp path success and failure", func(t *testing.T) {
		secret := "JBSWY3DPEHPK3PXP"
		code, err := totp.GenerateCode(secret, time.Now())
		require.NoError(t, err)
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
		}
		stepUpMint := &mockAccessTokenMinter{mintFn: func(_ context.Context, _ authjwt.AccessTokenRequest) (string, error) {
			return "access", nil
		}}
		svc := &mfaService{
			minter:           stepUpMint,
			userRepo:         &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
			mfaTotpRepo:      &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
			authEventService: &mockAuthEventService{},
		}
		got, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: code}, mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, "access", got.AccessToken)

		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: "000000"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid TOTP code")
	})

	t.Run("verify backup code error paths after allowed method", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		svc := &mfaService{
			userRepo:          &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnusedErr: errors.New("db down")},
		}
		_, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "bad"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "backup code lookup failed")

		svc.mfaBackupCodeRepo = &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: "bad-hash"}}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "bad"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid backup code")

		hash, hashErr := bcrypt.GenerateFromPassword([]byte("backup-code"), bcrypt.DefaultCost)
		require.NoError(t, hashErr)
		svc.mfaBackupCodeRepo = &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: string(hash)}}, markUsedErr: errors.New("db down")}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to mark backup code used")
	})

	t.Run("verify backup code rate limited", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		originalRateLimit := checkMFARateLimit
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
			checkMFARateLimit = originalRateLimit
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		checkMFARateLimit = func(string) error { return errors.New("locked") }
		svc := &mfaService{userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}}}

		_, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "too many attempts")
	})

	t.Run("verify final user lookup and token generation errors", func(t *testing.T) {
		hash, err := bcrypt.GenerateFromPassword([]byte("backup-code"), bcrypt.DefaultCost)
		require.NoError(t, err)
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		svc := &mfaService{
			userRepo:          &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByIDErr: errors.New("db down")},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: string(hash)}}},
		}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user lookup failed")

		svc.userRepo = &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}}
		svc.minter = &mockAccessTokenMinter{mintFn: func(_ context.Context, _ authjwt.AccessTokenRequest) (string, error) {
			return "", errors.New("jwt down")
		}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "token generation failed")

		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "sms", Code: "123456"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "method not allowed")
	})

	// INVERTED. This used to assert that a token with NO allowed_methods claim
	// fell through to the method switch ("unsupported MFA method" for "xyz"),
	// which is the visible symptom of stepUpMethodAllowed returning true for a
	// missing claim — a "legacy" token authorised every method, including ones
	// tenant policy disallows. A claimless token now authorises nothing.
	t.Run("verify rejects any method when the token carries no allowed_methods", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String()}, nil
		}
		svc := &mfaService{userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}}}

		_, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "xyz", Code: "123456"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "method not allowed")

		// Not just the unknown method — a perfectly valid one is refused too.
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: "123456"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "method not allowed")
	})

	// Regression: the access-token generator rejects empty client_id/provider_id,
	// so the elevated token must inherit them from the caller's session claims.
	// Without this, every step-up 500s and acr=2 is unreachable.
	t.Run("verify forwards session client/provider/scope into elevated token", func(t *testing.T) {
		secret := "JBSWY3DPEHPK3PXP"
		code, err := totp.GenerateCode(secret, time.Now())
		require.NoError(t, err)
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
		}
		var gotSub, gotClient, gotProvider, gotScope, gotSession string
		stepUpMint := &mockAccessTokenMinter{mintFn: func(_ context.Context, req authjwt.AccessTokenRequest) (string, error) {
			sub := req.Subject
			scope := req.Scope
			clientID := req.ClientID
			providerID := req.Realm
			opts := req.Options
			gotSub, gotClient, gotProvider, gotScope = sub, clientID, providerID, scope
			if opts != nil {
				gotSession = opts.SessionID
			}
			return "access", nil
		}}
		svc := &mfaService{
			minter:           stepUpMint,
			userRepo:         &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
			mfaTotpRepo:      &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
			authEventService: &mockAuthEventService{},
		}

		// The original session subject (user_identities.sub) is NOT the user UUID;
		// the elevated token must keep it so UserContextMiddleware resolves the user.
		ctx := middleware.ContextWithJWTClaims(t.Context(), &middleware.JWTClaims{
			Sub:        "identity-sub-001",
			ClientID:   "client-123",
			ProviderID: "provider-456",
			Scope:      "openid profile",
			SessionID:  "session-789",
		})
		_, err = svc.VerifyStepUp(ctx, StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: code}, mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, "identity-sub-001", gotSub)
		assert.NotEqual(t, mfaTestUserUUID.String(), gotSub, "elevated token must keep the original sub, not the user UUID")
		assert.Equal(t, "client-123", gotClient)
		assert.Equal(t, "provider-456", gotProvider)
		assert.Equal(t, "openid profile", gotScope)
		assert.Equal(t, "session-789", gotSession)
	})

	t.Run("verify webauthn step-up success and amr mapping", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		originalParse := parseWebAuthnRequestResponse
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
			parseWebAuthnRequestResponse = originalParse
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"webauthn"}}, nil
		}
		parseWebAuthnRequestResponse = func(io.Reader) (*protocol.ParsedCredentialAssertionData, error) {
			return &protocol.ParsedCredentialAssertionData{}, nil
		}
		var gotAMR []string
		stepUpMint := &mockAccessTokenMinter{mintFn: func(_ context.Context, req authjwt.AccessTokenRequest) (string, error) {
			opts := req.Options
			if opts != nil {
				gotAMR = opts.AMR
			}
			return "access", nil
		}}

		// Backup-eligible (synced) passkey → software key (swk).
		svc := &mfaService{
			minter:   stepUpMint,
			userRepo: &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
			webAuthnSvc: &mockWebAuthnService{finishAuthenticationFn: func(context.Context, int64, *protocol.ParsedCredentialAssertionData) (*UserMFAWebAuthnCredential, error) {
				return &UserMFAWebAuthnCredential{IsBackupEligible: true}, nil
			}},
			authEventService: &mockAuthEventService{},
		}
		got, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "webauthn", Assertion: []byte(`{}`)}, mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, "access", got.AccessToken)
		assert.Equal(t, []string{"pwd", "user", "swk"}, gotAMR)

		// Device-bound passkey → hardware key (hwk).
		svc.webAuthnSvc = &mockWebAuthnService{finishAuthenticationFn: func(context.Context, int64, *protocol.ParsedCredentialAssertionData) (*UserMFAWebAuthnCredential, error) {
			return &UserMFAWebAuthnCredential{IsBackupEligible: false}, nil
		}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "webauthn", Assertion: []byte(`{}`)}, mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, []string{"pwd", "user", "hwk"}, gotAMR)
	})

	t.Run("verify webauthn step-up error paths", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		originalParse := parseWebAuthnRequestResponse
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
			parseWebAuthnRequestResponse = originalParse
		})
		validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"webauthn"}}, nil
		}
		base := func() *mfaService {
			return &mfaService{
				userRepo:    &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
				webAuthnSvc: &mockWebAuthnService{},
			}
		}

		// Missing assertion.
		_, err := base().VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "webauthn"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "assertion is required")

		// WebAuthn service not wired.
		svcNoWA := base()
		svcNoWA.webAuthnSvc = nil
		_, err = svcNoWA.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "webauthn", Assertion: []byte(`{}`)}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not available")

		// Malformed assertion.
		parseWebAuthnRequestResponse = func(io.Reader) (*protocol.ParsedCredentialAssertionData, error) {
			return nil, errors.New("bad assertion")
		}
		_, err = base().VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "webauthn", Assertion: []byte(`{`)}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid WebAuthn assertion")

		// Assertion verification fails.
		parseWebAuthnRequestResponse = func(io.Reader) (*protocol.ParsedCredentialAssertionData, error) {
			return &protocol.ParsedCredentialAssertionData{}, nil
		}
		svcFail := base()
		svcFail.webAuthnSvc = &mockWebAuthnService{finishAuthenticationFn: func(context.Context, int64, *protocol.ParsedCredentialAssertionData) (*UserMFAWebAuthnCredential, error) {
			return nil, apperror.NewUnauthorized("WebAuthn authentication failed")
		}}
		_, err = svcFail.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "webauthn", Assertion: []byte(`{}`)}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "WebAuthn authentication failed")
	})
}

type mockBaseRepositoryMethods[T any] struct{}

func (mockBaseRepositoryMethods[T]) Create(context.Context, *T) (*T, error)          { return nil, nil }
func (mockBaseRepositoryMethods[T]) CreateOrUpdate(context.Context, *T) (*T, error)  { return nil, nil }
func (mockBaseRepositoryMethods[T]) FindAll(context.Context, ...string) ([]T, error) { return nil, nil }
func (mockBaseRepositoryMethods[T]) FindByUUID(context.Context, any, ...string) (*T, error) {
	return nil, nil
}
func (mockBaseRepositoryMethods[T]) FindByUUIDs(context.Context, []string, ...string) ([]T, error) {
	return nil, nil
}
func (mockBaseRepositoryMethods[T]) FindByID(context.Context, any, ...string) (*T, error) {
	return nil, nil
}
func (mockBaseRepositoryMethods[T]) UpdateByUUID(context.Context, any, any) (*T, error) {
	return nil, nil
}
func (mockBaseRepositoryMethods[T]) UpdateByID(context.Context, any, any) (*T, error) {
	return nil, nil
}
func (mockBaseRepositoryMethods[T]) DeleteByUUID(context.Context, any) error { return nil }
func (mockBaseRepositoryMethods[T]) DeleteByID(context.Context, any) error   { return nil }
func (mockBaseRepositoryMethods[T]) Paginate(context.Context, map[string]any, int, int, ...string) (*PaginationResult[T], error) {
	return nil, nil
}

type mockUserRepo struct {
	mockBaseRepositoryMethods[User]
	findByID    *User
	findByIDErr error
	findByUUID  *User
	findUUIDErr error
}

func (m *mockUserRepo) WithTx(*gorm.DB) UserRepository { return m }

func (m *mockUserRepo) FindByID(context.Context, any, ...string) (*User, error) {
	return m.findByID, m.findByIDErr
}

func (m *mockUserRepo) FindByUUID(context.Context, any, ...string) (*User, error) {
	return m.findByUUID, m.findUUIDErr
}

type mockMFABackupCodeRepo struct {
	mockBaseRepositoryMethods[UserMFABackupCode]
	findUnused    []UserMFABackupCode
	findUnusedErr error
	createBulkErr error
	deleteAllErr  error
	markUsedErr   error
}

func (m *mockMFABackupCodeRepo) WithTx(*gorm.DB) UserMFABackupCodeRepository { return m }
func (m *mockMFABackupCodeRepo) CreateBulk(context.Context, []*UserMFABackupCode) error {
	return m.createBulkErr
}
func (m *mockMFABackupCodeRepo) FindUnusedByUserID(context.Context, int64) ([]UserMFABackupCode, error) {
	return m.findUnused, m.findUnusedErr
}
func (m *mockMFABackupCodeRepo) MarkUsed(context.Context, int64) error { return m.markUsedErr }
func (m *mockMFABackupCodeRepo) DeleteAllByUserID(context.Context, int64) error {
	return m.deleteAllErr
}

type mockMFAWebAuthnCredentialRepo struct {
	mockBaseRepositoryMethods[UserMFAWebAuthnCredential]
	findByUserID    []UserMFAWebAuthnCredential
	findByUserIDErr error
	deleteAllErr    error
	deleteErr       error
	createErr       error
	findByKeyID     *UserMFAWebAuthnCredential
	findByKeyIDErr  error
	signCountErr    error
	lastUsedErr     error
}

func (m *mockMFAWebAuthnCredentialRepo) WithTx(*gorm.DB) UserMFAWebAuthnCredentialRepository {
	return m
}
func (m *mockMFAWebAuthnCredentialRepo) FindByUserID(context.Context, int64) ([]UserMFAWebAuthnCredential, error) {
	return m.findByUserID, m.findByUserIDErr
}
func (m *mockMFAWebAuthnCredentialRepo) FindByCredentialKeyID(context.Context, string) (*UserMFAWebAuthnCredential, error) {
	return m.findByKeyID, m.findByKeyIDErr
}
func (m *mockMFAWebAuthnCredentialRepo) CreateCredential(context.Context, *UserMFAWebAuthnCredential) error {
	return m.createErr
}
func (m *mockMFAWebAuthnCredentialRepo) UpdateSignCount(context.Context, int64, int64) error {
	return m.signCountErr
}
func (m *mockMFAWebAuthnCredentialRepo) UpdateLastUsed(context.Context, int64) error {
	return m.lastUsedErr
}
func (m *mockMFAWebAuthnCredentialRepo) DeleteCredentialByID(context.Context, int64, int64) error {
	return m.deleteErr
}
func (m *mockMFAWebAuthnCredentialRepo) DeleteAllByUserID(context.Context, int64) error {
	return m.deleteAllErr
}

type mockSecuritySettingRepo struct {
	mockBaseRepositoryMethods[secpolicy.SecuritySetting]
	findByTenantID    *secpolicy.SecuritySetting
	findByTenantIDErr error
}

func (m *mockSecuritySettingRepo) WithTx(*gorm.DB) secpolicy.SecuritySettingRepository { return m }
func (m *mockSecuritySettingRepo) FindByTenantID(context.Context, int64) (*secpolicy.SecuritySetting, error) {
	return m.findByTenantID, m.findByTenantIDErr
}
func (m *mockSecuritySettingRepo) FindDefaultByTenantID(int64) (*secpolicy.SecuritySetting, error) {
	return nil, nil
}
func (m *mockSecuritySettingRepo) FindPaginated(context.Context, secpolicy.SecuritySettingRepositoryGetFilter) (*PaginationResult[secpolicy.SecuritySetting], error) {
	return nil, nil
}
func (m *mockSecuritySettingRepo) IncrementVersion(context.Context, int64) error { return nil }
func (m *mockSecuritySettingRepo) LockByTenantID(context.Context, int64) error   { return nil }

type mockMFATOTPSecretRepo struct {
	mockBaseRepositoryMethods[UserMFATOTPSecret]
	findByUserID    *UserMFATOTPSecret
	findByUserIDErr error
	upsertErr       error
	enableErr       error
	disableErr      error
	markAccepted    bool
	markStepErr     error
}

func (m *mockMFATOTPSecretRepo) WithTx(*gorm.DB) UserMFATOTPSecretRepository { return m }
func (m *mockMFATOTPSecretRepo) FindByUserID(context.Context, int64) (*UserMFATOTPSecret, error) {
	return m.findByUserID, m.findByUserIDErr
}
func (m *mockMFATOTPSecretRepo) Upsert(context.Context, *UserMFATOTPSecret) error { return m.upsertErr }
func (m *mockMFATOTPSecretRepo) Enable(context.Context, int64) error              { return m.enableErr }
func (m *mockMFATOTPSecretRepo) Disable(context.Context, int64) error             { return m.disableErr }
func (m *mockMFATOTPSecretRepo) UpdateLastUsed(context.Context, int64) error      { return nil }
func (m *mockMFATOTPSecretRepo) MarkStepUsed(context.Context, int64, int64) (bool, error) {
	return m.markAccepted, m.markStepErr
}
func (m *mockMFATOTPSecretRepo) DeleteByUserID(context.Context, int64) error { return nil }

type mockSMSOtpRepo struct {
	mockBaseRepositoryMethods[notifier.UserOTP]
	findValid     *notifier.UserOTP
	findValidErr  error
	recordFailErr error
	markUsedErr   error
	// gotUserID / gotChannel record the key of the last FindValid call.
	gotUserID  int64
	gotChannel string
}

func (m *mockSMSOtpRepo) WithTx(*gorm.DB) notifier.UserOTPRepository { return m }
func (m *mockSMSOtpRepo) FindValid(_ context.Context, userID int64, channel, recipient string) (*notifier.UserOTP, error) {
	m.gotUserID, m.gotChannel = userID, channel
	return m.findValid, m.findValidErr
}
func (m *mockSMSOtpRepo) FindValidByUserAndChannel(context.Context, int64, string) (*notifier.UserOTP, error) {
	return m.findValid, m.findValidErr
}
func (m *mockSMSOtpRepo) RecordFailure(context.Context, int64, int) error         { return m.recordFailErr }
func (m *mockSMSOtpRepo) MarkUsed(context.Context, int64) error                   { return m.markUsedErr }
func (m *mockSMSOtpRepo) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }

type mockMFAPhoneRepo struct {
	mockBaseRepositoryMethods[UserMFAPhone]
	findByUserID    *UserMFAPhone
	findByUserIDErr error
	deleteErr       error
}

func (m *mockMFAPhoneRepo) WithTx(*gorm.DB) UserMFAPhoneRepository { return m }
func (m *mockMFAPhoneRepo) FindByUserID(context.Context, int64) (*UserMFAPhone, error) {
	return m.findByUserID, m.findByUserIDErr
}
func (m *mockMFAPhoneRepo) DeleteByUserID(context.Context, int64) error { return m.deleteErr }

type mockMFAEmailRepo struct {
	findByUserID    *UserMFAEmail
	findByUserIDErr error
	deleteErr       error
}

func (m *mockMFAEmailRepo) FindByUserID(context.Context, int64) (*UserMFAEmail, error) {
	return m.findByUserID, m.findByUserIDErr
}
func (m *mockMFAEmailRepo) Create(_ context.Context, r *UserMFAEmail) (*UserMFAEmail, error) {
	return r, nil
}
func (m *mockMFAEmailRepo) Save(context.Context, *UserMFAEmail) error   { return nil }
func (m *mockMFAEmailRepo) DeleteByUserID(context.Context, int64) error { return m.deleteErr }

// ARC-022: the elevated step-up token, minted for real, keeps the session's
// subject, client, realm, scope and sid, is addressed to the client and is
// issued by this server at acr=2.
func TestMFAService_VerifyStepUp_MintedClaims(t *testing.T) {
	initMFATestKeys(t, "https://auth.example.com")
	secret := "JBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	originalValidate := validateStepUpChallengeToken
	t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
	validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
		return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
	}
	svc := &mfaService{
		minter:           authjwt.Minter{},
		userRepo:         &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
		mfaTotpRepo:      &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
		authEventService: &mockAuthEventService{},
	}
	stepUpTenant := uuid.New()
	ctx := middleware.ContextWithJWTClaims(t.Context(), &middleware.JWTClaims{
		Sub: "identity-sub-001", ClientID: "client-123", ProviderID: "acme", Scope: "openid profile", SessionID: "session-789", TenantUUID: stepUpTenant,
	})

	got, err := svc.VerifyStepUp(ctx, StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: code}, mfaTestUserID)
	require.NoError(t, err)
	claims, err := authjwt.ValidateAccessTokenWithContext(context.Background(), got.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "https://auth.example.com", claims["iss"])
	assert.Equal(t, "client-123", claims["aud"])
	assert.Equal(t, "client-123", claims["client_id"])
	assert.Equal(t, "identity-sub-001", claims["sub"])
	assert.Equal(t, "acme", claims["provider_id"])
	assert.Equal(t, "openid profile", claims["scope"])
	assert.Equal(t, "session-789", claims["sid"])
	assert.Equal(t, authjwt.ACRLevel2, claims["acr"])
	assert.NotNil(t, claims["auth_time"])
	// ARC-022: the elevated token keeps the session token's tenant.
	assert.Equal(t, stepUpTenant.String(), claims["tenant_id"])
}

// The elevated token replaces the browser's access cookie (UIX-114), so it must
// end when the token it replaces ends: never outlive a short tenant policy, never
// sign a long one out early. Without an exp it falls back to the default TTL.
func TestMFAService_VerifyStepUp_KeepsSessionExpiry(t *testing.T) {
	initMFATestKeys(t, "https://auth.example.com")
	secret := "JBSWY3DPEHPK3PXP"
	originalValidate := validateStepUpChallengeToken
	t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
	validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
		return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
	}

	for name, tc := range map[string]struct {
		exp  int64
		want time.Duration
	}{
		"short tenant policy": {exp: time.Now().Add(5 * time.Minute).Unix(), want: 5 * time.Minute},
		"long tenant policy":  {exp: time.Now().Add(60 * time.Minute).Unix(), want: 60 * time.Minute},
		"no exp claim":        {exp: 0, want: authjwt.AccessTokenTTL},
	} {
		t.Run(name, func(t *testing.T) {
			code, err := totp.GenerateCode(secret, time.Now())
			require.NoError(t, err)
			svc := &mfaService{
				minter:           authjwt.Minter{},
				userRepo:         &mockUserRepo{findByUUID: &User{UserID: mfaTestUserID}, findByID: &User{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
				mfaTotpRepo:      &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
				authEventService: &mockAuthEventService{},
			}
			ctx := middleware.ContextWithJWTClaims(t.Context(), &middleware.JWTClaims{
				Sub: "identity-sub-001", ClientID: "client-123", ProviderID: "acme", SessionID: "session-789", TenantUUID: uuid.New(), Exp: tc.exp,
			})

			got, err := svc.VerifyStepUp(ctx, StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: code}, mfaTestUserID)
			require.NoError(t, err)
			assert.InDelta(t, tc.want.Seconds(), float64(got.ExpiresIn), 2)
			claims, err := authjwt.ValidateAccessTokenWithContext(context.Background(), got.AccessToken)
			require.NoError(t, err)
			exp, _ := claims["exp"].(float64)
			assert.InDelta(t, float64(time.Now().Add(tc.want).Unix()), exp, 2)
		})
	}
}
