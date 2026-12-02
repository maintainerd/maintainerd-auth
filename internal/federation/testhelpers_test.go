package federation

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/require"
)

// initWIFTestKeys installs a fresh signing key and makes issuer the one
// accepted issuer, restoring both afterwards.
func initWIFTestKeys(t *testing.T, issuer string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	prevPriv, prevPub, prevHost := config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname
	config.AppPublicHostname = issuer
	config.JWTPrivateKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	config.JWTPublicKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&priv.PublicKey)})
	require.NoError(t, jwt.InitJWTKeys())
	jwt.SetAcceptedIssuers([]string{issuer})
	t.Cleanup(func() {
		jwt.ResetAcceptedIssuers()
		jwt.ResetJWTKeys()
		config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname = prevPriv, prevPub, prevHost
	})
}

// mockAccessTokenMinter delegates to the real minter unless mintFn is set.
type mockAccessTokenMinter struct {
	mintFn func(context.Context, jwt.AccessTokenRequest) (string, error)
}

func (m *mockAccessTokenMinter) MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error) {
	if m.mintFn != nil {
		return m.mintFn(ctx, req)
	}
	return jwt.Minter{}.MintAccessToken(ctx, req)
}
