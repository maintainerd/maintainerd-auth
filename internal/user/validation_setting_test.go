package user

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserSettingRequestDto_Validate(t *testing.T) {
	t.Run("valid empty (all optional)", func(t *testing.T) {
		d := UserSettingRequestDTO{}
		assert.NoError(t, d.Validate())
	})

	t.Run("valid full", func(t *testing.T) {
		d := UserSettingRequestDTO{
			Timezone:          strPtr("America/New_York"),
			PreferredLanguage: strPtr("en"),
			Locale:            strPtr("en-US"),
		}
		assert.NoError(t, d.Validate())
	})

	t.Run("timezone too long", func(t *testing.T) {
		d := UserSettingRequestDTO{Timezone: strPtr(string(make([]byte, 51)))}
		require.Error(t, d.Validate())
	})

	t.Run("preferred_language too short", func(t *testing.T) {
		d := UserSettingRequestDTO{PreferredLanguage: strPtr("e")}
		require.Error(t, d.Validate())
	})

	t.Run("preferred_language too long", func(t *testing.T) {
		d := UserSettingRequestDTO{PreferredLanguage: strPtr("en-US-extra1")}
		require.Error(t, d.Validate())
	})

	t.Run("locale too short", func(t *testing.T) {
		d := UserSettingRequestDTO{Locale: strPtr("e")}
		require.Error(t, d.Validate())
	})

	t.Run("locale too long", func(t *testing.T) {
		d := UserSettingRequestDTO{Locale: strPtr("en-US-extra1")}
		require.Error(t, d.Validate())
	})
}

// IDP-045: a whitespace-only value is as blank as an empty one.
func TestUserSettingRequestDto_Validate_WhitespaceOnly(t *testing.T) {
	for name, d := range map[string]UserSettingRequestDTO{
		"timezone":           {Timezone: strPtr("   ")},
		"preferred_language": {PreferredLanguage: strPtr("   ")},
		"locale":             {Locale: strPtr("\t \n")},
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, d.Validate())
		})
	}
}
