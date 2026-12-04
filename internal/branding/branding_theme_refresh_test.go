package branding

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func defaultMetadata(t *testing.T, name string) string {
	t.Helper()
	for _, theme := range SystemBrandingThemeDefaults() {
		if theme.Name == name {
			return theme.Metadata
		}
	}
	t.Fatalf("no system theme %q", name)
	return ""
}

// Changing a default without recording its hash would make the next change
// treat every tenant still on it as "edited" and never refresh them.
func TestReleasedSystemBrandingDefaults_IncludeCurrent(t *testing.T) {
	for _, theme := range SystemBrandingThemeDefaults() {
		hash, ok := canonicalBrandingHash([]byte(theme.Metadata))
		require.True(t, ok)
		assert.Truef(t, slices.Contains(releasedSystemBrandingDefaults[theme.Name], hash),
			"append %q to releasedSystemBrandingDefaults[%q]", hash, theme.Name)
	}
}

func TestOutdatedSystemBrandingDefault(t *testing.T) {
	// The default as released before UIX-201 (canonical form, keys reordered
	// and re-indented the way jsonb returns them).
	old := []byte(`{"show_logo_label":true,"layout":"centered"}`)
	releasedSystemBrandingDefaults["default"] = append(releasedSystemBrandingDefaults["default"], mustHash(t, old))
	t.Cleanup(func() {
		releasedSystemBrandingDefaults["default"] = releasedSystemBrandingDefaults["default"][:len(releasedSystemBrandingDefaults["default"])-1]
	})

	t.Run("an unedited older default is refreshed", func(t *testing.T) {
		current, ok := OutdatedSystemBrandingDefault("default", []byte(`{ "layout": "centered", "show_logo_label": true }`))
		require.True(t, ok)
		assert.Equal(t, defaultMetadata(t, "default"), current)
	})
	t.Run("the current default is left alone", func(t *testing.T) {
		_, ok := OutdatedSystemBrandingDefault("default", []byte(defaultMetadata(t, "default")))
		assert.False(t, ok)
	})
	t.Run("an edited theme is left alone", func(t *testing.T) {
		_, ok := OutdatedSystemBrandingDefault("default", []byte(`{"layout":"split","show_logo_label":true}`))
		assert.False(t, ok)
	})
	t.Run("a released default of another theme does not cross over", func(t *testing.T) {
		_, ok := OutdatedSystemBrandingDefault("dark", old)
		assert.False(t, ok)
	})
	t.Run("a custom theme name is never refreshed", func(t *testing.T) {
		_, ok := OutdatedSystemBrandingDefault("acme", old)
		assert.False(t, ok)
	})
	t.Run("invalid JSON is left alone", func(t *testing.T) {
		_, ok := OutdatedSystemBrandingDefault("default", []byte(`{`))
		assert.False(t, ok)
	})
}

func mustHash(t *testing.T, b []byte) string {
	t.Helper()
	h, ok := canonicalBrandingHash(b)
	require.True(t, ok)
	return h
}

// consoleDefaultsFile is the console editor's copy of the system themes: its
// "reset to default" values (themeTokens.ts DEFAULT_TOKENS) are read from it.
// Regenerate with UPDATE_BRANDING_DEFAULTS=1 go test ./internal/branding.
const consoleDefaultsFile = "../../web/console/src/pages/branding/templates/systemThemeDefaults.json"

func TestSystemBrandingDefaults_ConsoleCopyIsCurrent(t *testing.T) {
	themes := map[string]json.RawMessage{}
	for _, theme := range SystemBrandingThemeDefaults() {
		themes[theme.Name] = json.RawMessage(theme.Metadata)
	}
	want, err := json.MarshalIndent(themes, "", "  ")
	require.NoError(t, err)
	want = append(want, '\n')

	path := filepath.FromSlash(consoleDefaultsFile)
	if os.Getenv("UPDATE_BRANDING_DEFAULTS") == "1" {
		require.NoError(t, os.WriteFile(path, want, 0o644))
	}
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), "run UPDATE_BRANDING_DEFAULTS=1 go test ./internal/branding")
}
