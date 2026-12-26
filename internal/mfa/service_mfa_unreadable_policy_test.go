package mfa

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// PLT-055: while the tenant or its policy cannot be read, no MFA operation runs
// on the default policy.
func TestMFAService_UnreadablePolicyIsAnError(t *testing.T) {
	down := errors.New("db down")
	user := &shared.UserAccount{UserID: mfaTestUserID, UserUUID: uuid.New(), IsTOTPEnabled: true}
	for name, svc := range map[string]*mfaService{
		"the policy": {users: &mockUserAccounts{findByID: user, tenantID: 7}, secSettingRepo: &mockSecuritySettingRepo{findByTenantIDErr: down}, mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{}},
		"the tenant": {users: &mockUserAccounts{findByID: user, tenantErr: down}, secSettingRepo: &mockSecuritySettingRepo{}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			for op, call := range map[string]func() error{
				"IsMethodAllowed":               func() error { _, err := svc.IsMethodAllowed(ctx, mfaTestUserID, "sms"); return err },
				"SensitiveActionStepUpRequired": func() error { _, err := svc.SensitiveActionStepUpRequired(ctx, mfaTestUserID); return err },
				"EnrolledMFAMethods":            func() error { _, err := svc.EnrolledMFAMethods(ctx, mfaTestUserID); return err },
				"BeginTOTPEnrollment":           func() error { _, err := svc.BeginTOTPEnrollment(ctx, mfaTestUserID); return err },
				"RegenerateBackupCodes":         func() error { _, err := svc.RegenerateBackupCodes(ctx, mfaTestUserID); return err },
				"EnrollSMS":                     func() error { return svc.EnrollSMS(ctx, mfaTestUserID, "+15550100") },
				"EnrollEmailOTP":                func() error { return svc.EnrollEmailOTP(ctx, mfaTestUserID, "a@example.com") },
				"SendStepUpSMS":                 func() error { return svc.SendStepUpSMS(ctx, mfaTestUserID) },
				"SendStepUpEmailOTP":            func() error { return svc.SendStepUpEmailOTP(ctx, mfaTestUserID) },
				"SendSMSChallenge":              func() error { return svc.SendSMSChallenge(ctx, mfaTestUserID) },
				"SendEmailOTPChallenge":         func() error { return svc.SendEmailOTPChallenge(ctx, mfaTestUserID) },
				"BeginWebAuthnLogin":            func() error { _, err := svc.BeginWebAuthnLogin(ctx, mfaTestUserID); return err },
				"VerifyFactor":                  func() error { _, err := svc.VerifyFactor(ctx, mfaTestUserID, "totp", "123456", nil); return err },
			} {
				require.ErrorIs(t, call(), down, op)
			}
			// The step-up itself is still required; only its window is the default.
			require.EqualValues(t, 300, svc.StepUpTTLSeconds(ctx, mfaTestUserID))
		})
	}
	unreadable := &mfaService{users: &mockUserAccounts{findByID: user}, secSettingRepo: &mockSecuritySettingRepo{findByTenantIDErr: down}, mfaWebAuthnCredRepo: &mockMFAWebAuthnCredentialRepo{}, mfaBackupCodeRepo: &mockMFABackupCodeRepo{}}
	_, err := unreadable.GetMFAStatus(context.Background(), mfaTestUserID)
	require.ErrorIs(t, err, down)
	_, err = unreadable.IsMFARequired(context.Background(), 7)
	require.ErrorIs(t, err, down)
}
