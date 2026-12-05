package iam

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPolicyVersionHistoryModel(t *testing.T) {
	t.Run("table name", func(t *testing.T) {
		assert.Equal(t, "policy_version_history", PolicyVersionHistory{}.TableName())
	})

	t.Run("before create assigns uuid when nil", func(t *testing.T) {
		m := &PolicyVersionHistory{}

		require.NoError(t, m.BeforeCreate(nil))

		assert.NotEqual(t, uuid.Nil, m.PolicyVersionHistoryUUID)
	})

	t.Run("before create preserves existing uuid", func(t *testing.T) {
		id := uuid.New()
		m := &PolicyVersionHistory{PolicyVersionHistoryUUID: id}

		require.NoError(t, m.BeforeCreate(nil))

		assert.Equal(t, id, m.PolicyVersionHistoryUUID)
	})
}
