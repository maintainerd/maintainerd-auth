package mfa

import (
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// otpSendThrottleKey builds the counter key for an outbound OTP send.
//
// security.CheckRateLimit only READS a counter that security.RecordFailedAttempt
// writes, so a send throttle is only real if the send itself is recorded. The
// two step-up throttles here used to check bare "mfa-sms-step-up:"/
// "mfa-email-otp-step-up:" keys that nothing ever incremented, so they returned
// nil unconditionally — dead code guarding a metered, billable side effect.
// Keying on the recipient as well as the user bounds messages per destination,
// which is what stops an attacker bombing one number through many accounts.
func otpSendThrottleKey(channel string, userID int64, recipient string) string {
	return security.RateLimitKey(fmt.Sprintf("%s:%d:%s", channel, userID, recipient), "otp_send")
}

// checkAndRecordOTPSend enforces the send throttle and books the send against
// it. Recording BEFORE delivery means a provider failure still costs a slot: a
// send that reached the carrier but errored back is billable, and retry storms
// are exactly what this bounds.
func checkAndRecordOTPSend(channel string, userID int64, recipient string) error {
	key := otpSendThrottleKey(channel, userID, recipient)
	if err := checkMFARateLimit(key); err != nil {
		// Forbidden, not Unauthorized: apperror has no 429 type, and a 401 here
		// would make the SPA tear down a session that is perfectly valid.
		return apperror.NewTooManyRequests("too many verification codes requested; try again later")
	}
	recordMFARateLimitAttempt(key)
	return nil
}
