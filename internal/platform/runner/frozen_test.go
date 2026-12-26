package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMigrations_ReleasedOnesAreFrozen: a released migration has run on
// somebody's database, which refuses to start with a build whose SQL differs.
// Ship a change as a new migration. testdata/frozen_migrations.txt lists what
// each release froze, in order; UPDATE_FROZEN=1 appends the new ones and never
// rewrites a line.
func TestMigrations_ReleasedOnesAreFrozen(t *testing.T) {
	file := filepath.Join("testdata", "frozen_migrations.txt")
	raw, err := os.ReadFile(file) //nolint:gosec // a fixed test path
	if !os.IsNotExist(err) {
		require.NoError(t, err)
	}
	frozen := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(raw) == 0 {
		frozen = nil
	}
	require.GreaterOrEqual(t, len(migrations), len(frozen), "a released migration was deleted")
	for i, line := range frozen {
		require.Equal(t, line, migrations[i].Version+" "+migrations[i].SQL.Checksum(),
			"released migration %d changed, moved or was renamed: revert it and add a new migration", i+1)
	}
	if os.Getenv("UPDATE_FROZEN") == "" {
		require.NotEmpty(t, frozen)
		return
	}
	for _, m := range migrations[len(frozen):] {
		frozen = append(frozen, m.Version+" "+m.SQL.Checksum())
	}
	require.NoError(t, os.WriteFile(file, []byte(strings.Join(frozen, "\n")+"\n"), 0o600))
}
