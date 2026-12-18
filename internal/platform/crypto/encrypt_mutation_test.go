package crypto

import (
	"bytes"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-020: tests for the survivors of the operator mutation run
// (go run ./scripts/mutate ./internal/platform/crypto).
func TestAtRest_MutationSurvivors(t *testing.T) {
	origKey, origPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(origKey); config.ReplaceAppEncryptionPreviousKeys(origPrev) })
	k := func(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

	t.Run("a value under the second of two retired keys still opens", func(t *testing.T) {
		config.ReplaceAppEncryptionKey(k(3))
		config.ReplaceAppEncryptionPreviousKeys(nil)
		sealed, err := EncryptAtRest("rotated-twice", testAAD)
		require.NoError(t, err)
		config.ReplaceAppEncryptionKey(k(1))
		config.ReplaceAppEncryptionPreviousKeys([][]byte{k(2), k(3)})
		got, err := DecryptAtRest(sealed, testAAD)
		require.NoError(t, err)
		assert.Equal(t, "rotated-twice", got)
	})

	t.Run("a legacy value with no key configured says so", func(t *testing.T) {
		legacy, err := EncryptString("legacy", k(9))
		require.NoError(t, err)
		config.ReplaceAppEncryptionKey(nil)
		config.ReplaceAppEncryptionPreviousKeys(nil)
		_, err = DecryptAtRest(legacy, testAAD)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no encryption key configured")
	})

	t.Run("an envelope with an empty key id is not an at-rest value", func(t *testing.T) {
		assert.False(t, IsEncryptedAtRest(atRestKeyPrefix+":payload"))
		assert.True(t, IsEncryptedAtRest(atRestKeyPrefix+"abcd1234:payload"))
	})
}
