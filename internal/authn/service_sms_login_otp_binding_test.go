package authn

import (
	"context"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func smsLoginVerifyFixture(t *testing.T, otpRepo *mockSMSOtpRepo, commit bool) (SMSLoginService, func()) {
	t.Helper()
	initTestJWTKeysService(t)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	if commit {
		mock.ExpectCommit()
	} else {
		mock.ExpectRollback()
	}
	idpRepo := &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) { return buildActiveIdentityProvider(), nil }}
	clientRepo := &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }}
	userRepo := &mockUserRepo{findByPhoneFn: func(p string) (*User, error) {
		return &User{UserID: 7, Phone: p, Status: shared.StatusActive, Email: "u@example.com", Username: "u", IsPhoneVerified: true}, nil
	}}
	svc := NewSMSLoginService(gormDB, userRepo, otpRepo, clientRepo, nil, &mockUserIdentityRepo{}, idpRepo, &mockAuthEventService{}, jwt.Minter{}, nil)
	return svc, func() { assert.NoError(t, mock.ExpectationsWereMet()) }
}

// AUN-015: SMS login looks its code up for the resolved user and under its own
// purpose, so an SMS-MFA code (channel "sms") or another account's code for
// the same number cannot sign anyone in.
func TestVerifyOTP_LooksUpCodeByOwnerAndPurpose(t *testing.T) {
	const phone, code = "+15550001111", "123456"
	var gotUser int64
	var gotChannel string
	otpRepo := &mockSMSOtpRepo{findValidFn: func(userID int64, channel, recipient string) (*notifier.UserOTP, error) {
		gotUser, gotChannel = userID, channel
		return nil, nil // only an MFA-purpose or other-user row exists
	}}
	svc, done := smsLoginVerifyFixture(t, otpRepo, false)
	_, err := svc.VerifyOTP(context.Background(), phone, code, strPtr("client-1"), nil)

	var unauthorized *apperror.UnauthorizedError
	require.ErrorAs(t, err, &unauthorized)
	assert.Equal(t, int64(7), gotUser)
	assert.Equal(t, smsLoginOTPChannel, gotChannel)
	assert.NotEqual(t, "sms", smsLoginOTPChannel, "login codes must not share the SMS-MFA channel")
	done()
}

// AUN-010: losing the consume race is a failed verification, not a 500, and
// mints nothing.
func TestVerifyOTP_AlreadyConsumedIsUnauthorized(t *testing.T) {
	const phone, code = "+15550001112", "123456"
	otpRepo := &mockSMSOtpRepo{
		findValidFn: func(int64, string, string) (*notifier.UserOTP, error) {
			return &notifier.UserOTP{UserOTPID: 1, OTPHash: crypto.HashAuthorizationCode(code)}, nil
		},
		markUsedFn: func(int64) error { return notifier.ErrOTPAlreadyUsed },
	}
	svc, done := smsLoginVerifyFixture(t, otpRepo, false)
	resp, err := svc.VerifyOTP(context.Background(), phone, code, strPtr("client-1"), nil)

	var unauthorized *apperror.UnauthorizedError
	require.ErrorAs(t, err, &unauthorized)
	assert.Nil(t, resp)
	done()
}
