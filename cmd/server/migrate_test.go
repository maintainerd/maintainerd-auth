package main

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// stubSchema replaces the config, database and runner hooks and records which
// runner entry point was called.
func stubSchema(t *testing.T, configErr, dbErr, runErr error) *[]string {
	t.Helper()
	origLoad, origOpen, origRun, origCheck := loadConfig, openDB, runMigrations, checkMigrations
	origValidate := config.MigrationsValidate
	t.Cleanup(func() {
		loadConfig, openDB, runMigrations, checkMigrations = origLoad, origOpen, origRun, origCheck
		config.MigrationsValidate = origValidate
	})
	config.MigrationsValidate = config.MigrationsValidateStrict

	var calls []string
	loadConfig = func() error { return configErr }
	openDB = func(context.Context) (*gorm.DB, error) {
		if dbErr != nil {
			return nil, dbErr
		}
		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		mock.ExpectClose()
		db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, err)
		return db, nil
	}
	runMigrations = func(_ *gorm.DB, validate string) error {
		calls = append(calls, "run:"+validate)
		return runErr
	}
	checkMigrations = func(_ context.Context, _ *gorm.DB, validate string) error {
		calls = append(calls, "check:"+validate)
		return runErr
	}
	return &calls
}

// PLT-037: `auth migrate` applies migrations once and reports every failure.
func TestRunMigrate(t *testing.T) {
	t.Run("applies migrations", func(t *testing.T) {
		calls := stubSchema(t, nil, nil, nil)
		require.NoError(t, runMigrate(context.Background()))
		assert.Equal(t, []string{"run:strict"}, *calls)
	})
	t.Run("configuration error", func(t *testing.T) {
		calls := stubSchema(t, errors.New("JWT_PRIVATE_KEY is not set"), nil, nil)
		err := runMigrate(context.Background())
		require.ErrorContains(t, err, "load configuration")
		assert.Empty(t, *calls)
	})
	t.Run("database error", func(t *testing.T) {
		calls := stubSchema(t, nil, errors.New("connection refused"), nil)
		err := runMigrate(context.Background())
		require.ErrorContains(t, err, "initialize database")
		assert.Empty(t, *calls)
	})
	t.Run("migration error", func(t *testing.T) {
		stubSchema(t, nil, nil, errors.New("002 failed"))
		err := runMigrate(context.Background())
		require.ErrorContains(t, err, "run database migrations: 002 failed")
	})
}

// PLT-037: MIGRATE_ON_BOOT=true (the default) migrates at boot; false only
// checks the schema, so replicas never take the migration lock.
func TestPrepareSchema(t *testing.T) {
	t.Run("migrate on boot", func(t *testing.T) {
		calls := stubSchema(t, nil, nil, nil)
		require.NoError(t, prepareSchema(context.Background(), nil, true))
		assert.Equal(t, []string{"run:strict"}, *calls)
	})
	t.Run("skip migrating, schema current", func(t *testing.T) {
		calls := stubSchema(t, nil, nil, nil)
		require.NoError(t, prepareSchema(context.Background(), nil, false))
		assert.Equal(t, []string{"check:strict"}, *calls)
	})
	t.Run("skip migrating, schema behind", func(t *testing.T) {
		stubSchema(t, nil, nil, errors.New("migration 082 is not applied"))
		err := prepareSchema(context.Background(), nil, false)
		require.ErrorContains(t, err, "check database migrations: migration 082 is not applied")
	})
}

func TestWrapErr(t *testing.T) {
	require.NoError(t, wrapErr("migrate", nil))
	require.EqualError(t, wrapErr("migrate", errors.New("boom")), "migrate: boom")
}

// Every subcommand is registered; anything else starts the server.
func TestSubcommands(t *testing.T) {
	assert.Contains(t, subcommands, "healthcheck")
	assert.Contains(t, subcommands, "migrate")
	assert.Contains(t, subcommands, "reencrypt")
	assert.Len(t, subcommands, 3)
}

// PLT-074: `auth reencrypt` runs every part, and fails when a value could not
// be read, so nobody drops the old key too early.
func TestRunReencrypt(t *testing.T) {
	orig := reencryptors
	t.Cleanup(func() { reencryptors = orig })
	part := func(sealed, failed int, err error) func(context.Context, *gorm.DB) (int, int, error) {
		return func(context.Context, *gorm.DB) (int, int, error) { return sealed, failed, err }
	}
	parts := func(p ...func(context.Context, *gorm.DB) (int, int, error)) {
		reencryptors = append(orig[:0:0], p...)
	}

	stubSchema(t, nil, nil, nil)
	parts(part(3, 0, nil), part(1, 0, nil))
	require.NoError(t, runReencrypt(context.Background()))

	parts(part(3, 2, nil), part(1, 0, nil))
	assert.ErrorContains(t, runReencrypt(context.Background()), "2 values cannot be read")

	parts(part(3, 0, errors.New("connection lost")), part(1, 0, nil))
	assert.ErrorContains(t, runReencrypt(context.Background()), "after 3 values: connection lost")

	stubSchema(t, errors.New("no key"), nil, nil)
	assert.ErrorContains(t, runReencrypt(context.Background()), "load configuration")
}
