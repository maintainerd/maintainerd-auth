package client

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// clientLifetime is a number of seconds a client may set for itself, with the
// spellings config accepts and the longest value that makes sense.
type clientLifetime struct {
	name, alias string
	maxSeconds  int
	maxInWords  string
}

const (
	secondsPerDay  = 24 * 60 * 60
	secondsPerYear = 365 * secondsPerDay
)

// The longest a tenant may set for all its clients, except the access token: it
// cannot be taken back everywhere, so a month is the limit, as at Auth0.
var (
	accessTokenLifetime    = clientLifetime{"access_token_lifetime", "access_token_ttl", 30 * secondsPerDay, "30 days"}
	refreshTokenLifetime   = clientLifetime{"refresh_token_lifetime", "refresh_token_ttl", secondsPerYear, "one year"}
	sessionIdleTimeout     = clientLifetime{"session_idle_timeout", "session_idle_timeout_seconds", secondsPerYear, "one year"}
	sessionAbsoluteTimeout = clientLifetime{"session_absolute_timeout", "session_absolute_timeout_seconds", secondsPerYear, "one year"}
)

// validateClientLifetimes refuses a lifetime that cannot be used. The mapper
// clears what it cannot read, so without this the answer was "saved" for a
// limit that was never set, and a number too large for the column was a server
// error (TEN-034). Absent and null mean: the tenant's value.
func validateClientLifetimes(raw map[string]any) error {
	seconds := map[string]float64{}
	for _, l := range []clientLifetime{accessTokenLifetime, refreshTokenLifetime, sessionIdleTimeout, sessionAbsoluteTimeout} {
		value := firstPresentConfigValue(raw, l.name, l.alias)
		if value == nil || value == "" {
			continue
		}
		n, ok := wholeNumber(value)
		if !ok || n < 1 || n > float64(l.maxSeconds) {
			return fmt.Errorf("config.%s must be a whole number of seconds, from 1 to %d (%s)", l.name, l.maxSeconds, l.maxInWords)
		}
		seconds[l.name] = n
	}
	if err := notShorter(seconds, refreshTokenLifetime, accessTokenLifetime); err != nil {
		return err
	}
	return notShorter(seconds, sessionAbsoluteTimeout, sessionIdleTimeout)
}

func notShorter(seconds map[string]float64, long, short clientLifetime) error {
	l, hasLong := seconds[long.name]
	s, hasShort := seconds[short.name]
	if hasLong && hasShort && l < s {
		return fmt.Errorf("config.%s must not be shorter than config.%s", long.name, short.name)
	}
	return nil
}

func wholeNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, v == math.Trunc(v)
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return float64(n), err == nil
	}
	return 0, false
}
