package shared

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// contrastRatio is the WCAG 2.x ratio of two #rrggbb colours.
func contrastRatio(t *testing.T, a, b string) float64 {
	t.Helper()
	lum := func(hex string) float64 {
		require.Lenf(t, hex, 7, "want #rrggbb, got %q", hex)
		var ch [3]float64
		for i := range ch {
			v, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
			require.NoError(t, err)
			c := float64(v) / 255
			if c <= 0.04045 {
				ch[i] = c / 12.92
			} else {
				ch[i] = math.Pow((c+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*ch[0] + 0.7152*ch[1] + 0.0722*ch[2]
	}
	la, lb := lum(a), lum(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// TestSystemBrandingDefaults_MeetAA checks the pairs the system themes render
// (DESIGN-SYSTEM.md 3.5): text 4.5:1, input borders and status dots 3:1.
func TestSystemBrandingDefaults_MeetAA(t *testing.T) {
	for _, theme := range SystemBrandingThemeDefaults() {
		t.Run(theme.Name, func(t *testing.T) {
			if theme.Name == "dark" {
				t.Skip("UIX-205 replaces the dark palette")
			}
			var m struct {
				Colors     map[string]string `json:"colors"`
				Components map[string]json.RawMessage
			}
			require.NoError(t, json.Unmarshal([]byte(theme.Metadata), &m))
			component := func(name string) map[string]string {
				var c map[string]string
				require.NoError(t, json.Unmarshal(m.Components[name], &c), name)
				return c
			}
			c := m.Colors
			pairs := []struct {
				name     string
				fg, bg   string
				minRatio float64
			}{
				{"text / app background", c["textPrimary"], c["appBackground"], 4.5},
				{"text / card", c["textPrimary"], c["cardBackground"], 4.5},
				{"muted / app background", c["textMuted"], c["appBackground"], 4.5},
				{"muted / card", c["textMuted"], c["cardBackground"], 4.5},
				{"muted / accent (hover)", c["textMuted"], c["accent"], 4.5},
				{"primary as link / card", c["primary"], c["cardBackground"], 4.5},
				{"primary button text", component("primaryButton")["textColor"], component("primaryButton")["background"], 4.5},
				{"primary button text on hover", component("primaryButton")["textColor"], component("primaryButton")["hoverColor"], 4.5},
				{"destructive button text", component("destructiveButton")["textColor"], component("destructiveButton")["background"], 4.5},
				{"destructive button text on hover", component("destructiveButton")["textColor"], component("destructiveButton")["hoverColor"], 4.5},
				{"table header text / header", component("tableHeader")["textColor"], component("tableHeader")["background"], 4.5},
				{"input border / input", component("input")["borderColor"], component("input")["background"], 3},
				{"switch off / card", component("switch")["uncheckedBackground"], c["cardBackground"], 3},
				{"switch thumb / switch off", component("switch")["thumbColor"], component("switch")["uncheckedBackground"], 3},
			}
			var badges map[string]map[string]string
			require.NoError(t, json.Unmarshal(m.Components["badges"], &badges))
			for group, badge := range badges {
				pairs = append(pairs, struct {
					name     string
					fg, bg   string
					minRatio float64
				}{"status dot " + group, badge["dotColor"], badge["background"], 3})
			}
			for _, p := range pairs {
				require.GreaterOrEqualf(t, contrastRatio(t, p.fg, p.bg), p.minRatio, "%s: %s on %s", p.name, p.fg, p.bg)
			}
		})
	}
}
