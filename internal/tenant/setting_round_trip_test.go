package tenant

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MTN-021: what GET returns for each settings section is accepted by PUT.
// The defaults copied an empty list as a nil slice, so GET answered
// "exempt_ips": null and "event_types": null, which PUT refused.
func TestTenantSettings_DefaultsRoundTripThroughValidation(t *testing.T) {
	validate := map[string]func(TenantSettingUpdateConfigRequestDTO) error{
		"rate_limit":  TenantSettingUpdateConfigRequestDTO.ValidateRateLimitConfig,
		"audit":       TenantSettingUpdateConfigRequestDTO.ValidateAuditConfig,
		"maintenance": TenantSettingUpdateConfigRequestDTO.ValidateMaintenanceConfig,
	}
	for section, check := range validate {
		t.Run(section, func(t *testing.T) {
			raw, err := json.Marshal(MustDefaultTenantSettingConfig(section))
			require.NoError(t, err)
			assert.NotRegexp(t, `"(exempt_ips|event_types)":null`, string(raw), "an empty list must not be null")
			var body TenantSettingUpdateConfigRequestDTO
			require.NoError(t, json.Unmarshal(raw, &body))
			assert.NoError(t, check(body))
		})
	}
	t.Run("a stored null list is still accepted", func(t *testing.T) {
		assert.NoError(t, TenantSettingUpdateConfigRequestDTO{"exempt_ips": nil}.ValidateRateLimitConfig())
		assert.NoError(t, TenantSettingUpdateConfigRequestDTO{"event_types": nil}.ValidateAuditConfig())
	})
}
