package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

// rateLimitRefundScript takes back one hit. The key may have expired since, and
// a DECR would then leave a counter without a window.
var rateLimitRefundScript = redis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 1 then
	return redis.call("DECR", KEYS[1])
end
return 0
`)

type nothingAttemptedKey struct{}

// NothingAttempted marks a refused request that tried no credential, so it does
// not count as a failed attempt: a signed-out browser asking for a new session
// without a refresh token, as every first visit does.
func NothingAttempted(ctx context.Context) {
	if skip, ok := ctx.Value(nothingAttemptedKey{}).(*bool); ok {
		*skip = true
	}
}

// FailedAttemptRateLimitMiddleware limits the FAILED requests (any 4xx) one
// client may send to a route per window (PLT-064). A company or a school is one
// address to the server: counting successful sign-ins too locked out everybody
// after the tenth colleague of a minute.
//
// The request is counted before it is handled and the hit is taken back when it
// succeeds, so a burst sent at once cannot slip past the limit.
// A nil rdb disables the limiter; a Redis error fails open like the rest of
// this package (the per-account limits behind it fail closed).
func FailedAttemptRateLimitMiddleware(rdb *redis.Client, limit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb == nil {
				next.ServeHTTP(w, r)
				return
			}
			ctx := context.WithoutCancel(r.Context()) // hanging up must not escape the count
			ip := extractClientIP(r)
			key := ipRateLimitKey(r, ip, true) + ":fail"
			count, ok := recordRateLimitHit(ctx, rdb, key, window)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			refund := func() { _ = rateLimitRefundScript.Run(ctx, rdb, []string{key}).Err() }

			if count > limit {
				refund()
				retryAfter := int(window.Seconds())
				if ttl, err := rdb.PTTL(ctx, key).Result(); err == nil && ttl > 0 {
					retryAfter = int((ttl + time.Second - 1) / time.Second)
				}
				refuseAddress(w, r, ip, "ip_failed_attempts_limited", fmt.Sprintf("IP exceeded %d failed attempts per %v", limit, window), retryAfter)
				return
			}

			nothingAttempted := false
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), nothingAttemptedKey{}, &nothingAttempted)))
			if rec.status < 400 || rec.status >= 500 || nothingAttempted {
				refund()
			}
		})
	}
}
