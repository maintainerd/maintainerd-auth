package oauth

import (
	"os"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/outbound"
)

func TestMain(m *testing.M) {
	// APP_PUBLIC_HOSTNAME is a required deployment variable and is now the issuer
	// on every token this server mints, the fallback the issuer allowlist accepts
	// when it is unconfigured, and the audience a client assertion must name. With
	// it empty, jwt validation rejects every self-issued token, so the package's
	// tests need it set exactly as a real process would have it.
	origHost := config.AppPublicHostname
	config.AppPublicHostname = "https://auth.example.com"

	origEncrypt := crypto.EncryptAtRest
	origDecrypt := crypto.DecryptAtRest
	crypto.EncryptAtRest = func(plaintext, _ string) (string, error) {
		if plaintext == "" {
			return "", nil
		}
		return "test-enc:" + plaintext, nil
	}
	crypto.DecryptAtRest = func(ciphertext, _ string) (string, error) {
		return strings.TrimPrefix(ciphertext, "test-enc:"), nil
	}
	// The relying-party stubs (jwks_uri, back-channel logout) listen on loopback,
	// which the outbound policy opens in development only (D4).
	if err := outbound.Configure("development", "", ""); err != nil {
		panic(err)
	}
	code := m.Run()
	crypto.EncryptAtRest = origEncrypt
	crypto.DecryptAtRest = origDecrypt
	config.AppPublicHostname = origHost
	os.Exit(code)
}
