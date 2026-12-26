package jwt

import (
	"context"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// signForTest signs claims with the active key under method (no kid, which is
// verified against the active key).
func signForTest(t *testing.T, method jwtlib.SigningMethod, claims jwtlib.MapClaims) string {
	t.Helper()
	priv, _ := activeSigningKeyForTest()
	tok, err := jwtlib.NewWithClaims(method, claims).SignedString(priv)
	require.NoError(t, err)
	return tok
}

func timedClaims(iat, exp time.Time) jwtlib.MapClaims {
	return jwtlib.MapClaims{
		"sub": "user-uuid", "aud": "myapp", "iss": testIssuer, "jti": generateSecureJTI(),
		"iat": jwtlib.NewNumericDate(iat), "exp": jwtlib.NewNumericDate(exp),
	}
}

// TST-007 cases 1-3: exp is enforced with exactly the 30 s leeway, and a
// not-yet-valid token is refused.
func TestValidateToken_ExpiryAndNotBefore(t *testing.T) {
	initTestJWTKeys(t)
	allowTestIssuers(t)
	now := time.Now()

	t.Run("expired beyond the leeway is rejected", func(t *testing.T) {
		_, err := ValidateTokenWithContext(context.Background(), signForTest(t, jwtlib.SigningMethodRS256, timedClaims(now.Add(-time.Hour), now.Add(-tokenValidationLeeway-5*time.Second))))
		require.Error(t, err)
		assert.ErrorIs(t, err, jwtlib.ErrTokenExpired)
	})
	t.Run("expired within the leeway is accepted", func(t *testing.T) {
		_, err := ValidateTokenWithContext(context.Background(), signForTest(t, jwtlib.SigningMethodRS256, timedClaims(now.Add(-time.Hour), now.Add(-tokenValidationLeeway+5*time.Second))))
		require.NoError(t, err)
	})
	t.Run("nbf beyond the leeway is rejected", func(t *testing.T) {
		c := timedClaims(now, now.Add(time.Hour))
		c["nbf"] = jwtlib.NewNumericDate(now.Add(tokenValidationLeeway + 5*time.Second))
		_, err := ValidateTokenWithContext(context.Background(), signForTest(t, jwtlib.SigningMethodRS256, c))
		require.Error(t, err)
		assert.ErrorIs(t, err, jwtlib.ErrTokenNotValidYet)
	})
}

// OAU-007: an id_token_hint may be expired, but must still be authentic.
func TestValidateIDTokenHint_AcceptsExpiredButAuthentic(t *testing.T) {
	initTestJWTKeys(t)
	allowTestIssuers(t)
	now := time.Now()
	expired := signForTest(t, jwtlib.SigningMethodRS256, timedClaims(now.Add(-2*time.Hour), now.Add(-time.Hour)))

	claims, err := ValidateIDTokenHint(context.Background(), expired)
	require.NoError(t, err)
	assert.Equal(t, "user-uuid", claims["sub"])

	_, err = ValidateIDTokenHint(context.Background(), expired[:len(expired)-4]+"AAAA")
	require.Error(t, err, "a forged signature is still refused")

	foreign := timedClaims(now.Add(-2*time.Hour), now.Add(-time.Hour))
	foreign["iss"] = "https://evil.example.com"
	_, err = ValidateIDTokenHint(context.Background(), signForTest(t, jwtlib.SigningMethodRS256, foreign))
	require.Error(t, err, "a foreign issuer is still refused")
}

// TST-007 cases 5-6: only RS256 and PS256 are accepted. PS384/PS512 signed with
// the real key, and an unsigned alg=none token, are refused.
func TestValidateToken_RejectsOtherAlgorithms(t *testing.T) {
	initTestJWTKeys(t)
	allowTestIssuers(t)
	now := time.Now()

	for _, m := range []jwtlib.SigningMethod{jwtlib.SigningMethodPS384, jwtlib.SigningMethodPS512} {
		t.Run(m.Alg(), func(t *testing.T) {
			_, err := ValidateTokenWithContext(context.Background(), signForTest(t, m, timedClaims(now, now.Add(time.Hour))))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unexpected RSA-PSS signing method")
		})
	}
	t.Run("PS256 control is accepted", func(t *testing.T) {
		_, err := ValidateTokenWithContext(context.Background(), signForTest(t, jwtlib.SigningMethodPS256, timedClaims(now, now.Add(time.Hour))))
		require.NoError(t, err)
	})
	t.Run("none", func(t *testing.T) {
		tok, err := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, timedClaims(now, now.Add(time.Hour))).
			SignedString(jwtlib.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		_, err = ValidateTokenWithContext(context.Background(), tok)
		require.Error(t, err)
	})
}
