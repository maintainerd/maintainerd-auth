package main

import (
	"context"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
)

// Swapped in tests, which have no configuration or database.
var (
	loadConfig      = config.Init
	openDB          = config.InitDB
	runMigrations   = runner.RunMigrations
	checkMigrations = runner.CheckMigrations
)

// runMigrate is `auth migrate`: apply pending migrations once, under the
// migration advisory lock, and exit (PLT-037). It reads the same
// configuration as the server, so a pre-upgrade job reuses the deployment's
// environment and secrets.
func runMigrate(ctx context.Context) error {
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
	if err := prepareSchema(ctx, db, true); err != nil {
		return err
	}
	slog.InfoContext(ctx, "migrate: schema is current")
	return nil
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
