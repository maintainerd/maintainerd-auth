package mfa

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	authjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/datatypes"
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

func TestMFAService_GetMFAStatus(t *testing.T) {
	enabledAt := time.Unix(1_700_000_000, 0).UTC()
	lastUsed := enabledAt.Add(time.Hour)
	credUUID := uuid.MustParse("00000000-0000-0000-0000-000000000099")

	tests := []struct {
		name       string
		user       *shared.UserAccount
		userErr    error
		codes      []UserMFABackupCode
		creds      []UserMFAWebAuthnCredential
		credsErr   error
		wantErr    string
		assertResp func(*testing.T, *MFAStatusResponseDTO)
	}{
		{
			name:  "success maps factors and timestamps",
			user:  &shared.UserAccount{UserID: 42, IsTOTPEnabled: true, IsWebAuthnEnabled: true, FirstMFAEnrolledAt: &enabledAt},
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
		{name: "user repo error", userErr: errors.New("db down"), wantErr: "lookup failed"},
		{name: "credential repo error", user: &shared.UserAccount{UserID: 42}, credsErr: errors.New("db down"), wantErr: "credential lookup failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{
				users:               &mockUserAccounts{findByID: tt.user, findByIDErr: tt.userErr},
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
			name: "repo error is an error",
			err:  errors.New("db down"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{secSettingRepo: &mockSecuritySettingRepo{findByTenantID: tt.setting, findByTenantIDErr: tt.err}}

			got, err := svc.GetMFAPolicy(t.Context(), 7)

			require.ErrorIs(t, err, tt.err)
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
	backupCode := []UserMFABackupCode{{CodeHash: bcryptHash(t, "code")}}
	tests := []struct {
		name     string
		user     *shared.UserAccount
		userErr  error
		phone    *UserMFAPhone
		phoneErr error
		email    *UserMFAEmail
		emailErr error
		codes    []UserMFABackupCode
		codesErr error
		policy   string
		want     bool
		wantErr  bool
	}{
		{name: "totp enabled", user: &shared.UserAccount{IsTOTPEnabled: true}, want: true},
		{name: "webauthn enabled", user: &shared.UserAccount{IsWebAuthnEnabled: true}, want: true},
		// INVERTED. These two used to report "no MFA" — the check only read the
		// users.is_totp_enabled / is_webauthn_enabled columns. The enrollment gate
		// reads a "no" as permission to bootstrap a first factor without a
		// step-up, so an SMS-only or email-OTP-only account was a free
		// second-factor enrollment for a hijacked acr=1 session.
		{name: "verified sms phone counts as MFA", user: &shared.UserAccount{}, phone: &UserMFAPhone{IsVerified: true}, want: true},
		{name: "verified email OTP counts as MFA", user: &shared.UserAccount{}, email: &UserMFAEmail{IsVerified: true}, want: true},
		{name: "unverified sms phone is not MFA", user: &shared.UserAccount{}, phone: &UserMFAPhone{}, want: false},
		{name: "unverified email OTP is not MFA", user: &shared.UserAccount{}, email: &UserMFAEmail{}, want: false},
		{name: "no factors", user: &shared.UserAccount{}, want: false},
		// AUN-034: a factor the tenant forbids cannot be stepped up with, so it must
		// not stand between the account and one it may use.
		{name: "email code the tenant forbids", user: &shared.UserAccount{}, email: &UserMFAEmail{IsVerified: true}, policy: `{"allow_email_otp":false,"allowed_methods":["totp","webauthn"]}`, want: false},
		{name: "sms the tenant forbids", user: &shared.UserAccount{}, phone: &UserMFAPhone{IsVerified: true}, policy: `{"allow_sms":false,"allowed_methods":["totp"]}`, want: false},
		{name: "authenticator the tenant forbids", user: &shared.UserAccount{IsTOTPEnabled: true}, policy: `{"allowed_methods":["webauthn"]}`, want: false},
		{name: "one forbidden and one allowed", user: &shared.UserAccount{IsTOTPEnabled: true}, email: &UserMFAEmail{IsVerified: true}, policy: `{"allow_email_otp":false,"allowed_methods":["totp"]}`, want: true},
		{name: "forbidden factor with a backup code left", user: &shared.UserAccount{IsTOTPEnabled: true}, codes: backupCode, policy: `{"allowed_methods":["webauthn","recovery_code"]}`, want: true},
		{name: "backup codes alone are not a factor", user: &shared.UserAccount{}, codes: backupCode, want: false},
		{name: "backup code lookup error fails closed", user: &shared.UserAccount{IsTOTPEnabled: true}, codesErr: errors.New("db down"), wantErr: true},
		// INVERTED. These three used to return (false, nil) — indistinguishable
		// from a genuinely unprotected account, so a database blip read as "this
		// user has no MFA" and opened the enrollment gate. A security decision on
		// unreadable state must fail CLOSED, which here means surfacing the error.
		{name: "missing user errors rather than reporting no MFA", user: nil, wantErr: true},
		{name: "user lookup error fails closed", userErr: errors.New("db down"), wantErr: true},
		{name: "phone lookup error fails closed", user: &shared.UserAccount{}, phoneErr: errors.New("db down"), wantErr: true},
		{name: "email lookup error fails closed", user: &shared.UserAccount{}, emailErr: errors.New("db down"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{
				users:             &mockUserAccounts{findByID: tt.user, findByIDErr: tt.userErr},
				mfaPhoneRepo:      &mockMFAPhoneRepo{findByUserID: tt.phone, findByUserIDErr: tt.phoneErr},
				emailOTPRepo:      &mockMFAEmailRepo{findByUserID: tt.email, findByUserIDErr: tt.emailErr},
				mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: tt.codes, findUnusedErr: tt.codesErr},
			}
			if tt.policy != "" {
				svc.secSettingRepo = &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON(tt.policy)}}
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

// Sign-in asks for a second step only when a factor is listed, so a factor that
// could not be read must refuse the sign-in rather than look absent (AUN-034).
func TestMFAService_EnrolledMFAMethodsFailsClosed(t *testing.T) {
	down := errors.New("db down")
	for name, svc := range map[string]*mfaService{
		"phone":        {mfaPhoneRepo: &mockMFAPhoneRepo{findByUserIDErr: down}, emailOTPRepo: &mockMFAEmailRepo{}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{}},
		"email":        {mfaPhoneRepo: &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{findByUserIDErr: down}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{}},
		"backup codes": {mfaPhoneRepo: &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnusedErr: down}},
	} {
		t.Run(name, func(t *testing.T) {
			svc.users = &mockUserAccounts{findByID: &shared.UserAccount{}}
			_, err := svc.EnrolledMFAMethods(t.Context(), 42)
			require.Error(t, err)
		})
	}
}

func TestMFAService_SensitiveActionStepUpRequired(t *testing.T) {
	settingWith := func(cfg string) *mockSecuritySettingRepo {
		return &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
			MFAConfig: datatypes.JSON([]byte(cfg)),
		}}
	}
	newSvc := func(repo *mockSecuritySettingRepo, user *shared.UserAccount, userErr error) *mfaService {
		return &mfaService{
			secSettingRepo:      repo,
			users:               &mockUserAccounts{findByID: user, findByIDErr: userErr},
			mfaBackupCodeRepo:   &mockMFABackupCodeRepo{},
			mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{},
			mfaPhoneRepo:        &mockMFAPhoneRepo{},
			emailOTPRepo:        &mockMFAEmailRepo{},
		}
	}

	t.Run("policy off is not required", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":false}`), &shared.UserAccount{UserID: mfaTestUserID, IsTOTPEnabled: true}, nil)

		required, err := svc.SensitiveActionStepUpRequired(t.Context(), mfaTestUserID)

		require.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("policy on with an enrolled factor is required", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":true}`), &shared.UserAccount{UserID: mfaTestUserID, IsTOTPEnabled: true}, nil)

		required, err := svc.SensitiveActionStepUpRequired(t.Context(), mfaTestUserID)

		require.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("policy on with no enrolled factor is not required", func(t *testing.T) {
		svc := newSvc(settingWith(`{"require_mfa_for_sensitive_actions":true}`), &shared.UserAccount{UserID: mfaTestUserID}, nil)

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
	svc, err := NewMFAService(MFAServiceDeps{DB: db, Users: &mockUserAccounts{}, TOTPRepo: &mockMFATOTPSecretRepo{}, WebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{}, WebAuthn: &mockWebAuthnService{}, BackupCodeRepo: &mockMFABackupCodeRepo{}, PhoneRepo: &mockMFAPhoneRepo{}, EmailOTPRepo: &mockMFAEmailRepo{}, SMSOTPRepo: &mockSMSOtpRepo{}, SecuritySettingRepo: &mockSecuritySettingRepo{}, AuthEvents: &mockAuthEventService{}, Minter: authjwt.Minter{}, Audit: discardRecorder(t)})
	require.NoError(t, err)
	require.NotNil(t, svc)
	assert.IsType(t, &mfaService{}, svc)
}

func TestMFAService_SyncMFAState(t *testing.T) {
	t.Run("no-op while a primary factor remains", func(t *testing.T) {
		// No DB ops expected: a TOTP factor is still active.
		db, mock := newMockGormDB(t)
		svc := &mfaService{
			db:                db,
			users:             &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID, IsTOTPEnabled: true}},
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
			users:             &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			mfaPhoneRepo:      &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
		}

		require.NoError(t, svc.SyncMFAState(t.Context(), mfaTestUserID))
		assertExpectationsMet(t, mock)
	})

	t.Run("backup code delete error surfaces", func(t *testing.T) {
		svc := &mfaService{
			users:             &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID}},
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
			users:        &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID, IsTOTPEnabled: true, IsWebAuthnEnabled: true}},
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{Phone: "+15550001111", IsVerified: true}}, emailOTPRepo: &mockMFAEmailRepo{},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: bcryptHash(t, "aaa")}}},
		}
		got, err := svc.EnrolledMFAMethods(t.Context(), mfaTestUserID)
		require.NoError(t, err)
		assert.Equal(t, []string{"totp", "webauthn", "sms", "backup_code"}, got)
	})

	t.Run("no active factor returns empty", func(t *testing.T) {
		svc := &mfaService{
			users:        &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID}},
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
	checkMFARateLimit = func(context.Context, string) error { return nil }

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
	email.SendEmail = func(_ context.Context, _ *email.Mailer, p email.SendEmailParams) error {
		sent = append(sent, p)
		return nil
	}
	owner := &shared.UserAccount{UserID: mfaTestUserID, TenantID: 4, Email: "owner@example.com", IsTOTPEnabled: true}
	svc := &mfaService{
		users:        &mockUserAccounts{findByID: owner},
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
		events := &mockAuthEventService{}
		users := &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID}}
		svc := &mfaService{
			db:                db,
			users:             users,
			mfaTotpRepo:       &mockMFATOTPSecretRepo{},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			mfaPhoneRepo:      &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
			authEventService: events,
		}

		require.NoError(t, svc.DisableTOTP(t.Context(), mfaTestUserID))

		// SyncMFAState only purges backup codes (via the repo) — it no longer
		// clears first_mfa_enrolled_at, so there is a single users write.
		assert.Equal(t, []userUpdate{{userID: mfaTestUserID, fields: map[string]any{"is_totp_enabled": false}}}, users.updates)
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
			users := &mockUserAccounts{}
			if tt.dbErr {
				users.updateErr = errors.New("db down")
			}
			svc := &mfaService{db: db, users: users, mfaTotpRepo: &mockMFATOTPSecretRepo{disableErr: tt.totpErr}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{deleteAllErr: tt.codeErr}, authEventService: &mockAuthEventService{}}

			err := svc.DisableTOTP(t.Context(), mfaTestUserID)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assertExpectationsMet(t, mock)
		})
	}

	t.Run("regenerate success and generator error", func(t *testing.T) {
		original := generateBackupCodeString
		t.Cleanup(func() { generateBackupCodeString = original })
		generateBackupCodeString = func() (string, error) { return "backup-code", nil }
		svc := &mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{}}
		got, err := svc.RegenerateBackupCodes(t.Context(), mfaTestUserID)
		require.NoError(t, err)
		assert.Len(t, got, mfaBackupCodeCount)

		generateBackupCodeString = func() (string, error) { return "", errors.New("rng down") }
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
		svc := &mfaService{users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}}}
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
			users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}},
			secSettingRepo: &mockSecuritySettingRepo{findByTenantID: &secpolicy.SecuritySetting{
				MFAConfig: datatypes.JSON([]byte(`{"mode":"optional","allowed_methods":["totp","webauthn"],"preferred_method":"webauthn"}`)),
			}},
		}

		got, err := svc.IssueStepUpChallenge(t.Context(), mfaTestUserUUID.String(), []string{"totp", "sms", "webauthn"})

		require.NoError(t, err)
		assert.Equal(t, []string{"webauthn", "totp"}, got.AllowedMethods)
	})

	t.Run("issue challenge names an account without a second factor", func(t *testing.T) {
		svc := &mfaService{users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}}, secSettingRepo: &mockSecuritySettingRepo{}}

		_, err := svc.IssueStepUpChallenge(t.Context(), mfaTestUserUUID.String(), nil)

		classified := apperror.Classify(err)
		assert.Equal(t, apperror.KindForbidden, classified.Kind)
		assert.Equal(t, "no_second_factor", classified.Code)
	})

	t.Run("issue challenge rejects when policy disables every requested method", func(t *testing.T) {
		svc := &mfaService{
			users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}},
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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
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
			users:             &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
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

		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) { return nil, errors.New("bad token") }
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "bad", Method: "backup_code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired")

		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) { return jwtlib.MapClaims{}, nil }
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing sub")
	})

	t.Run("verify step-up rejects subject and method problems", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
		}

		svc := &mfaService{users: &mockUserAccounts{findByUUID: nil}}
		_, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown user")

		svc.users = &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: 99}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not match")

		svc.users = &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}}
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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
		}
		stepUpMint := &mockAccessTokenMinter{mintFn: func(_ context.Context, _ authjwt.AccessTokenRequest) (string, error) {
			return "access", nil
		}}
		svc := &mfaService{
			minter:           stepUpMint,
			users:            &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		svc := &mfaService{
			users:             &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnusedErr: errors.New("db down")},
		}
		_, err := svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "bad"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to verify backup code")

		svc.mfaBackupCodeRepo = &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: "bad-hash"}}}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "bad"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid backup code")

		hash, hashErr := bcrypt.GenerateFromPassword([]byte("backup-code"), bcrypt.DefaultCost)
		require.NoError(t, hashErr)
		svc.mfaBackupCodeRepo = &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: string(hash)}}, markUsedErr: errors.New("db down")}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to mark backup code as used")
	})

	t.Run("verify backup code rate limited", func(t *testing.T) {
		originalValidate := validateStepUpChallengeToken
		originalRateLimit := checkMFARateLimit
		t.Cleanup(func() {
			validateStepUpChallengeToken = originalValidate
			checkMFARateLimit = originalRateLimit
		})
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		checkMFARateLimit = func(context.Context, string) error { return errors.New("locked") }
		svc := &mfaService{users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}}}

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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"backup_code"}}, nil
		}
		svc := &mfaService{
			users:             &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByIDErr: errors.New("db down")},
			mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: string(hash)}}},
		}
		_, err = svc.VerifyStepUp(t.Context(), StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "backup_code", Code: "backup-code"}, mfaTestUserID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user lookup failed")

		svc.users = &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}}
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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String()}, nil
		}
		svc := &mfaService{users: &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}}}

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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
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
			users:            &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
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
			minter: stepUpMint,
			users:  &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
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
		validateStepUpChallengeToken = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"webauthn"}}, nil
		}
		base := func() *mfaService {
			return &mfaService{
				users:       &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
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

// mockUserAccounts fakes the user domain's account service. It records every
// MFA flag write so tests assert the write, not the SQL the owner runs.
type mockUserAccounts struct {
	findByID    *shared.UserAccount
	findByIDErr error
	findByUUID  *shared.UserAccount
	findUUIDErr error
	tenantID    int64
	tenantErr   error
	updateErr   error
	updates     []userUpdate
}

type userUpdate struct {
	userID int64
	fields map[string]any
}

func (m *mockUserAccounts) FindByID(context.Context, int64) (*shared.UserAccount, error) {
	return m.findByID, m.findByIDErr
}

func (m *mockUserAccounts) FindByUUID(context.Context, any) (*shared.UserAccount, error) {
	return m.findByUUID, m.findUUIDErr
}

func (m *mockUserAccounts) UpdateByID(_ context.Context, userID int64, fields map[string]any) error {
	m.updates = append(m.updates, userUpdate{userID: userID, fields: fields})
	return m.updateErr
}

func (m *mockUserAccounts) FirstIdentityTenantID(context.Context, int64) (int64, error) {
	return m.tenantID, m.tenantErr
}

type mockMFABackupCodeRepo struct {
	mockBaseRepositoryMethods[UserMFABackupCode]
	findUnused    []UserMFABackupCode
	findUnusedErr error
	createBulkErr error
	deleteAllErr  error
	markUsedErr   error
}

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

// D9: every self-service MFA change writes an auth event, stored under the
// user's tenant (auth_events.tenant_id is a required foreign key, so a tenant-0
// event was silently dropped).
func TestMFAService_SelfServiceChangesWriteAuthEvents(t *testing.T) {
	origHash := hashBackupCodePassword
	t.Cleanup(func() { hashBackupCodePassword = origHash })
	hashBackupCodePassword = func(b []byte, _ int) ([]byte, error) { return b, nil }

	cases := []struct {
		name     string
		run      func(*mfaService) error
		wantType string
	}{
		{"disable SMS", func(s *mfaService) error { return s.DisableSMS(t.Context(), mfaTestUserID) }, authevent.AuthEventTypeMFARemoved},
		{"disable email OTP", func(s *mfaService) error { return s.DisableEmailOTP(t.Context(), mfaTestUserID) }, authevent.AuthEventTypeMFARemoved},
		{"regenerate backup codes", func(s *mfaService) error {
			_, err := s.RegenerateBackupCodes(t.Context(), mfaTestUserID)
			return err
		}, authevent.AuthEventTypeMFABackupCodesRenewed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, _ := newMockGormDB(t)
			events := &mockAuthEventService{}
			svc := &mfaService{
				db: db, authEventService: events,
				users:        &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID, TenantID: 4}, tenantID: 4},
				mfaPhoneRepo: &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			}

			require.NoError(t, tc.run(svc))

			require.Len(t, events.inputs, 1)
			got := events.inputs[0]
			assert.Equal(t, tc.wantType, got.EventType)
			assert.Equal(t, int64(4), got.TenantID, "stored under the user's tenant")
			require.NotNil(t, got.ActorUserID)
			assert.Equal(t, mfaTestUserID, *got.ActorUserID)
			assert.Equal(t, authevent.AuthEventResultSuccess, got.Result)
		})
	}

	t.Run("SMS enrolment", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		events := &mockAuthEventService{}
		users := &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 4}
		svc := &mfaService{
			db: db, authEventService: events, users: users,
			mfaPhoneRepo: &mockMFAPhoneRepo{findByUserID: &UserMFAPhone{UserID: mfaTestUserID, Phone: "+15550001111"}},
			smsOtpRepo:   &mockSMSOtpRepo{findValid: &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode("123456")}},
		}
		require.NoError(t, svc.VerifySMS(t.Context(), mfaTestUserID, "+15550001111", "123456"))
		require.Len(t, users.updates, 1, "the first enrolment stamps first_mfa_enrolled_at")
		assert.Contains(t, users.updates[0].fields, "first_mfa_enrolled_at")
		require.Len(t, events.inputs, 1)
		assert.Equal(t, authevent.AuthEventTypeMFAEnrolled, events.inputs[0].EventType)
		assert.Equal(t, int64(4), events.inputs[0].TenantID)
		assertExpectationsMet(t, mock)
	})

	t.Run("TOTP disable is a removal, not a token event", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		events := &mockAuthEventService{}
		svc := &mfaService{
			db: db, authEventService: events,
			users:       &mockUserAccounts{findByID: &shared.UserAccount{UserID: mfaTestUserID}, tenantID: 4},
			mfaTotpRepo: &mockMFATOTPSecretRepo{}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{},
			mfaPhoneRepo: &mockMFAPhoneRepo{}, emailOTPRepo: &mockMFAEmailRepo{},
		}
		require.NoError(t, svc.DisableTOTP(t.Context(), mfaTestUserID))
		require.Len(t, events.inputs, 1)
		assert.Equal(t, authevent.AuthEventTypeMFARemoved, events.inputs[0].EventType)
		assert.Equal(t, int64(4), events.inputs[0].TenantID)
		assertExpectationsMet(t, mock)
	})
}

// first_mfa_enrolled_at is set once: an account that already has it, or whose
// row cannot be read, is not written.
func TestMFAService_EnsureMFAFlag(t *testing.T) {
	enrolled := time.Unix(1_700_000_000, 0).UTC()
	tests := []struct {
		name      string
		user      *shared.UserAccount
		err       error
		wantWrite bool
	}{
		{name: "first factor stamps", user: &shared.UserAccount{UserID: mfaTestUserID}, wantWrite: true},
		{name: "already stamped", user: &shared.UserAccount{UserID: mfaTestUserID, FirstMFAEnrolledAt: &enrolled}},
		{name: "missing user", user: nil},
		{name: "lookup error", err: errors.New("db down")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Unix(1_800_000_000, 0).UTC()
			users := &mockUserAccounts{findByID: tt.user, findByIDErr: tt.err}
			svc := &mfaService{users: users, clock: clock.NewFake(now)}

			svc.ensureMFAFlag(t.Context(), mfaTestUserID)

			if !tt.wantWrite {
				assert.Empty(t, users.updates)
				return
			}
			assert.Equal(t, []userUpdate{{userID: mfaTestUserID, fields: map[string]any{"first_mfa_enrolled_at": now}}}, users.updates)
		})
	}
}

// The MFA policy falls back to the defaults (tenant 0) when the user's tenant
// cannot be read, as the old user_identities read did.
func TestMFAUserTenantID(t *testing.T) {
	assert.Equal(t, int64(0), mfaUserTenantID(t.Context(), nil, mfaTestUserID))
	assert.Equal(t, int64(0), mfaUserTenantID(t.Context(), &mockUserAccounts{tenantID: 7, tenantErr: errors.New("db down")}, mfaTestUserID))
	assert.Equal(t, int64(7), mfaUserTenantID(t.Context(), &mockUserAccounts{tenantID: 7}, mfaTestUserID))
}
