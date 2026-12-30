package security

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

const (
	// attemptHold is how long a place is kept when its request died before giving
	// it back; longer than any request may run.
	attemptHold = 60 * time.Second
	// attemptMaxWait is how long a guess waits for a place before it is refused.
	attemptMaxWait = 3 * time.Second
	attemptPoll    = 25 * time.Millisecond
)

// ErrTooManyAtOnce refuses a guess because others for the same identifier are
// still being checked. Nothing was compared, so it is not a failed attempt.
var ErrTooManyAtOnce = errors.New("too many attempts at the same time, retry shortly")

// takeAttemptScript takes one of the places left for an identifier: the maximum
// less the failures already counted, and at least one, so that the lock itself
// stays the decision of CheckRateLimit.
var takeAttemptScript = redis.NewScript(`
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - ARGV[3])
local places = math.max(1, tonumber(ARGV[2]) - tonumber(redis.call('GET', KEYS[2]) or '0'))
if redis.call('ZCARD', KEYS[1]) >= places then return 0 end
redis.call('ZADD', KEYS[1], now, ARGV[1])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
return 1
`)

// BeginAttempt takes a place for one guess of a password or code, and must be
// called before the limit is checked. The limits are read before a guess and
// written after it, so without it every guess of a burst reads the same count
// and all are compared (CVE-2024-4629 is that bug in Keycloak). With it no more
// guesses run at once than the identifier has failures left; the others wait.
//
// maxAttempts is the limit of identifier; 1 checks its guesses one by one, for
// limits that are counted somewhere else. release gives the place back, after
// the outcome was recorded; it is never nil.
func BeginAttempt(ctx context.Context, identifier string, maxAttempts int) (release func(), err error) {
	release = func() {}
	if rateLimiterClient == nil {
		limiterNotConfigured(ctx, "BeginAttempt")
		return release, nil
	}
	ctx, span := otel.Tracer("security").Start(ctx, "security.begin_attempt")
	defer span.End()

	place, key := uuid.NewString(), "rl:doing:"+identifier
	deadline := time.Now().Add(attemptMaxWait)
	for {
		// The place outlives a client that hangs up, as the guess itself does.
		taken, err := takeAttemptScript.Run(context.WithoutCancel(ctx), rateLimiterClient, []string{key, rateLimitCountKey(identifier)},
			place, max(1, maxAttempts), attemptHold.Milliseconds()).Int()
		if err != nil {
			span.SetStatus(codes.Error, "rate limiter unavailable")
			return release, limiterOutage(ctx, "BeginAttempt", err)
		}
		if taken == 1 {
			return func() { _ = rateLimiterClient.ZRem(context.WithoutCancel(ctx), key, place).Err() }, nil
		}
		wait := attemptPoll + rand.N(attemptPoll) // #nosec G404 -- only spreads the retries
		if time.Now().Add(wait).After(deadline) {
			span.SetStatus(codes.Error, "too many attempts at once")
			return release, ErrTooManyAtOnce
		}
		select {
		case <-ctx.Done():
			return release, ErrTooManyAtOnce
		case <-time.After(wait):
		}
	}
}

// CountSend counts one message (a code or a link) to identifier and refuses it
// past the limit, also when many are asked for at the same moment.
func CountSend(ctx context.Context, identifier string) error {
	release, err := BeginAttempt(ctx, identifier, MaxLoginAttempts)
	if err != nil {
		return err
	}
	defer release()
	if err := CheckRateLimit(ctx, identifier); err != nil {
		return err
	}
	RecordFailedAttempt(ctx, identifier)
	return nil
}
