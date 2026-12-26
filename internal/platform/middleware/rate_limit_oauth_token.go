package middleware

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strconv"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
	"github.com/redis/go-redis/v9"
)

// OAuthTokenRateLimitMiddleware throttles the token endpoint (OAU-008) with two
// buckets instead of the 10/min credential-stuffing IP limit:
//
//   - per client: counts only SUCCESSFUL responses, so the bucket belongs to
//     the authenticated client and nobody can exhaust it by sending a victim's
//     public client_id. One backend exchanging codes for every user from one IP
//     gets clientLimit per window.
//   - per IP: counts only FAILED requests (bad client secret, invalid grant),
//     the brute-force signal. Device and CIBA polls answer 400
//     authorization_pending by design and are already paced by interval /
//     slow_down, so only their 401s count.
//
// The buckets are per endpoint (TOK-007): mounted on /oauth/introspect too, a
// resource server's introspection calls get their own budget and never spend
// the client's token budget.
//
// Throttled requests get an RFC 6749 §5.2 JSON error with Retry-After.
// A nil rdb disables the limiter; a Redis error fails open like the rest of
// this file.
func OAuthTokenRateLimitMiddleware(rdb *redis.Client, failLimit, clientLimit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb == nil {
				next.ServeHTTP(w, r)
				return
			}
			ctx := context.WithoutCancel(r.Context()) // hanging up must not escape the count
			ip := extractClientIP(r)
			bucket := "rl:oauth_" + path.Base(r.URL.Path)
			failKey := bucket + ":fail:ip:" + ip
			clientKey := ""
			if clientID := tokenRequestClientID(r); clientID != "" {
				clientKey = bucket + ":client:" + clientID
			}

			if retry, limited := tokenBucketExceeded(ctx, rdb, failKey, failLimit); limited {
				writeTokenRateLimited(w, r, ip, retry, "IP exceeded failed token request limit")
				return
			}
			if clientKey != "" {
				if retry, limited := tokenBucketExceeded(ctx, rdb, clientKey, clientLimit); limited {
					writeTokenRateLimited(w, r, ip, retry, "client exceeded token request limit")
					return
				}
			}

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			switch grant := r.PostFormValue("grant_type"); {
			case rec.status < 300:
				if clientKey != "" {
					recordRateLimitHit(ctx, rdb, clientKey, window)
				}
			case rec.status == http.StatusUnauthorized,
				rec.status >= 400 && rec.status < 500 && !isPollingGrant(grant):
				recordRateLimitHit(ctx, rdb, failKey, window)
			}
		})
	}
}

func isPollingGrant(grant string) bool {
	return grant == "urn:ietf:params:oauth:grant-type:device_code" || grant == "urn:openid:params:grant-type:ciba"
}

// tokenRequestClientID is the client the request claims to be. It only keys
// the success-counted bucket, so a false claim never charges another client.
func tokenRequestClientID(r *http.Request) string {
	if id, _, ok := r.BasicAuth(); ok {
		return id
	}
	_ = r.ParseForm()
	return r.PostFormValue("client_id")
}

// tokenBucketExceeded reports whether key has reached limit, and how many
// seconds remain until its window resets.
func tokenBucketExceeded(ctx context.Context, rdb *redis.Client, key string, limit int) (int, bool) {
	count, err := rdb.Get(ctx, key).Int()
	if err != nil || count < limit {
		return 0, false
	}
	retry := 1
	if ttl, err := rdb.PTTL(ctx, key).Result(); err == nil && ttl > 0 {
		retry = int((ttl + time.Second - 1) / time.Second)
	}
	return retry, true
}

func writeTokenRateLimited(w http.ResponseWriter, r *http.Request, ip string, retryAfter int, details string) {
	security.LogSecurityEvent(r.Context(), security.SecurityEvent{
		EventType: "oauth_token_rate_limited",
		ClientIP:  ip,
		Endpoint:  r.URL.Path,
		Method:    r.Method,
		Timestamp: time.Now(),
		Details:   details,
		Severity:  "HIGH",
	})
	telemetry.RecordSecurityDenial(r.Context(), telemetry.DenialRateLimit)
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	(&apperror.OAuthError{
		Code:        "temporarily_unavailable",
		Description: fmt.Sprintf("too many token requests — retry after %d seconds", retryAfter),
		StatusCode:  http.StatusTooManyRequests,
	}).WriteJSON(w)
}
