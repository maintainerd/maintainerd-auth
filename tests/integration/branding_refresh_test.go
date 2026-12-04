//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
)

// UIX-211 against real Postgres (jsonb reorders keys): an unedited system theme
// on an older released default is refreshed to the current default; an edited
// system theme and a tenant-created theme stay byte-identical.
func TestRefreshSystemBranding_KeepsEditsAndCustomThemes(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)
	tenantID := admin.TenantID

	released, err := os.ReadFile("../../internal/setup/seeder/testdata/branding_default_bd7f46d7.json")
	require.NoError(t, err)
	const edited = `{"layout": "split", "colors": {"primary": "#7c3aed"}}`

	metadataOf := func(name string) string {
		var m string
		require.NoError(t, env.DB.Raw(`SELECT metadata::text FROM branding WHERE tenant_id = ? AND name = ? AND deleted_at IS NULL`, tenantID, name).Scan(&m).Error)
		return m
	}
	setMetadata := func(name, metadata string) {
		require.NoError(t, env.DB.Exec(`UPDATE branding SET metadata = ?::jsonb WHERE tenant_id = ? AND name = ? AND is_system`, metadata, tenantID, name).Error)
	}
	originalDefault, originalLight := metadataOf("default"), metadataOf("light")
	t.Cleanup(func() { setMetadata("default", originalDefault); setMetadata("light", originalLight) })

	setMetadata("default", string(released))
	setMetadata("light", edited)
	require.NoError(t, env.DB.Exec(`INSERT INTO branding (branding_uuid, tenant_id, name, is_system, is_active, company_name, metadata)
		VALUES (?, ?, 'acme-custom', false, false, 'Acme', ?::jsonb)`, uuid.New(), tenantID, string(released)).Error)
	t.Cleanup(func() { env.DB.Exec(`DELETE FROM branding WHERE tenant_id = ? AND name = 'acme-custom'`, tenantID) })
	editedBefore, customBefore := metadataOf("light"), metadataOf("acme-custom")

	require.NoError(t, seeder.RefreshSystemBranding(env.DB))

	var got, want any
	require.NoError(t, json.Unmarshal([]byte(metadataOf("default")), &got))
	for _, theme := range branding.SystemBrandingThemeDefaults() {
		if theme.Name == "default" {
			require.NoError(t, json.Unmarshal([]byte(theme.Metadata), &want))
		}
	}
	assert.Equal(t, want, got, "the unedited default takes the current default")
	assert.Equal(t, editedBefore, metadataOf("light"), "an edited system theme is untouched")
	assert.Equal(t, customBefore, metadataOf("acme-custom"), "a tenant-created theme is untouched")

	// Idempotent: a second run changes nothing.
	after := metadataOf("default")
	require.NoError(t, seeder.RefreshSystemBranding(env.DB))
	assert.Equal(t, after, metadataOf("default"))
}
