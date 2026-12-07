package runner

import (
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database/migration"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMigrations_RegisterLatestMigration(t *testing.T) {
	require.NotEmpty(t, migrations)
	last := migrations[len(migrations)-1]
	assert.NotEmpty(t, last.SQL)
}

// TestMigrations_VersionsAreUniqueAndOrdered guards the registry invariant the
// runner depends on: it records applied versions by string, so a duplicated
// version silently skips the second migration entirely.
func TestMigrations_VersionsAreUniqueAndOrdered(t *testing.T) {
	seen := make(map[string]bool, len(migrations))
	previous := ""
	for _, m := range migrations {
		require.False(t, seen[m.Version], "duplicate migration version %q", m.Version)
		seen[m.Version] = true
		assert.Greater(t, m.Version, previous, "migration %q is out of order", m.Version)
		previous = m.Version
	}
}

const (
	selectApplied = "SELECT version, checksum FROM schema_migrations ORDER BY version"
	insertApplied = "INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)"
)

var fakeSQL = migration.Migration{"CREATE TABLE fake (id INT)"}

// expectLocked queues the lock, the bootstrap (under the lock, PLT-037) and
// the applied-rows read.
func expectLocked(mock sqlmock.Sqlmock, applied *sqlmock.Rows) {
	mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_lock($1)")).
		WithArgs(advisoryLockKey).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(selectApplied)).WillReturnRows(applied)
}

func expectUnlock(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")).
		WithArgs(advisoryLockKey).
		WillReturnRows(unlockedRows())
}

func appliedRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"version", "checksum"})
}

func withMigrations(t *testing.T, m []migrationEntry) {
	t.Helper()
	orig := migrations
	migrations = m
	t.Cleanup(func() { migrations = orig })
}

func TestRunMigrations_AllApplied(t *testing.T) {
	db, mock := newRunnerMockDB(t)
	rows := appliedRows()
	for _, entry := range migrations {
		rows.AddRow(entry.Version, entry.SQL.Checksum())
	}
	expectLocked(mock, rows)
	expectUnlock(mock)

	require.NoError(t, RunMigrations(db, config.MigrationsValidateStrict))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunMigrations_AppliesPendingMigrationAndRecordsChecksum(t *testing.T) {
	withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}})
	db, mock := newRunnerMockDB(t)
	expectLocked(mock, appliedRows())
	mock.ExpectExec(regexp.QuoteMeta(fakeSQL[0])).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(insertApplied)).
		WithArgs("001_fake", fakeSQL.Checksum()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectUnlock(mock)

	require.NoError(t, RunMigrations(db, config.MigrationsValidateStrict))
	require.NoError(t, mock.ExpectationsWereMet())
}

// The guard: problems found in schema_migrations stop strict before anything
// is applied, and warn applies the pending migration regardless.
func TestRunMigrations_Validation(t *testing.T) {
	stale := "0000000000000000000000000000000000000000000000000000000000000000"
	cases := []struct {
		name    string
		rows    func() *sqlmock.Rows
		wantErr []string
	}{
		{
			name:    "drifted checksum",
			rows:    func() *sqlmock.Rows { return appliedRows().AddRow("001_fake", stale) },
			wantErr: []string{"migration 001_fake was applied with different SQL", "reset the database", "new forward migration"},
		},
		{
			name:    "NULL checksum",
			rows:    func() *sqlmock.Rows { return appliedRows().AddRow("001_fake", nil) },
			wantErr: []string{"no checksum", "v0.2.0 requires a fresh database", upgradeNotes},
		},
		{
			name: "unknown version",
			rows: func() *sqlmock.Rows {
				return appliedRows().AddRow("001_fake", fakeSQL.Checksum()).AddRow("999_future", stale)
			},
			wantErr: []string{"migration 999_future is recorded as applied but this build does not know it"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/strict refuses", func(t *testing.T) {
			withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}, {Version: "002_fake", SQL: fakeSQL}})
			db, mock := newRunnerMockDB(t)
			expectLocked(mock, tc.rows())
			expectUnlock(mock)

			err := RunMigrations(db, config.MigrationsValidateStrict)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "refusing to start")
			for _, want := range tc.wantErr {
				assert.Contains(t, err.Error(), want)
			}
			// Nothing was applied: 002_fake's statements were never expected.
			require.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run(tc.name+"/warn continues", func(t *testing.T) {
			withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}, {Version: "002_fake", SQL: fakeSQL}})
			db, mock := newRunnerMockDB(t)
			expectLocked(mock, tc.rows())
			mock.ExpectExec(regexp.QuoteMeta(fakeSQL[0])).WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectExec(regexp.QuoteMeta(insertApplied)).
				WithArgs("002_fake", fakeSQL.Checksum()).
				WillReturnResult(sqlmock.NewResult(0, 1))
			expectUnlock(mock)

			require.NoError(t, RunMigrations(db, config.MigrationsValidateWarn))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestValidateApplied(t *testing.T) {
	registry := []migrationEntry{{Version: "001_a", SQL: fakeSQL}, {Version: "002_b", SQL: migration.Migration{"SELECT 2"}}}
	sum := func(m migration.Migration) *string { s := m.Checksum(); return &s }

	assert.Empty(t, validateApplied(registry, map[string]*string{}), "fresh database")
	assert.Empty(t, validateApplied(registry, map[string]*string{"001_a": sum(fakeSQL)}), "partially applied")

	// Every NULL row of a v0.1.0 database collapses into one message.
	problems := validateApplied(registry, map[string]*string{"001_a": nil, "002_b": nil})
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0].Error(), "2 applied migration(s) have no checksum (first: 001_a)")

	// Swapped SQL is drift on both rows, reported in version order.
	problems = validateApplied(registry, map[string]*string{"001_a": sum(registry[1].SQL), "002_b": sum(fakeSQL)})
	require.Len(t, problems, 2)
	assert.Contains(t, problems[0].Error(), "001_a")
	assert.Contains(t, problems[1].Error(), "002_b")
}

func TestRunMigrations_Errors(t *testing.T) {
	lock := func(mock sqlmock.Sqlmock) {
		mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_lock($1)")).
			WithArgs(advisoryLockKey).
			WillReturnResult(sqlmock.NewResult(0, 0))
	}

	t.Run("bootstrap error", func(t *testing.T) {
		db, mock := newRunnerMockDB(t)
		lock(mock)
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").
			WillReturnError(assert.AnError)
		expectUnlock(mock)
		require.Error(t, RunMigrations(db, config.MigrationsValidateStrict))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("advisory lock error", func(t *testing.T) {
		db, mock := newRunnerMockDB(t)
		mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_lock($1)")).
			WithArgs(advisoryLockKey).
			WillReturnError(assert.AnError)
		require.Error(t, RunMigrations(db, config.MigrationsValidateStrict))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("read applied error", func(t *testing.T) {
		db, mock := newRunnerMockDB(t)
		lock(mock)
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(regexp.QuoteMeta(selectApplied)).WillReturnError(assert.AnError)
		expectUnlock(mock)
		require.Error(t, RunMigrations(db, config.MigrationsValidateStrict))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("migration statement error", func(t *testing.T) {
		withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}})
		db, mock := newRunnerMockDB(t)
		expectLocked(mock, appliedRows())
		mock.ExpectExec(regexp.QuoteMeta(fakeSQL[0])).WillReturnError(assert.AnError)
		expectUnlock(mock)
		err := RunMigrations(db, config.MigrationsValidateStrict)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "001_fake failed")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("record error", func(t *testing.T) {
		withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}})
		db, mock := newRunnerMockDB(t)
		expectLocked(mock, appliedRows())
		mock.ExpectExec(regexp.QuoteMeta(fakeSQL[0])).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(regexp.QuoteMeta(insertApplied)).
			WithArgs("001_fake", fakeSQL.Checksum()).
			WillReturnError(assert.AnError)
		expectUnlock(mock)
		require.Error(t, RunMigrations(db, config.MigrationsValidateStrict))
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func unlockedRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"pg_advisory_unlock"}).AddRow(true)
}

// PLT-019: the session-level lock, every migration statement and the unlock
// run on one pinned connection, and an unlock that did not release the lock
// (another session's, or already lost) is reported instead of ignored.
func TestRunMigrations_PinsOneConnection(t *testing.T) {
	t.Run("migrations run on the lock's connection", func(t *testing.T) {
		withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}})
		db, mock := newRunnerMockDB(t)
		// With a pool of one, the pinned connection is the only one: a
		// validation read or migration statement sent through the pool
		// instead would wait for it forever.
		sqlDB, err := db.DB()
		require.NoError(t, err)
		sqlDB.SetMaxOpenConns(1)
		expectLocked(mock, appliedRows())
		mock.ExpectExec(regexp.QuoteMeta(fakeSQL[0])).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(regexp.QuoteMeta(insertApplied)).WillReturnResult(sqlmock.NewResult(0, 1))
		expectUnlock(mock)

		done := make(chan error, 1)
		go func() { done <- RunMigrations(db, config.MigrationsValidateStrict) }()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("RunMigrations blocked: a statement left the pinned connection")
		}
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("unlock that releases nothing is an error", func(t *testing.T) {
		withMigrations(t, nil)
		db, mock := newRunnerMockDB(t)
		expectLocked(mock, appliedRows())
		mock.ExpectQuery(regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")).WithArgs(advisoryLockKey).
			WillReturnRows(sqlmock.NewRows([]string{"pg_advisory_unlock"}).AddRow(false))

		err := RunMigrations(db, config.MigrationsValidateStrict)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "advisory lock")
	})
}

func newRunnerMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return db, mock
}
