package jwt

import (
	"context"
	"errors"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-027 case 1: a token minted on an injected clock carries that clock's
// iat/nbf/exp, and the Validator enforces exp+leeway to the second on its own
// clock: valid at T-1s, rejected at T and T+1s, where T = exp + 30 s leeway.
func TestValidator_ExpiryBoundaryOnTheInjectedClock(t *testing.T) {
	initTestJWTKeys(t)
	allowTestIssuers(t)
	t0 := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)
	fake := clock.NewFake(t0)
	ttl := 10 * time.Minute

	tok, err := Minter{Clock: fake}.MintAccessToken(context.Background(), AccessTokenRequest{
		Subject: "user-uuid", ClientID: "myapp", ClientDomain: nil, Realm: "tenant", TenantUUID: "tenant-uuid",
		Options: &AccessTokenOptions{AccessTokenTTL: ttl},
	})
	require.NoError(t, err)
	claims, _, err := ParseTokenUnverified(tok)
	require.NoError(t, err)
	assert.Equal(t, float64(t0.Unix()), claims["iat"], "iat comes from the minter's clock")
	assert.Equal(t, float64(t0.Unix()), claims["nbf"])
	assert.Equal(t, float64(t0.Add(ttl).Unix()), claims["exp"])

	boundary := t0.Add(ttl + tokenValidationLeeway)
	for _, tc := range []struct {
		name string
		at   time.Time
		ok   bool
	}{
		{"before nbf beyond the leeway", t0.Add(-tokenValidationLeeway - time.Second), false},
		{"at nbf minus the leeway", t0.Add(-tokenValidationLeeway), true},
		{"T-1s", boundary.Add(-time.Second), true},
		{"T", boundary, false},
		{"T+1s", boundary.Add(time.Second), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake.Set(tc.at)
			_, err := Validator{Clock: fake}.ValidateAccessToken(context.Background(), tok)
			if tc.ok {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.True(t, assertTimeErr(err), "a time error, got %v", err)
		})
	}

	t.Run("the package functions read the wall clock", func(t *testing.T) {
		// Minted in 2030 on the fake clock: the wall clock has not reached nbf.
		_, err := ValidateAccessTokenWithContext(context.Background(), tok)
		assert.ErrorIs(t, err, jwtlib.ErrTokenNotValidYet)
	})
}

func TestRefreshAndIDTokens_UseTheOptionsClock(t *testing.T) {
	initTestJWTKeys(t)
	allowTestIssuers(t)
	t0 := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)
	fake := clock.NewFake(t0)

	rt, err := GenerateRefreshTokenWithOptionsContext(context.Background(), "user-uuid", testIssuer, "myapp", "tenant", &RefreshTokenOptions{Clock: fake, RefreshTokenTTL: time.Hour})
	require.NoError(t, err)
	c, _, err := ParseTokenUnverified(rt)
	require.NoError(t, err)
	assert.Equal(t, float64(t0.Unix()), c["iat"])
	assert.Equal(t, float64(t0.Add(time.Hour).Unix()), c["exp"])

	id, err := GenerateIDTokenWithContext(context.Background(), "user-uuid", testIssuer, "myapp", "tenant", nil, "", &IDTokenParams{Clock: fake})
	require.NoError(t, err)
	c, _, err = ParseTokenUnverified(id)
	require.NoError(t, err)
	assert.Equal(t, float64(t0.Unix()), c["iat"])
	assert.Equal(t, float64(t0.Unix()), c["auth_time"], "auth_time falls back to the clock, not the wall")
}

func assertTimeErr(err error) bool {
	return errors.Is(err, jwtlib.ErrTokenExpired) || errors.Is(err, jwtlib.ErrTokenNotValidYet)
}
