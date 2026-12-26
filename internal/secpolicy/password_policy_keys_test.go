package secpolicy

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// ARC-005: the enforced policy and the settings schema use the same key names.
// A key spelled differently in one of them would be stored and never enforced.
func TestPasswordPolicyKeysAreTheSchemaKeys(t *testing.T) {
	raw, err := json.Marshal(security.PasswordPolicy{})
	require.NoError(t, err)
	var enforced map[string]any
	require.NoError(t, json.Unmarshal(raw, &enforced))

	schema := MustDefaultSecuritySettingConfig(settingKeyPassword)
	for key := range schema {
		assert.Contains(t, enforced, key, "a password setting nothing enforces")
	}
	for key := range enforced {
		assert.Contains(t, schema, key, "a policy field no setting can reach")
	}
}

func TestPasswordConfigRefusesTheShortKeyNames(t *testing.T) {
	_, err := DecodeSecuritySettingUpdateConfig(settingKeyPassword, strings.NewReader(`{"require_upper":true}`))
	assert.Error(t, err)
}
