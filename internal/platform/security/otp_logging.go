package security

import (
	"os"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// otpRedacted is the marker logged in place of an OTP.
const otpRedacted = "[redacted]"

// devLogOTP is true only when OTP echoing is explicitly requested for LOCAL
// development via MAINTAINERD_DEV_LOG_OTP=true. It is honoured only with
// APP_ENV=development (see devOTPEchoEnabled): an OTP is a single-use
// credential, and logging it (logs reach stdout, aggregators, and screen
// shares) lets anyone with log access complete an SMS login or satisfy an MFA
// step-up within the code's TTL.
var devLogOTP = os.Getenv("MAINTAINERD_DEV_LOG_OTP") == "true"

// devOTPEchoEnabled honours the flag only with APP_ENV=development. config.Init
// resolves an unset APP_ENV to production, so a flag copied into a deployed
// environment's .env is ignored rather than leaking codes (TST-025 case 9).
func devOTPEchoEnabled(flag bool, appEnv string) bool {
	return flag && strings.EqualFold(strings.TrimSpace(appEnv), "development")
}

// RedactedOTP returns the OTP for logging ONLY when dev OTP echo is explicitly
// enabled; otherwise it returns a redaction marker. Every OTP delivery-failure
// log MUST pass its code through this so credential material never lands in logs
// in a deployed environment.
func RedactedOTP(code string) string {
	if devOTPEchoEnabled(devLogOTP, config.AppEnv) {
		return code
	}
	return otpRedacted
}

// OTPUndelivered is the answer to a signed-in user whose one-time code could not
// be sent. Saying "sent" left them waiting for a message that never comes. It is
// nil when dev OTP echo is enabled, where the log is the delivery. Endpoints
// that must not tell whether an account exists do not use it.
func OTPUndelivered() error {
	if devOTPEchoEnabled(devLogOTP, config.AppEnv) {
		return nil
	}
	return apperror.NewServiceUnavailable("the code could not be sent, try again later or contact your administrator")
}
