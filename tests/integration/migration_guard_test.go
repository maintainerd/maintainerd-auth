//go:build integration

package integration_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database/migration"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
)

// migratedGuardDB is a fresh database migrated by the current registry.
func migratedGuardDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := emptyDatabase(t, "migration_guard_")
	require.NoError(t, runner.RunMigrations(db, config.MigrationsValidateStrict))
	return db
}

// The checksum guard against real Postgres: a fresh database records every
// checksum, and each way a database can disagree with the code stops strict
// before anything is applied.
func TestMigrationGuard_FreshDatabaseRecordsEveryChecksum(t *testing.T) {
	db := migratedGuardDB(t)

	var total, missing int64
	require.NoError(t, db.Raw("SELECT COUNT(*), COUNT(*) FILTER (WHERE checksum IS NULL) FROM schema_migrations").
		Row().Scan(&total, &missing))
	assert.Positive(t, total)
	assert.Zero(t, missing, "every applied migration records its checksum")

	var stored string
	require.NoError(t, db.Raw("SELECT checksum FROM schema_migrations WHERE version = '001_create_tenants_table'").
		Scan(&stored).Error)
	assert.Equal(t, migration.CreateTenantTable.Checksum(), stored)

	// A second boot validates every stored checksum against the code.
	require.NoError(t, runner.RunMigrations(db, config.MigrationsValidateStrict))
}

func TestMigrationGuard_TamperedChecksumIsRefused(t *testing.T) {
	db := migratedGuardDB(t)
	require.NoError(t, db.Exec("UPDATE schema_migrations SET checksum = repeat('0', 64) WHERE version = '029_create_users_table'").Error)

	err := runner.RunMigrations(db, config.MigrationsValidateStrict)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration 029_create_users_table was applied with different SQL")
	assert.Contains(t, err.Error(), "new forward migration")
}

// A v0.1.0 database has a schema_migrations with no checksum column: the
// bootstrap adds it, every row reads NULL, and boot stops with the upgrade note.
func TestMigrationGuard_V010DatabaseIsRefused(t *testing.T) {
	db := migratedGuardDB(t)
	require.NoError(t, db.Exec("ALTER TABLE schema_migrations DROP COLUMN checksum").Error)

	err := runner.RunMigrations(db, config.MigrationsValidateStrict)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "v0.2.0 requires a fresh database")
	assert.Contains(t, err.Error(), "operator-runbook.md")
	// One message for the whole table, not one per row.
	assert.Equal(t, 1, strings.Count(err.Error(), "no checksum"))

	var hasColumn bool
	require.NoError(t, db.Raw("SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'schema_migrations' AND column_name = 'checksum')").
		Scan(&hasColumn).Error)
	assert.True(t, hasColumn, "the bootstrap re-adds the checksum column")
}

func TestMigrationGuard_UnknownVersionIsRefused(t *testing.T) {
	db := migratedGuardDB(t)
	require.NoError(t, db.Exec("INSERT INTO schema_migrations (version, checksum) VALUES ('999_create_from_the_future_table', repeat('0', 64))").Error)

	err := runner.RunMigrations(db, config.MigrationsValidateStrict)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration 999_create_from_the_future_table is recorded as applied but this build does not know it")
}

func TestMigrationGuard_WarnContinues(t *testing.T) {
	db := migratedGuardDB(t)
	require.NoError(t, db.Exec("UPDATE schema_migrations SET checksum = repeat('0', 64) WHERE version = '029_create_users_table'").Error)
	require.NoError(t, db.Exec("INSERT INTO schema_migrations (version, checksum) VALUES ('999_create_from_the_future_table', NULL)").Error)

	require.NoError(t, runner.RunMigrations(db, config.MigrationsValidateWarn))

	// warn starts; it does not touch what is recorded.
	var stored string
	require.NoError(t, db.Raw("SELECT checksum FROM schema_migrations WHERE version = '029_create_users_table'").Scan(&stored).Error)
	assert.Equal(t, strings.Repeat("0", 64), stored)
}
