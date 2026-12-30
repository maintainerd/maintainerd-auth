package main

import (
	"context"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
)

// Swapped in tests, which have no configuration or database.
var (
	loadConfig      = config.Init
	openDB          = config.InitDB
	runMigrations   = runner.RunMigrations
	checkMigrations = runner.CheckMigrations
	reencryptors    = []func(context.Context, *gorm.DB) (sealed, failed int, err error){runner.ReencryptSecrets, oauth.ReencryptSigningKeys}
)

// runMigrate is `auth migrate`: apply pending migrations once, under the
// migration advisory lock, and exit (PLT-037).
func runMigrate(ctx context.Context) error {
	return withDatabase(ctx, func(db *gorm.DB) error {
		if err := prepareSchema(ctx, db, true); err != nil {
			return err
		}
		slog.InfoContext(ctx, "migrate: schema is current")
		return nil
	})
}

// runReencrypt is `auth reencrypt`: seal every stored secret under the current
// APP_ENCRYPTION_KEY and exit, so the old key can be dropped (PLT-074). It fails
// when a value could not be read, because dropping the old key is not safe then.
func runReencrypt(ctx context.Context) error {
	return withDatabase(ctx, func(db *gorm.DB) error {
		sealed, failed := 0, 0
		for _, reencrypt := range reencryptors {
			done, bad, err := reencrypt(ctx, db)
			sealed, failed = sealed+done, failed+bad
			if err != nil {
				return fmt.Errorf("after %d values: %w", sealed, err)
			}
		}
		slog.InfoContext(ctx, "reencrypt: done", "sealed", sealed, "failed", failed)
		if failed > 0 {
			return fmt.Errorf("%d values cannot be read with any configured key; add the key they were written with to APP_ENCRYPTION_KEYS_PREVIOUS and run this again", failed)
		}
		return nil
	})
}

// withDatabase runs a subcommand that needs the database. It reads the same
// configuration as the server, so a job reuses the deployment's environment and
// secrets.
func withDatabase(ctx context.Context, do func(*gorm.DB) error) error {
	initBootstrapLogger()
	if err := loadConfig(); err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	initConfiguredLogger()

	db, err := openDB(ctx)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close() //nolint:errcheck // the process exits next
	}
	return do(db)
}

// prepareSchema applies pending migrations, or, when the server starts with
// MIGRATE_ON_BOOT=false, only checks that `auth migrate` already applied
// them, so replicas of a rolling update never queue on the migration lock.
func prepareSchema(ctx context.Context, db *gorm.DB, migrate bool) error {
	if migrate {
		if err := runMigrations(db, config.MigrationsValidate); err != nil {
			return fmt.Errorf("run database migrations: %w", err)
		}
		return nil
	}
	if err := checkMigrations(ctx, db, config.MigrationsValidate); err != nil {
		return fmt.Errorf("check database migrations: %w", err)
	}
	return nil
}
