package runner

import (
	"context"
	"errors"
	"regexp"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// PLT-037: a replica with MIGRATE_ON_BOOT=false reads schema_migrations only;
// it never bootstraps the table, locks or applies anything.
func TestCheckMigrations(t *testing.T) {
	stale := "0000000000000000000000000000000000000000000000000000000000000000"
	cases := []struct {
		name     string
		rows     func() *sqlmock.Rows
		validate string
		wantErr  []string
	}{
		{
			name: "current schema starts",
			rows: func() *sqlmock.Rows {
				return appliedRows().AddRow("001_fake", fakeSQL.Checksum()).AddRow("002_fake", fakeSQL.Checksum())
			},
			validate: config.MigrationsValidateStrict,
		},
		{
			// The previous release on the next release's schema (expand/contract).
			name: "newer schema starts",
			rows: func() *sqlmock.Rows {
				return appliedRows().AddRow("001_fake", fakeSQL.Checksum()).AddRow("002_fake", fakeSQL.Checksum()).AddRow("999_future", stale)
			},
			validate: config.MigrationsValidateStrict,
		},
		{
			name:     "pending migration refuses",
			rows:     func() *sqlmock.Rows { return appliedRows().AddRow("001_fake", fakeSQL.Checksum()) },
			validate: config.MigrationsValidateStrict,
			wantErr:  []string{"refusing to start", "migration 002_fake is not applied", "run `auth migrate`"},
		},
		{
			name: "drifted checksum refuses",
			rows: func() *sqlmock.Rows {
				return appliedRows().AddRow("001_fake", stale).AddRow("002_fake", fakeSQL.Checksum())
			},
			validate: config.MigrationsValidateStrict,
			wantErr:  []string{"migration 001_fake was applied with different SQL"},
		},
		{
			name:     "warn starts despite a pending migration",
			rows:     func() *sqlmock.Rows { return appliedRows().AddRow("001_fake", fakeSQL.Checksum()) },
			validate: config.MigrationsValidateWarn,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withMigrations(t, []migrationEntry{{Version: "001_fake", SQL: fakeSQL}, {Version: "002_fake", SQL: fakeSQL}})
			db, mock := newRunnerMockDB(t)
			mock.ExpectQuery(regexp.QuoteMeta(selectApplied)).WillReturnRows(tc.rows())

			err := CheckMigrations(context.Background(), db, tc.validate)
			if len(tc.wantErr) == 0 {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				for _, want := range tc.wantErr {
					assert.Contains(t, err.Error(), want)
				}
			}
			// Any bootstrap, lock or DDL would be an unexpected statement.
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}

	t.Run("no schema_migrations table names the migrate step", func(t *testing.T) {
		db, mock := newRunnerMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta(selectApplied)).WillReturnError(errors.New(`relation "schema_migrations" does not exist`))

		err := CheckMigrations(context.Background(), db, config.MigrationsValidateStrict)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "has `auth migrate` run against this database?")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
