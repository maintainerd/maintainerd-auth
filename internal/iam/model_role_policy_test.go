package iam

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRolePolicyModel(t *testing.T) {
	t.Run("table name", func(t *testing.T) {
		assert.Equal(t, "role_policies", RolePolicy{}.TableName())
	})

	t.Run("before create assigns uuid when nil", func(t *testing.T) {
		m := &RolePolicy{}

		require.NoError(t, m.BeforeCreate(nil))

		assert.NotEqual(t, uuid.Nil, m.RolePolicyUUID)
	})

	t.Run("before create preserves existing uuid", func(t *testing.T) {
		id := uuid.New()
		m := &RolePolicy{RolePolicyUUID: id}

		require.NoError(t, m.BeforeCreate(nil))

		assert.Equal(t, id, m.RolePolicyUUID)
	})
}
