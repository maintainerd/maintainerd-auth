package mfa

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

// sealTOTPSecret encrypts a TOTP seed the way the store holds it. Plaintext
// rows are no longer accepted as secrets (PLT-018), so fixtures must be sealed.
func sealTOTPSecret(t *testing.T, plain string) string {
	t.Helper()
	if len(config.AppEncryptionKey()) != 32 {
		orig := config.AppEncryptionKey()
		config.ReplaceAppEncryptionKey([]byte("12345678901234567890123456789012"))
		t.Cleanup(func() { config.ReplaceAppEncryptionKey(orig) })
	}
	sealed, err := crypto.EncryptAtRest(plain, totpSecretContext(0)) // fixtures leave UserID unset
	require.NoError(t, err)
	return sealed
}
