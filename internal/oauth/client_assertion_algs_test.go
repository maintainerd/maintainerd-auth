package oauth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

func ecPublicJWK(t *testing.T, key *ecdsa.PrivateKey, kid, crv string) map[string]string {
	t.Helper()
	pub, err := key.PublicKey.Bytes() // 0x04 || X || Y
	require.NoError(t, err)
	half := (len(pub) - 1) / 2
	return map[string]string{
		"kty": "EC", "kid": kid, "crv": crv,
		"x": base64.RawURLEncoding.EncodeToString(pub[1 : 1+half]),
		"y": base64.RawURLEncoding.EncodeToString(pub[1+half:]),
	}
}

// TST-016 FAPI-1: a private_key_jwt client may sign with PS256 or ES256, the
// algorithms FAPI 2.0 requires, and each only verifies with a key of its type.
func TestAuthenticatePrivateKeyJWT_ModernAlgorithms(t *testing.T) {
	clientID := "modern-client"
	rsaKey := genRSAKey(t)
	p256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	stranger, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	var rsaSet struct {
		Keys []json.RawMessage `json:"keys"`
	}
	require.NoError(t, json.Unmarshal(buildRSAPublicKeyJWK(t, rsaKey, "rsa"), &rsaSet))
	// The EC key comes first, so an assertion without a kid must be matched by type.
	jwks, err := json.Marshal(map[string]any{"keys": []any{
		ecPublicJWK(t, p256, "p256", "P-256"), ecPublicJWK(t, p384, "p384", "P-384"), rsaSet.Keys[0],
	}})
	require.NoError(t, err)
	client := &Client{ClientID: 1, Identifier: &clientID, JWKS: datatypes.JSON(jwks)}

	for name, tc := range map[string]struct {
		method jwtlib.SigningMethod
		key    crypto.Signer
		kid    string
		ok     bool
	}{
		"PS256":                         {jwtlib.SigningMethodPS256, rsaKey, "rsa", true},
		"PS256 without a kid":           {jwtlib.SigningMethodPS256, rsaKey, "", true},
		"ES256":                         {jwtlib.SigningMethodES256, p256, "p256", true},
		"ES256 without a kid":           {jwtlib.SigningMethodES256, p256, "", true},
		"RS256 still works":             {jwtlib.SigningMethodRS256, rsaKey, "rsa", true},
		"ES256 by someone else's key":   {jwtlib.SigningMethodES256, stranger, "p256", false},
		"ES256 naming an RSA key":       {jwtlib.SigningMethodES256, p256, "rsa", false},
		"ES256 naming a P-384 key":      {jwtlib.SigningMethodES256, p256, "p384", false},
		"PS256 naming an EC key":        {jwtlib.SigningMethodPS256, rsaKey, "p256", false},
		"ES384 is not an accepted algo": {jwtlib.SigningMethodES384, p384, "p384", false},
	} {
		t.Run(name, func(t *testing.T) {
			token := jwtlib.NewWithClaims(tc.method, jwtlib.MapClaims{
				"iss": clientID, "sub": clientID, "aud": config.AppPublicHostname, "jti": newTestAssertionJTI(),
				"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
			})
			if tc.kid != "" {
				token.Header["kid"] = tc.kid
			}
			signed, err := token.SignedString(tc.key)
			require.NoError(t, err)

			got, oerr := authenticatePrivateKeyJWT(context.Background(), testAssertionReplay, client,
				OAuthClientCredentials{ClientID: clientID, ClientAssertionType: assertionTypeJWTBearer, ClientAssertion: signed})

			if tc.ok {
				require.Nil(t, oerr)
				assert.Same(t, client, got)
				return
			}
			require.NotNil(t, oerr)
			assert.Equal(t, "invalid_client", oerr.Code)
		})
	}
}
