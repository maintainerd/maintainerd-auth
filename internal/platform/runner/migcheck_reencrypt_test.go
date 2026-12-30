package runner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
)

// PLT-074: a new encrypted column that `auth reencrypt` does not know would be
// lost when the old key is dropped. The TOTP seed is the one sealed column whose
// name does not say so. Opt-in like TestMigrationsApplyToFreshDatabase.
func TestReencryptSecrets_KnowsEveryEncryptedColumn(t *testing.T) {
	db := freshMigratedDB(t)
	var columns []string
	require.NoError(t, db.Raw(`SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND data_type = 'text' AND (column_name LIKE '%\_encrypted' OR (table_name, column_name) = ('user_mfa_totp_secrets', 'secret'))`).
		Scan(&columns).Error)
	assert.ElementsMatch(t, columns, runner.SealedColumnNames())
}
