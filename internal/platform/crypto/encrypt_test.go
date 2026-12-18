package crypto

import (
	"errors"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptDecryptBytes_Roundtrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	t.Run("roundtrip short", func(t *testing.T) {
		plaintext := []byte("hello world")
		ct, err := EncryptBytes(plaintext, key)
		require.NoError(t, err)
		pt, err := DecryptBytes(ct, key)
		require.NoError(t, err)
		assert.Equal(t, plaintext, pt)
	})

	t.Run("roundtrip empty", func(t *testing.T) {
		ct, err := EncryptBytes([]byte{}, key)
		require.NoError(t, err)
		pt, err := DecryptBytes(ct, key)
		require.NoError(t, err)
		assert.Empty(t, pt)
	})

	t.Run("roundtrip 4KB", func(t *testing.T) {
		plaintext := make([]byte, 4096)
		for i := range plaintext {
			plaintext[i] = byte(i % 256)
		}
		ct, err := EncryptBytes(plaintext, key)
		require.NoError(t, err)
		pt, err := DecryptBytes(ct, key)
		require.NoError(t, err)
		assert.Equal(t, plaintext, pt)
	})

	t.Run("different ciphertext for same plaintext", func(t *testing.T) {
		ct1, err := EncryptBytes([]byte("test"), key)
		require.NoError(t, err)
		ct2, err := EncryptBytes([]byte("test"), key)
		require.NoError(t, err)
		assert.NotEqual(t, ct1, ct2)
	})

	t.Run("wrong key fails", func(t *testing.T) {
		ct, err := EncryptBytes([]byte("secret"), key)
		require.NoError(t, err)
		wrongKey := make([]byte, 32)
		wrongKey[0] = 1
		_, err = DecryptBytes(ct, wrongKey)
		require.Error(t, err)
	})

	t.Run("tampered ciphertext fails", func(t *testing.T) {
		ct, err := EncryptBytes([]byte("secret"), key)
		require.NoError(t, err)
		ct[GCMNonceSize+1] ^= 0x01
		_, err = DecryptBytes(ct, key)
		require.Error(t, err)
	})

	t.Run("key too short", func(t *testing.T) {
		_, err := EncryptBytes([]byte("x"), make([]byte, 16))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "32 bytes")
	})

	t.Run("ciphertext too short", func(t *testing.T) {
		_, err := DecryptBytes([]byte{1, 2, 3}, key)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "too short")
	})
}

func TestEncryptDecryptString_Roundtrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	t.Run("roundtrip", func(t *testing.T) {
		ct, err := EncryptString("hello world", key)
		require.NoError(t, err)
		pt, err := DecryptString(ct, key)
		require.NoError(t, err)
		assert.Equal(t, "hello world", pt)
	})

	t.Run("roundtrip empty", func(t *testing.T) {
		ct, err := EncryptString("", key)
		require.NoError(t, err)
		assert.Empty(t, ct)
		pt, err := DecryptString(ct, key)
		require.NoError(t, err)
		assert.Empty(t, pt)
	})

	t.Run("invalid base64", func(t *testing.T) {
		_, err := DecryptString("not!valid!base64", key)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid base64")
	})
}

const testAAD = "clients.secret:1"

func TestEncryptAtRest_DecryptAtRest(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	origEncrypt := EncryptAtRest
	origDecrypt := DecryptAtRest
	defer func() {
		EncryptAtRest = origEncrypt
		DecryptAtRest = origDecrypt
	}()

	EncryptAtRest = func(plaintext, _ string) (string, error) { return EncryptString(plaintext, key) }
	DecryptAtRest = func(ciphertext, _ string) (string, error) { return DecryptString(ciphertext, key) }

	t.Run("roundtrip", func(t *testing.T) {
		ct, err := EncryptAtRest("my secret value", testAAD)
		require.NoError(t, err)
		pt, err := DecryptAtRest(ct, testAAD)
		require.NoError(t, err)
		assert.Equal(t, "my secret value", pt)
	})

	t.Run("empty in = empty out", func(t *testing.T) {
		ct, err := EncryptAtRest("", testAAD)
		require.NoError(t, err)
		assert.Empty(t, ct)
		pt, err := DecryptAtRest("", testAAD)
		require.NoError(t, err)
		assert.Empty(t, pt)
	})
}

func TestSafeDecryptAtRest(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	origEncrypt := EncryptAtRest
	origDecrypt := DecryptAtRest
	defer func() {
		EncryptAtRest = origEncrypt
		DecryptAtRest = origDecrypt
	}()

	EncryptAtRest = func(plaintext, _ string) (string, error) { return EncryptString(plaintext, key) }

	t.Run("decrypts valid ciphertext", func(t *testing.T) {
		ct, err := EncryptAtRest("sensitive data", testAAD)
		require.NoError(t, err)

		DecryptAtRest = func(ciphertext, _ string) (string, error) { return DecryptString(ciphertext, key) }
		result := SafeDecryptAtRest(ct, testAAD)
		assert.Equal(t, "sensitive data", result)
	})

	t.Run("returns empty for empty input", func(t *testing.T) {
		assert.Equal(t, "", SafeDecryptAtRest("", testAAD))
	})

	// PLT-018: undecryptable input is never handed back as the secret.
	t.Run("returns empty on decrypt failure", func(t *testing.T) {
		DecryptAtRest = func(ciphertext, _ string) (string, error) {
			return "", errors.New("decrypt error")
		}
		result := SafeDecryptAtRest("corrupted-data", testAAD)
		assert.Equal(t, "", result)
	})
}

func TestAppEncryptionKey(t *testing.T) {
	origKey := config.AppEncryptionKey()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(origKey) })

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	config.ReplaceAppEncryptionKey(key)

	assert.Equal(t, key, appEncryptionKey())
}

func TestEncryptBytes_ErrorPaths(t *testing.T) {
	t.Run("key too short on encrypt", func(t *testing.T) {
		_, err := encryptBytes([]byte("test"), make([]byte, 16))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "32 bytes")
	})
}

func TestDecryptBytes_ErrorPaths(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	t.Run("key too short on decrypt", func(t *testing.T) {
		ct, err := encryptBytes([]byte("test"), key)
		require.NoError(t, err)
		_, err = decryptBytes(ct, make([]byte, 16))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "32 bytes")
	})
}

func TestEncryptString_ErrorPropagation(t *testing.T) {
	origEncrypt := EncryptBytes
	t.Cleanup(func() { EncryptBytes = origEncrypt })

	EncryptBytes = func(plaintext, key []byte) ([]byte, error) {
		return nil, errors.New("encrypt failure")
	}

	_, err := EncryptString("test", make([]byte, 32))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "encrypt failure")
}

func TestDecryptString_ErrorPropagation(t *testing.T) {
	origDecrypt := DecryptBytes
	t.Cleanup(func() { DecryptBytes = origDecrypt })

	DecryptBytes = func(ciphertext, key []byte) ([]byte, error) {
		return nil, errors.New("decrypt failure")
	}

	_, err := DecryptString("dGVzdA", make([]byte, 32))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decrypt failure")
}

func TestEncryptBytes_FailingRand(t *testing.T) {
	withFailingRand(t)
	_, err := encryptBytes([]byte("test"), make([]byte, 32))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nonce")
}

// Rotation is the whole point of tagging a ciphertext with its key id: before this,
// changing APP_ENCRYPTION_KEY made every stored client secret, webhook signing
// secret and TOTP seed permanently undecryptable.
func TestAtRestKeyRotation(t *testing.T) {
	oldKey := []byte("00000000000000000000000000000001")
	newKey := []byte("00000000000000000000000000000002")

	origKey, origPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() {
		config.ReplaceAppEncryptionKey(origKey)
		config.ReplaceAppEncryptionPreviousKeys(origPrev)
	})

	// Written before the rotation.
	config.ReplaceAppEncryptionKey(oldKey)
	config.ReplaceAppEncryptionPreviousKeys(nil)
	oldCiphertext, err := EncryptAtRest("client-secret", testAAD)
	require.NoError(t, err)
	assert.True(t, IsEncryptedAtRest(oldCiphertext), "a stored value must carry its key id")

	t.Run("the retired key still decrypts its own rows", func(t *testing.T) {
		config.ReplaceAppEncryptionKey(newKey)
		config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKey})

		got, err := DecryptAtRest(oldCiphertext, testAAD)
		require.NoError(t, err)
		assert.Equal(t, "client-secret", got)
	})

	t.Run("new writes use the current key", func(t *testing.T) {
		config.ReplaceAppEncryptionKey(newKey)
		config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKey})

		fresh, err := EncryptAtRest("client-secret", testAAD)
		require.NoError(t, err)
		assert.NotEqual(t, oldCiphertext, fresh)

		// Drop the retired key: the new value must still decrypt, the old must not.
		config.ReplaceAppEncryptionPreviousKeys(nil)
		got, err := DecryptAtRest(fresh, testAAD)
		require.NoError(t, err)
		assert.Equal(t, "client-secret", got)

		_, err = DecryptAtRest(oldCiphertext, testAAD)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no configured key matches key id")
	})

	// A rotation that forgets the old key must fail loudly. Returning the ciphertext
	// as if it were the plaintext would make a webhook sign with the ciphertext and
	// fail verification downstream with no diagnosable cause.
	t.Run("an undecryptable tagged value fails closed", func(t *testing.T) {
		config.ReplaceAppEncryptionKey(newKey)
		config.ReplaceAppEncryptionPreviousKeys(nil)

		assert.Empty(t, SafeDecryptAtRest(oldCiphertext, testAAD))
	})

	// PLT-018: an untagged plaintext value is not accepted as a secret; a
	// database writer could otherwise plant one.
	t.Run("untagged plaintext is refused", func(t *testing.T) {
		config.ReplaceAppEncryptionKey(newKey)
		config.ReplaceAppEncryptionPreviousKeys(nil)

		assert.Empty(t, SafeDecryptAtRest("legacy-plaintext", testAAD))
	})

	// Values written by the pre-tag format are a bare base64 blob; they must still
	// decrypt against whichever configured key produced them.
	t.Run("legacy untagged ciphertext decrypts against any configured key", func(t *testing.T) {
		untagged, err := EncryptString("older-secret", oldKey)
		require.NoError(t, err)
		require.False(t, IsEncryptedAtRest(untagged))

		config.ReplaceAppEncryptionKey(newKey)
		config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKey})

		got, err := DecryptAtRest(untagged, testAAD)
		require.NoError(t, err)
		assert.Equal(t, "older-secret", got)
	})

	t.Run("an empty value round-trips as empty", func(t *testing.T) {
		config.ReplaceAppEncryptionKey(newKey)
		enc, err := EncryptAtRest("", testAAD)
		require.NoError(t, err)
		assert.Empty(t, enc)
		dec, err := DecryptAtRest("", testAAD)
		require.NoError(t, err)
		assert.Empty(t, dec)
	})

	// Two distinct keys must never collide on an id, or the wrong key would be picked.
	t.Run("key ids differ per key", func(t *testing.T) {
		assert.NotEqual(t, atRestKeyID(oldKey), atRestKeyID(newKey))
		assert.Equal(t, atRestKeyID(oldKey), atRestKeyID(oldKey))
	})
}
