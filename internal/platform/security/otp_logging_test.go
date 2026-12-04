package security

import "testing"

// TestDevOTPEcho_OnlyInDevelopment (TST-025 case 9): the dev OTP echo flag is
// ignored unless APP_ENV is explicitly development; production and an unset
// APP_ENV (which config.Init treats as production) keep redaction on.
func TestDevOTPEcho_OnlyInDevelopment(t *testing.T) {
	for _, tc := range []struct {
		flag, env string
		want      bool
	}{
		{"true", "development", true},
		{"true", " Development ", true},
		{"true", "production", false},
		{"true", "", false},
		{"true", "prod", false},
		{"TRUE", "development", false},
		{"1", "development", false},
		{"", "development", false},
	} {
		if got := devOTPEchoEnabled(tc.flag, tc.env); got != tc.want {
			t.Errorf("flag=%q APP_ENV=%q: echo=%v, want %v", tc.flag, tc.env, got, tc.want)
		}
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
