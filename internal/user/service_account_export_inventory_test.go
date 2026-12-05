package user

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// accountExportExclusions are the tables holding a user reference that the
// self-service export deliberately leaves out, each with the reason.
var accountExportExclusions = map[string]string{
	"data_erasure_requests":     "the erasure ledger; the account's pending deletion is on the user (deletion_scheduled_for)",
	"integration_event_outbox":  "transient delivery queue, drained within seconds",
	"invites":                   "the invitee's data, not the inviting user's",
	"management_audit_log":      "administrator audit trail of actions BY the user as an admin",
	"oauth_authorization_codes": "single-use protocol state, minutes long",
	"oauth_broker_sessions":     "single-use protocol state, minutes long",
	"oauth_ciba_requests":       "single-use protocol state, minutes long",
	"oauth_consent_challenges":  "single-use protocol state; granted consents are exported",
	"oauth_device_codes":        "single-use protocol state, minutes long",
	"oauth_refresh_tokens":      "credentials; the sessions they belong to are exported",
	"oauth_token_exchanges":     "client-side security audit of token exchanges",
	"oauth_token_revocations":   "denylist of revoked token ids",
	"policy_version_history":    "administrator audit of policy changes",
	"tenant_members":            "membership; the roles it grants are exported",
	"user_lockouts":             "security state, cleared on unlock",
	"user_mfa_backup_codes":     "secrets",
	"user_otps":                 "secrets, minutes long",
	"user_password_history":     "secrets",
	"user_roles":                "exported as the roles list",
	"user_tokens":               "secrets",
	"webauthn_challenges":       "single-use ceremony state",
}

// IDP-021: a new table that references a user must be added to the export
// (accountExportSources) or to accountExportExclusions with a reason, so the
// GDPR export cannot silently fall behind the schema.
func TestAccountExport_InventoryCoversEveryUserTable(t *testing.T) {
	exported := map[string]bool{"users": true, "user_settings": true}
	for _, src := range accountExportSources {
		exported[src.table] = true
	}

	files, err := filepath.Glob(filepath.Join("..", "platform", "database", "migration", "*.go"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	table := regexp.MustCompile(`(?s)CREATE TABLE IF NOT EXISTS (\w+) \((.*?)\n\);`)
	userColumn := regexp.MustCompile(`(?m)^\s*\w*user_id\s+BIGINT`)

	seen := 0
	for _, f := range files {
		body, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range table.FindAllSubmatch(body, -1) {
			name := string(m[1])
			if !userColumn.Match(m[2]) {
				continue
			}
			seen++
			if exported[name] {
				continue
			}
			_, excluded := accountExportExclusions[name]
			assert.True(t, excluded, "table %s references a user: export it (accountExportSources) or exclude it with a reason", name)
		}
	}
	assert.Greater(t, seen, 20, "the migration scan found the user tables")
}
