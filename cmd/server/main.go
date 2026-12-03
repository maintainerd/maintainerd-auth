package main

import (
	"context"
	"log/slog"
	"os"
)

// main is intentionally tiny: all startup work lives in run so the executable
// boundary only handles process concerns like logging the final error and exit.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := runHealthcheck(healthcheckURLs); err != nil {
			slog.Error("healthcheck failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(context.Background()); err != nil {
		slog.Error("Server startup failed", "error", err)
		os.Exit(1)
	}
}
