package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
)

// subcommands run instead of the server and exit: `auth healthcheck` for the
// container probe, `auth migrate` to apply migrations once before a rollout
// when replicas run with MIGRATE_ON_BOOT=false (PLT-037), `auth reencrypt` to
// move stored secrets to a new APP_ENCRYPTION_KEY (PLT-074).
var subcommands = map[string]func() error{
	"healthcheck": func() error { return wrapErr("healthcheck", runHealthcheck(healthcheckURLs)) },
	"migrate":     func() error { return wrapErr("migrate", runMigrate(context.Background())) },
	"reencrypt":   func() error { return wrapErr("reencrypt", runReencrypt(context.Background())) },
}

// main is intentionally tiny: all startup work lives in run so the executable
// boundary only handles process concerns like logging the final error and exit.
func main() {
	if len(os.Args) > 1 {
		if cmd, ok := subcommands[os.Args[1]]; ok {
			if err := cmd(); err != nil {
				slog.Error("subcommand failed", "error", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(context.Background()); err != nil {
		slog.Error("Server startup failed", "error", err)
		os.Exit(1)
	}
}

// wrapErr names the subcommand that failed, so its log line says which.
func wrapErr(name string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
