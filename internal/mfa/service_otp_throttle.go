package mfa

import (
	"context"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// otpSendThrottleKey builds the counter key for an outbound OTP send.
// security.CheckRateLimit only reads a counter that RecordFailedAttempt writes,
// so the send itself must be recorded (checkAndRecordOTPSend). Keying on the
// recipient as well as the user bounds messages per destination, which stops
// an attacker bombing one number through many accounts.
func otpSendThrottleKey(channel string, userID int64, recipient string) string {
	return security.RateLimitKey(fmt.Sprintf("%s:%d:%s", channel, userID, recipient), "otp_send")
}

// checkAndRecordOTPSend enforces the send throttle and books the send against
// it. Recording BEFORE delivery means a provider failure still costs a slot: a
// send that reached the carrier but errored back is billable, and retry storms
// are exactly what this bounds.
func checkAndRecordOTPSend(ctx context.Context, channel string, userID int64, recipient string) error {
	key := otpSendThrottleKey(channel, userID, recipient)
	release, err := security.BeginAttempt(ctx, key, security.MaxLoginAttempts)
	if err == nil {
		defer release()
		err = checkMFARateLimit(ctx, key)
	}
	if err != nil {
		// 429, not 401: a 401 would make the SPA tear down a valid session.
		return apperror.NewTooManyRequests("too many verification codes requested; try again later")
	}
	recordMFARateLimitAttempt(ctx, key)
	return nil
}
