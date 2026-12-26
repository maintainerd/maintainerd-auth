package authn

import (
	"context"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
)

// issueTrustedDeviceToken records the current device as trusted and returns the
// one-time plaintext secret plus the cookie/token lifetime in seconds. Returns
// an empty token (and 0 maxAge) when the tenant policy disables trusted devices.
func (s *loginService) issueTrustedDeviceToken(ctx context.Context, userID, tenantID int64) (string, int, error) {
	mfaPolicy, err := secpolicy.LoadMFAPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return "", 0, err
	}
	if mfaPolicy == nil || mfaPolicy.Mode == mfaModeDisabled || mfaPolicy.TrustedDevicePeriodDays <= 0 {
		return "", 0, nil
	}
	trusted, ok := s.mfaAuthenticator.(MFATrustedDeviceAuthenticator)
	if !ok {
		return "", 0, nil
	}
	token, err := trusted.IssueTrustedDevice(ctx, userID, tenantID, deviceIDFromContext(ctx), mfaPolicy.TrustedDevicePeriodDays)
	if err != nil {
		return "", 0, err
	}
	return token, mfaPolicy.TrustedDevicePeriodDays * 24 * 60 * 60, nil
}

// ForgetTrustedDevice removes the trusted-device row for the presented token, so
// a browser can drop its own trust (e.g. on a shared computer). No-op on unknown
// or empty tokens.
func (s *loginService) ForgetTrustedDevice(ctx context.Context, token string) {
	if strings.TrimSpace(token) == "" {
		return
	}
	if trusted, ok := s.mfaAuthenticator.(MFATrustedDeviceAuthenticator); ok {
		_ = trusted.RevokeTrustedDeviceByToken(ctx, token)
	}
}

func (s *loginService) isTrustedDeviceValid(ctx context.Context, userID, tenantID int64, rawToken string) bool {
	mfaPolicy, err := secpolicy.LoadMFAPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil || mfaPolicy == nil || mfaPolicy.Mode == mfaModeDisabled || mfaPolicy.TrustedDevicePeriodDays <= 0 {
		return false
	}
	trusted, ok := s.mfaAuthenticator.(MFATrustedDeviceAuthenticator)
	if !ok {
		return false
	}
	valid, err := trusted.TrustedDeviceValid(ctx, userID, tenantID, rawToken)
	return err == nil && valid
}
