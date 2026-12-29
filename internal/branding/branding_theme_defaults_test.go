package branding

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// The look is in maintainerd-ui; a system theme that repeated it would freeze it
// for every tenant that has the theme (UIX-387).
func TestSystemBrandingThemes_HoldOnlyWhatTheyChange(t *testing.T) {
	changes := map[string][]string{}
	for _, theme := range SystemBrandingThemeDefaults() {
		var metadata map[string]any
		require.NoError(t, json.Unmarshal([]byte(theme.Metadata), &metadata))
		for _, key := range []string{"colors", "font", "effects", "components"} {
			if _, ok := metadata[key]; ok {
				changes[theme.Name] = append(changes[theme.Name], key)
			}
		}
		require.Contains(t, []any{"light", "dark"}, metadata["mode"], theme.Name)
	}
	require.Equal(t, map[string][]string{"light": {"colors", "components"}}, changes)
}

// The palette of the look is checked where it is, in maintainerd-ui. This is
// what the "light" theme puts over it.
func TestLightTopBar_MeetsAA(t *testing.T) {
	colors := lightTopBar["colors"].(map[string]any)
	bar := colors["topPanelBackground"].(string)
	require.GreaterOrEqual(t, contrast(colors["topPanelText"].(string), bar), 4.5)
	for name, part := range lightTopBar["components"].(map[string]any) {
		require.GreaterOrEqual(t, contrast(part.(map[string]any)["textColor"].(string), bar), 4.5, name)
	}
}
