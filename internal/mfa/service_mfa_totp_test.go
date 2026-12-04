package mfa

import (
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
