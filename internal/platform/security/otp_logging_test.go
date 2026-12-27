package security

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// TestDevOTPEcho_OnlyInDevelopment (TST-025 case 9): the dev OTP echo flag is
// ignored unless APP_ENV is explicitly development; production and an unset
// APP_ENV (which config.Init treats as production) keep redaction on.
func TestDevOTPEcho_OnlyInDevelopment(t *testing.T) {
	for _, tc := range []struct {
		flag bool
		env  string
		want bool
	}{
		{true, "development", true},
		{true, " Development ", true},
		{true, "production", false},
		{true, "", false},
		{true, "prod", false},
		{false, "development", false},
	} {
		if got := devOTPEchoEnabled(tc.flag, tc.env); got != tc.want {
			t.Errorf("flag=%v APP_ENV=%q: echo=%v, want %v", tc.flag, tc.env, got, tc.want)
		}
	}

	// End to end through RedactedOTP: the flag alone, in production, redacts.
	origFlag, origEnv := devLogOTP, config.AppEnv
	t.Cleanup(func() { devLogOTP, config.AppEnv = origFlag, origEnv })
	devLogOTP, config.AppEnv = true, "production"
	if got := RedactedOTP("123456"); got != "[redacted]" {
		t.Fatalf("production with MAINTAINERD_DEV_LOG_OTP=true leaked the code: %q", got)
	}
	config.AppEnv = "development"
	if got := RedactedOTP("123456"); got != "123456" {
		t.Fatalf("development with the flag must echo for local debugging, got %q", got)
	}

	// The echo is the delivery only there; elsewhere the user is told (AUN-033).
	if err := OTPUndelivered(); err != nil {
		t.Fatalf("development with the flag: %v", err)
	}
	config.AppEnv = "production"
	if OTPUndelivered() == nil {
		t.Fatal("an undelivered code must be reported in production")
	}
}

// TestRedactedOTP_DefaultRedacts locks in the security invariant: with no
// explicit dev opt-in (the default in every deployed environment), an OTP code
// is never returned for logging — so OTP material cannot leak into logs.
func TestRedactedOTP_DefaultRedacts(t *testing.T) {
	// devLogOTP reflects the environment at package init; the test environment has
	// MAINTAINERD_DEV_LOG_OTP unset, so redaction must be in force.
	if devLogOTP {
		t.Skip("MAINTAINERD_DEV_LOG_OTP is set in this environment; redaction is intentionally bypassed")
	}
	if got := RedactedOTP("123456"); got != "[redacted]" {
		t.Fatalf("RedactedOTP leaked the code by default: got %q, want %q", got, "[redacted]")
	}
}
