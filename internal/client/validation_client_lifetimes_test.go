package client

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TEN-034: what cannot be used is refused, not dropped behind a "saved".
func TestValidateClientConfig_Lifetimes(t *testing.T) {
	for name, tc := range map[string]struct {
		config map[string]any
		want   string
	}{
		"absent":                   {config: map[string]any{}},
		"null and blank inherit":   {config: map[string]any{"access_token_lifetime": nil, "session_idle_timeout": ""}},
		"numbers and digits":       {config: map[string]any{"access_token_lifetime": float64(3600), "refresh_token_lifetime": " 7200 ", "session_idle_timeout": 60, "session_absolute_timeout": int64(120)}},
		"the longest":              {config: map[string]any{"access_token_lifetime": float64(2592000), "refresh_token_lifetime": float64(31536000)}},
		"too large for the column": {config: map[string]any{"access_token_lifetime": float64(99999999999)}, want: "from 1 to 2592000 (30 days)"},
		"by its other name":        {config: map[string]any{"refresh_token_ttl": float64(31536001)}, want: "config.refresh_token_lifetime must be a whole number"},
		"zero":                     {config: map[string]any{"session_idle_timeout": float64(0)}, want: "session_idle_timeout"},
		"negative":                 {config: map[string]any{"access_token_lifetime": float64(-5)}, want: "access_token_lifetime"},
		"a fraction":               {config: map[string]any{"session_absolute_timeout": 1.5}, want: "session_absolute_timeout"},
		"a word":                   {config: map[string]any{"access_token_lifetime": "x"}, want: "access_token_lifetime"},
		"not a number":             {config: map[string]any{"access_token_lifetime": true}, want: "access_token_lifetime"},
		"refresh before access":    {config: map[string]any{"access_token_lifetime": 60, "refresh_token_lifetime": 59}, want: "config.refresh_token_lifetime must not be shorter than config.access_token_lifetime"},
		"absolute before idle":     {config: map[string]any{"session_idle_timeout": 60, "session_absolute_timeout": 59}, want: "config.session_absolute_timeout must not be shorter"},
	} {
		t.Run(name, func(t *testing.T) {
			err := validateClientLifetimes(tc.config)
			if tc.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.want)
		})
	}
}
