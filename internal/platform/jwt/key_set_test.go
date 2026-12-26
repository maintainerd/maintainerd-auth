package jwt

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestRSAKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	require.NoError(t, err)
	return k
}

// isolateKeyStore clears the process key set and refresher after the test.
func isolateKeyStore(t *testing.T) {
	t.Helper()
	allowTestIssuers(t)
	t.Cleanup(func() {
		ResetJWTKeys()
		SetKeyRefresher(nil)
	})
}

func mintAccess(t *testing.T) string {
	t.Helper()
	tok, err := GenerateAccessToken("user-uuid", "read", testIssuer, "myapp", "client-1", "provider-1")
	require.NoError(t, err)
	return tok
}

func TestParseSigningKeyPEM(t *testing.T) {
	t.Run("valid 2048-bit key", func(t *testing.T) {
		k := newTestRSAKey(t, 2048)
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
		got, err := ParseSigningKeyPEM(pemBytes)
		require.NoError(t, err)
		assert.True(t, k.Equal(got))
	})
	t.Run("malformed PEM", func(t *testing.T) {
		got, err := ParseSigningKeyPEM([]byte("not a pem"))
		require.Error(t, err)
		assert.Nil(t, got)
		assert.Contains(t, err.Error(), "parse private key from PEM")
	})
	t.Run("key below MinKeySize rejected", func(t *testing.T) {
		k := newTestRSAKey(t, 1024)
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
		got, err := ParseSigningKeyPEM(pemBytes)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.Contains(t, err.Error(), "below minimum")
	})
}

func TestInstallKeySet(t *testing.T) {
	isolateKeyStore(t)
	oldKey, newKey := newTestRSAKey(t, 2048), newTestRSAKey(t, 2048)

	InstallKeySet(oldKey, "old", nil)
	signedByOld := mintAccess(t)

	t.Run("signer becomes the active key", func(t *testing.T) {
		InstallKeySet(newKey, "new", []PublicKeyEntry{{KID: "old", PubKey: &oldKey.PublicKey}})
		k, kid := ActiveSigningKey()
		assert.True(t, newKey.Equal(k))
		assert.Equal(t, "new", kid)
		assert.Equal(t, "new", ActiveKID())
	})
	t.Run("verify-only key still verifies its tokens", func(t *testing.T) {
		InstallKeySet(newKey, "new", []PublicKeyEntry{{KID: "old", PubKey: &oldKey.PublicKey}})
		_, err := ValidateTokenWithContext(context.Background(), signedByOld)
		require.NoError(t, err)
	})
	t.Run("key dropped from the set stops verifying", func(t *testing.T) {
		InstallKeySet(newKey, "new", nil)
		_, err := ValidateTokenWithContext(context.Background(), signedByOld)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown key ID")
	})
	t.Run("nil signer disables signing but keeps verifying", func(t *testing.T) {
		InstallKeySet(nil, "", []PublicKeyEntry{{KID: "old", PubKey: &oldKey.PublicKey}})
		k, kid := ActiveSigningKey()
		assert.Nil(t, k)
		assert.Empty(t, kid)
		_, err := GenerateAccessToken("user-uuid", "read", testIssuer, "myapp", "client-1", "provider-1")
		require.Error(t, err)
		_, err = ValidateTokenWithContext(context.Background(), signedByOld)
		require.NoError(t, err)
	})
}

func TestPrivateKeyRing(t *testing.T) {
	isolateKeyStore(t)
	k := newTestRSAKey(t, 2048)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("empty before install", func(t *testing.T) {
		ResetJWTKeys()
		assert.Empty(t, PrivateKeyRing())
	})
	t.Run("returns what was installed", func(t *testing.T) {
		in := []PrivateKeyEntry{{KID: "b", Key: k, CreatedAt: now}, {KID: "a", Key: k, CreatedAt: now.Add(-time.Hour)}}
		InstallPrivateKeyRing(in)
		in[0].KID = "mutated-by-caller"
		got := PrivateKeyRing()
		require.Len(t, got, 2)
		assert.Equal(t, "b", got[0].KID, "install keeps its own copy")
		assert.Equal(t, "a", got[1].KID)
		got[1].KID = "mutated-by-reader"
		assert.Equal(t, "a", PrivateKeyRing()[1].KID, "reader gets a copy")
	})
}

func TestVerificationKeyWithRefresh(t *testing.T) {
	isolateKeyStore(t)
	rotated, current := newTestRSAKey(t, 2048), newTestRSAKey(t, 2048)
	InstallKeySet(rotated, "rotated", nil)
	signedByOtherReplica := mintAccess(t)

	t.Run("unknown kid triggers one reload that installs it", func(t *testing.T) {
		InstallKeySet(current, "current", nil)
		var calls atomic.Int32
		SetKeyRefresher(func(context.Context) bool {
			calls.Add(1)
			InstallKeySet(current, "current", []PublicKeyEntry{{KID: "rotated", PubKey: &rotated.PublicKey}})
			return true
		})
		_, err := ValidateTokenWithContext(context.Background(), signedByOtherReplica)
		require.NoError(t, err)
		assert.Equal(t, int32(1), calls.Load())
	})
	t.Run("refresher that did not reload leaves the token rejected", func(t *testing.T) {
		InstallKeySet(current, "current", nil)
		var calls atomic.Int32
		SetKeyRefresher(func(context.Context) bool { calls.Add(1); return false })
		_, err := ValidateTokenWithContext(context.Background(), signedByOtherReplica)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown key ID")
		assert.Equal(t, int32(1), calls.Load())
	})
	t.Run("reload that still lacks the kid rejects", func(t *testing.T) {
		InstallKeySet(current, "current", nil)
		SetKeyRefresher(func(context.Context) bool { return true })
		_, err := ValidateTokenWithContext(context.Background(), signedByOtherReplica)
		require.Error(t, err)
	})
	t.Run("known kid never calls the refresher", func(t *testing.T) {
		InstallKeySet(rotated, "rotated", nil)
		SetKeyRefresher(func(context.Context) bool { t.Fatal("refresher must not run for a known kid"); return false })
		_, err := ValidateTokenWithContext(context.Background(), signedByOtherReplica)
		require.NoError(t, err)
	})
	t.Run("no refresher registered rejects", func(t *testing.T) {
		InstallKeySet(current, "current", nil)
		SetKeyRefresher(nil)
		_, err := ValidateTokenWithContext(context.Background(), signedByOtherReplica)
		require.Error(t, err)
	})
}

func TestScopedClaims(t *testing.T) {
	claims := map[string]any{
		"sub": "u", "name": "Ada", "email": "a@x.io", "email_verified": true,
		"phone_number": "+1", "address": map[string]any{"country": "NZ"}, "custom": "x",
	}
	tests := []struct {
		name   string
		scopes []string
		want   []string
		absent []string
	}{
		// sub is not scope-mapped: the userinfo handler sets it from the token.
		{"openid alone releases no profile claim", []string{"openid"}, nil, []string{"sub", "name", "email", "phone_number", "address"}},
		{"no scopes releases nothing", nil, nil, []string{"sub", "name", "email"}},
		{"profile releases name", []string{"openid", "profile"}, []string{"name"}, []string{"email"}},
		{"email releases email claims", []string{"openid", "email"}, []string{"email", "email_verified"}, []string{"name", "phone_number"}},
		{"phone and address", []string{"openid", "phone", "address"}, []string{"phone_number", "address"}, []string{"email"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ScopedClaims(claims, tc.scopes)
			for _, k := range tc.want {
				assert.Equal(t, claims[k], got[k], k)
			}
			for _, k := range tc.absent {
				assert.NotContains(t, got, k)
			}
			assert.NotContains(t, got, "custom", "unmapped claims are never released")
		})
	}
}

func TestGenerateLoginMFAChallengeTokenWithClaims(t *testing.T) {
	initTestJWTKeys(t)

	t.Run("extra claims are carried", func(t *testing.T) {
		tok, err := GenerateLoginMFAChallengeTokenWithClaims(context.Background(), "user-uuid", "client-uuid", time.Minute, "", []string{"totp"},
			map[string]any{"upstream_sid": "idp-session-1"})
		require.NoError(t, err)
		claims, err := ValidateLoginMFAChallengeToken(context.Background(), tok)
		require.NoError(t, err)
		assert.Equal(t, "idp-session-1", claims["upstream_sid"])
		assert.Equal(t, "client-uuid", claims["client_id"])
		assert.NotContains(t, claims, "primary_amr", "empty primary AMR is omitted")
	})
	t.Run("extra claims never replace the challenge's own", func(t *testing.T) {
		tok, err := GenerateLoginMFAChallengeTokenWithClaims(context.Background(), "user-uuid", "client-uuid", time.Minute, AMRMagicLink, nil,
			map[string]any{"sub": "attacker", "purpose": ChallengePurposeStepUp, "client_id": "other"})
		require.NoError(t, err)
		claims, err := ValidateLoginMFAChallengeToken(context.Background(), tok)
		require.NoError(t, err)
		assert.Equal(t, "user-uuid", claims["sub"])
		assert.Equal(t, ChallengePurposeLoginMFA, claims["purpose"])
		assert.Equal(t, "client-uuid", claims["client_id"])
		assert.Equal(t, AMRMagicLink, claims["primary_amr"])
	})
	t.Run("no signing key", func(t *testing.T) {
		ResetJWTKeys()
		t.Cleanup(func() { initTestJWTKeys(t) })
		_, err := GenerateLoginMFAChallengeTokenWithClaims(context.Background(), "user-uuid", "client-uuid", time.Minute, "", nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "step-up challenge token")
	})
}

func TestParseTokenUnverified(t *testing.T) {
	initTestJWTKeys(t)

	t.Run("decodes claims and alg without verifying", func(t *testing.T) {
		tok := mintAccess(t)
		// Corrupt the signature: an unverified parse must still read the claims.
		tampered := tok[:len(tok)-4] + "AAAA"
		claims, alg, err := ParseTokenUnverified(tampered)
		require.NoError(t, err)
		assert.Equal(t, "RS256", alg)
		assert.Equal(t, testIssuer, claims["iss"])
		assert.Equal(t, "user-uuid", claims["sub"])
	})
	t.Run("malformed token", func(t *testing.T) {
		claims, alg, err := ParseTokenUnverified("not.a.jwt")
		require.Error(t, err)
		assert.Nil(t, claims)
		assert.Empty(t, alg)
	})
}
