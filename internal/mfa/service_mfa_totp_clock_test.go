package mfa

import (
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-027 case 1: the TOTP window is ±1 step around the service clock. A code
// minted at step S verifies from the first second of S-1 to the last second of
// S+1, and fails one second either side of that.
func TestMFAService_VerifyTOTP_StepWindowOnTheInjectedClock(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	stepStart := time.Unix(1_800_000_000-1_800_000_000%totpPeriod, 0).UTC() // start of step S
	code, err := totp.GenerateCode(secret, stepStart)
	require.NoError(t, err)
	period := time.Duration(totpPeriod) * time.Second

	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"last second of S-2", stepStart.Add(-period - time.Second), false},
		{"first second of S-1", stepStart.Add(-period), true},
		{"start of S", stepStart, true},
		{"last second of S+1", stepStart.Add(2*period - time.Second), true},
		{"first second of S+2", stepStart.Add(2 * period), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{
				clock:       clock.NewFake(tt.at),
				mfaTotpRepo: &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
			}

			got, err := svc.VerifyTOTP(t.Context(), mfaTestUserID, code)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
