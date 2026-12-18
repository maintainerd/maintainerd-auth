package crypto

import (
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withAtRestKey(t *testing.T, key []byte) {
	t.Helper()
	origKey, origPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(origKey); config.ReplaceAppEncryptionPreviousKeys(origPrev) })
	config.ReplaceAppEncryptionKey(key)
	config.ReplaceAppEncryptionPreviousKeys(nil)
}

// PLT-018 item 1: a ciphertext is bound to where it is stored.
func TestEncryptAtRest_BindsStorageContext(t *testing.T) {
	withAtRestKey(t, []byte("00000000000000000000000000000001"))

	tenantA := AtRestContext("webhook_endpoints.secret", 1)
	ct, err := EncryptAtRest("signing-secret", tenantA)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(ct, atRestKeyPrefixV2), "new writes use the k2 envelope")

	got, err := DecryptAtRest(ct, tenantA)
	require.NoError(t, err)
	assert.Equal(t, "signing-secret", got)

	_, err = DecryptAtRest(ct, AtRestContext("webhook_endpoints.secret", 2))
	assert.Error(t, err, "copied to another tenant's row")
	_, err = DecryptAtRest(ct, AtRestContext("clients.secret", 1))
	assert.Error(t, err, "copied to another column")
	assert.Empty(t, SafeDecryptAtRest(ct, AtRestContext("webhook_endpoints.secret", 2)))

	_, err = EncryptAtRest("x", "")
	assert.Error(t, err, "a missing context is a bug, not a default")
}

// Rows written before PLT-018 (k1, master key, no AAD) stay readable.
func TestDecryptAtRest_LegacyK1StillDecrypts(t *testing.T) {
	key := []byte("00000000000000000000000000000001")
	withAtRestKey(t, key)

	encoded, err := EncryptString("old-secret", key)
	require.NoError(t, err)
	k1 := atRestKeyPrefix + atRestKeyID(key) + ":" + encoded
	require.True(t, IsEncryptedAtRest(k1))

	got, err := DecryptAtRest(k1, AtRestContext("clients.secret", 7))
	require.NoError(t, err)
	assert.Equal(t, "old-secret", got)
}

// PLT-018 item 2: per-purpose HKDF subkeys, deterministic and distinct from the
// master key and from each other.
func TestDeriveSubkey_DistinctPerPurpose(t *testing.T) {
	master := []byte("00000000000000000000000000000001")
	a1, err := deriveSubkey(master, hkdfInfoAtRest)
	require.NoError(t, err)
	a2, err := deriveSubkey(master, hkdfInfoAtRest)
	require.NoError(t, err)
	s, err := deriveSubkey(master, hkdfInfoSigningKey)
	require.NoError(t, err)

	assert.Len(t, a1, 32)
	assert.Equal(t, a1, a2, "derivation is deterministic")
	assert.NotEqual(t, a1, s, "secrets and signing keys use different subkeys")
	assert.NotEqual(t, master, a1)
}

func TestSigningKeyStorage_UsesSubkey(t *testing.T) {
	master := []byte("00000000000000000000000000000001")

	ct, err := EncryptSigningKey([]byte("pem"), master)
	require.NoError(t, err)
	_, err = DecryptBytes(ct, master)
	assert.Error(t, err, "new rows are not sealed under the master key itself")
	got, err := DecryptSigningKey(ct, master)
	require.NoError(t, err)
	assert.Equal(t, "pem", string(got))
}
