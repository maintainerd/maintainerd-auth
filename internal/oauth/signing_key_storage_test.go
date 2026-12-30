package oauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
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

// PLT-074: `auth reencrypt` moves the stored signing keys to the current key,
// leaves those that are there already, and counts one that no key opens.
func TestReencryptSigningKeys(t *testing.T) {
	origKey, origPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(origKey); config.ReplaceAppEncryptionPreviousKeys(origPrev) })
	oldKEK, newKEK, lostKEK := []byte("00000000000000000000000000000001"), []byte("00000000000000000000000000000002"), []byte("00000000000000000000000000000003")
	privPEM := []byte("private key")
	seal := func(kek []byte) []byte {
		sealed, err := crypto.EncryptSigningKey(privPEM, kek)
		require.NoError(t, err)
		return sealed
	}
	legacy, err := crypto.EncryptBytes(privPEM, newKEK)
	require.NoError(t, err)
	config.ReplaceAppEncryptionKey(newKEK)
	config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKEK})

	db, mock := newMockDB(t)
	columns := []string{"signing_key_id", "kid", "private_key_encrypted", "key_encryption_key_id"}
	mock.ExpectQuery(`SELECT \* FROM "signing_keys" WHERE key_encryption_key_id IN`).WillReturnRows(sqlmock.NewRows(columns).
		AddRow(1, "old", seal(oldKEK), kekHKDFv2).
		AddRow(2, "current", seal(newKEK), kekHKDFv2).
		AddRow(3, "legacy envelope", legacy, kekMasterV1).
		AddRow(4, "lost", seal(lostKEK), kekHKDFv2))
	for range 2 {
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "signing_keys" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
	}
	sealed, failed, err := ReencryptSigningKeys(context.Background(), db)
	require.NoError(t, err)
	assert.Equal(t, 2, sealed)
	assert.Equal(t, 1, failed)
	require.NoError(t, mock.ExpectationsWereMet())

	mock.ExpectQuery(`SELECT`).WillReturnError(errors.New("connection lost"))
	_, _, err = ReencryptSigningKeys(context.Background(), db)
	assert.ErrorContains(t, err, "signing keys: connection lost")
}
