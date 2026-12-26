package jwt

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rawToken assembles header.claims.sig from JSON text, so malformed claim
// types and header fields reach the validator exactly as an attacker sends them.
func rawToken(t *testing.T, header, claims string, sign bool) string {
	t.Helper()
	in := base64.RawURLEncoding.EncodeToString([]byte(header)) + "." + base64.RawURLEncoding.EncodeToString([]byte(claims))
	if !sign {
		return in + "."
	}
	priv, _ := activeSigningKeyForTest()
	sig, err := jwtlib.SigningMethodRS256.Sign(in, priv)
	require.NoError(t, err)
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// TST-007 cases 4, 6, 8, 10: malformed exp, alg spellings, a foreign issuer
// and an array audience, each on an otherwise valid token signed by the real
// key, so only the case under test can cause the refusal.
func TestValidateToken_ClaimAndHeaderEdgeCases(t *testing.T) {
	initTestJWTKeys(t)
	now := time.Now().Unix()
	base := func(exp string) string {
		c := `{"sub":"u1","aud":"app","iss":"` + testIssuer + `","iat":` + itoa(now) + `,"jti":"j-` + itoa(now) + `","token_type":"access_token"`
		if exp != "" {
			c += `,"exp":` + exp
		}
		return c + "}"
	}
	// Access tokens carry typ at+jwt (RFC 9068, TOK-008).
	rs256 := `{"alg":"RS256","typ":"at+jwt"}`

	t.Run("control: a well-formed token is accepted", func(t *testing.T) {
		_, err := ValidateAccessToken(rawToken(t, rs256, base(itoa(now+600)), true))
		require.NoError(t, err)
	})

	for name, exp := range map[string]string{
		"exp as a string": `"` + itoa(now+600) + `"`,
		"exp missing":     "",
		"exp null":        "null",
		// Overflows the time conversion and reads as long expired.
		"exp 1e20": "1e20",
	} {
		t.Run(name+" is rejected (case 4)", func(t *testing.T) {
			_, err := ValidateTokenWithContext(context.Background(), rawToken(t, rs256, base(exp), true))
			assert.Error(t, err)
		})
	}

	// BUG (found here, not fixed: tests-only pass): golang-jwt treats a numeric
	// date of 0 as "not set", and validateTokenClaims only checks that the exp
	// KEY exists, so a correctly signed token with "exp":0 never expires. No
	// mint path writes exp 0 today, so it is defence in depth, not an open
	// door. Fix: require GetExpirationTime() to be non-nil in
	// validateTokenClaims (or jwtlib.WithExpirationRequired()).
	t.Run("exp zero is rejected (case 4)", func(t *testing.T) {
		_, err := ValidateTokenWithContext(context.Background(), rawToken(t, rs256, base("0"), true))
		assert.Error(t, err)
	})

	for name, header := range map[string]string{
		"alg none":    `{"alg":"none"}`,
		"alg NONE":    `{"alg":"NONE"}`,
		"alg missing": `{"typ":"JWT"}`,
		"alg HS256":   `{"alg":"HS256"}`,
	} {
		t.Run(name+" is rejected (case 6)", func(t *testing.T) {
			_, err := ValidateTokenWithContext(context.Background(), rawToken(t, header, base(itoa(now+600)), false))
			assert.Error(t, err)
			_, err = ValidateTokenWithContext(context.Background(), rawToken(t, header, base(itoa(now+600)), true))
			assert.Error(t, err, "not even with a real RS256 signature under a different alg")
		})
	}

	t.Run("a foreign issuer is rejected even when correctly signed (case 8)", func(t *testing.T) {
		c := `{"sub":"u1","aud":"app","iss":"https://evil.example","iat":` + itoa(now) + `,"exp":` + itoa(now+600) + `,"jti":"j-evil"}`
		_, err := ValidateTokenWithContext(context.Background(), rawToken(t, rs256, c, true))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a recognized issuer")
	})

	// Decided and pinned: aud must be a single string. Every token this server
	// mints has one audience, and the claim readers downstream compare it as a
	// string, so an array is refused rather than half-understood.
	t.Run("an array audience is rejected (case 10, pinned)", func(t *testing.T) {
		c := `{"sub":"u1","aud":["app","other"],"iss":"` + testIssuer + `","iat":` + itoa(now) + `,"exp":` + itoa(now+600) + `,"jti":"j-arr"}`
		_, err := ValidateTokenWithContext(context.Background(), rawToken(t, rs256, c, true))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "audience")
	})
}

// TST-007 case 7: keys named or embedded in the header (jwk, jku, x5u) and
// non-RSA algorithms are never used to verify. An attacker who signs with
// their own key and advertises it in the header is refused.
func TestValidateToken_HeaderKeyInjection(t *testing.T) {
	initTestJWTKeys(t)
	claims := timedClaims(time.Now(), time.Now().Add(time.Hour))

	t.Run("RS256 signed by an attacker key embedded as jwk", func(t *testing.T) {
		attacker, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
		tok.Header["jwk"] = map[string]any{
			"kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(attacker.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(attacker.E)).Bytes()),
		}
		tok.Header["jku"] = "https://evil.example/jwks.json"
		tok.Header["x5u"] = "https://evil.example/cert.pem"
		s, err := tok.SignedString(attacker)
		require.NoError(t, err)
		_, err = ValidateTokenWithContext(context.Background(), s)
		assert.Error(t, err)
	})

	t.Run("ES256 with any key", func(t *testing.T) {
		ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		s, err := jwtlib.NewWithClaims(jwtlib.SigningMethodES256, claims).SignedString(ec)
		require.NoError(t, err)
		_, err = ValidateTokenWithContext(context.Background(), s)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unexpected signing method")
	})

	t.Run("header jku on a genuinely signed token changes nothing", func(t *testing.T) {
		priv, _ := activeSigningKeyForTest()
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
		tok.Header["jku"] = "https://evil.example/jwks.json"
		s, err := tok.SignedString(priv)
		require.NoError(t, err)
		_, err = ValidateTokenWithContext(context.Background(), s)
		assert.NoError(t, err, "verification uses the key store, the header is ignored")
	})
}

// TST-007 case 14: a step-up challenge token and a back-channel logout token
// are signed by the same key, and neither may authenticate a request.
func TestValidateAccessToken_RefusesChallengeAndLogoutTokens(t *testing.T) {
	initTestJWTKeys(t)
	challenge, err := GenerateStepUpChallengeToken("user-uuid", time.Minute)
	require.NoError(t, err)
	_, err = ValidateAccessToken(challenge)
	assert.Error(t, err, "step-up challenge handle as bearer")

	logout, err := GenerateLogoutToken(testIssuer, "client-1", "user-uuid", "sid-1")
	require.NoError(t, err)
	_, err = ValidateAccessToken(logout)
	assert.Error(t, err, "back-channel logout token as bearer")
}

func itoa(n int64) string { return big.NewInt(n).String() }
