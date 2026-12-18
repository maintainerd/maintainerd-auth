package oauth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

// PLT-018: signing keys are sealed under their own HKDF subkey (v2), v1 rows
// sealed under the master key still load, and so do rows sealed under a key
// that has since been rotated into APP_ENCRYPTION_KEYS_PREVIOUS.
func TestRowPrivateKey_StorageVersions(t *testing.T) {
	origKey, origPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(origKey); config.ReplaceAppEncryptionPreviousKeys(origPrev) })
	oldKEK := []byte("00000000000000000000000000000001")
	newKEK := []byte("00000000000000000000000000000002")

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	config.ReplaceAppEncryptionKey(oldKEK)
	config.ReplaceAppEncryptionPreviousKeys(nil)
	sealed, kekID, err := encryptPrivateKeyForStorage(privPEM)
	require.NoError(t, err)
	assert.Equal(t, kekHKDFv2, kekID)
	_, err = crypto.DecryptBytes(sealed, oldKEK)
	assert.Error(t, err, "v2 rows are not sealed under the master key")

	legacy, err := crypto.EncryptBytes(privPEM, oldKEK)
	require.NoError(t, err)

	for name, row := range map[string]*SigningKey{
		"v2":        {PrivateKeyEncrypted: sealed, KeyEncryptionKeyID: kekHKDFv2},
		"legacy v1": {PrivateKeyEncrypted: legacy, KeyEncryptionKeyID: kekMasterV1},
	} {
		config.ReplaceAppEncryptionKey(oldKEK)
		config.ReplaceAppEncryptionPreviousKeys(nil)
		got, err := rowPrivateKey(row)
		require.NoError(t, err, name)
		assert.True(t, key.Equal(got), name)

		config.ReplaceAppEncryptionKey(newKEK)
		config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKEK})
		got, err = rowPrivateKey(row)
		require.NoError(t, err, name+" after rotation")
		assert.True(t, key.Equal(got), name+" after rotation")

		config.ReplaceAppEncryptionPreviousKeys(nil)
		_, err = rowPrivateKey(row)
		assert.Error(t, err, name+" without the old key")
	}
}
