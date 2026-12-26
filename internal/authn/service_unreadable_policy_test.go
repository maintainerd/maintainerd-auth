package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
)

// PLT-055: a sign-in check whose policy cannot be read refuses the sign-in.
func TestLoginService_UnreadablePolicyIsAnError(t *testing.T) {
	down := errors.New("db down")
	ctx := context.Background()
	changed := time.Now().Add(-time.Hour)
	user := &User{UserID: 1, UserUUID: uuid.New(), PasswordChangedAt: &changed}
	client := &Client{ClientID: 2, ClientUUID: uuid.New(), TenantID: 7}
	svc := &loginService{
		mfaAuthenticator:    &mockMFAAuthenticator{},
		securitySettingRepo: &mockSecuritySettingRepo{findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) { return nil, down }},
	}
	for op, call := range map[string]func() error{
		"password sign-in": func() error { _, err := svc.loginMFAChallengeResponse(ctx, user, client, false); return err },
		"magic link":       func() error { _, err := svc.MagicLinkMFAChallenge(ctx, user, client); return err },
		"SMS code":         func() error { _, err := svc.SMSMFAChallenge(ctx, user, client); return err },
		"email verified":   func() error { return svc.enforceLoginEmailVerification(ctx, user, 7) },
		"phone verified":   func() error { return svc.EnforcePhoneVerification(ctx, user, 7) },
		"password expiry":  func() error { return svc.checkPasswordExpiry(ctx, user, 7) },
		"trusted device":   func() error { _, _, err := svc.issueTrustedDeviceToken(ctx, 1, 7); return err },
	} {
		require.ErrorIs(t, call(), down, op)
	}
	assert.False(t, svc.isTrustedDeviceValid(ctx, 1, 7, "token"), "no trusted device skips MFA")
	assert.False(t, user.ForcePasswordChange)
}

// PLT-054: an MFA challenge whose revocation cannot be read is not a wrong one.
func TestResolveMFAChallengeUser_UnknownRevocationIsAnError(t *testing.T) {
	initTestJWTKeysService(t)
	token, err := jwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), uuid.NewString(), uuid.NewString(), time.Minute, "", []string{"totp"})
	require.NoError(t, err)
	jwt.SetJTIChecker(func(context.Context, string) (bool, error) { return false, errors.New("store down") })
	t.Cleanup(jwt.ResetJTIChecker)

	_, _, err = (&loginService{}).resolveMFAChallengeUser(context.Background(), token)
	require.ErrorIs(t, err, jwt.ErrRevocationUnknown)
	assert.Equal(t, apperror.KindInternal, apperror.Classify(err).Kind)
}
