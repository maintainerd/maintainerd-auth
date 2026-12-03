package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	appserver "github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

var (
	startRetentionRunner       = authevent.StartRetentionRunner
	startTenantRetentionRunner = tenant.StartRetentionRunner
	startHistoryRetention      = auditlog.StartHistoryRetentionRunner
	startSigningKeySync        = oauth.StartSigningKeySync
	startSecretRefreshRunner   = runner.StartSecretRefreshRunner
	startCleanupRunner         = oauth.StartCleanupRunner
	startDataErasureWorker     = user.StartDataErasureWorker
	startGRPCServer            = appserver.StartGRPCServer
)

// startBackgroundWorkers launches non-REST runtimes that should stop when the
// bootstrap context is cancelled during shutdown.
// The returned func waits for the gRPC server to finish draining after ctx is
// cancelled.
func startBackgroundWorkers(ctx context.Context, application *app.App, serverApplication *appserver.Application) (wait func()) {
	// Retention runs periodically and exits when ctx is cancelled.
	go startRetentionRunner(ctx, application.AuthEventService, application.DB, authevent.DefaultRetentionPeriod, authevent.DefaultRetentionInterval)
	go startTenantRetentionRunner(ctx, application.DB, tenant.DefaultTenantRetentionPeriod, tenant.DefaultTenantRetentionInterval)
	// Audit/history tables age out by each tenant's audit retention (DAT-010).
	go startHistoryRetention(ctx, application.DB, auditlog.DefaultHistoryRetentionInterval)

	// Ephemeral-row cleanup runs at 5-minute intervals to prevent unbounded
	// growth of short-lived tables (OAuth codes, tokens, challenges, OTPs, etc.).
	go startCleanupRunner(ctx, application.DB, 5*time.Minute)

	// GDPR Article 17 erasure worker: anonymizes users whose erasure request is
	// due and not under legal hold. Distinct from the DELETE-expired cleanup jobs
	// because erasure is a multi-table anonymization.
	go startDataErasureWorker(ctx, application.DataErasureService, 15*time.Minute)

	// Partition manager pre-creates next month's auth_events partition daily.
	authevent.StartPartitionManager(ctx, application.DB, 24*time.Hour)

	// Every replica reloads the shared signing-key set, so a key rotated, retired
	// or marked compromised on one replica takes effect on all of them. Rotation
	// itself is manual (POST /oauth/signing-keys/rotate); nothing rotates on a timer.
	go startSigningKeySync(ctx, application.DB, oauth.SigningKeySyncInterval)

	secretRefreshPeriod := time.Duration(config.SecretRefreshPeriodSeconds) * time.Second
	if secretRefreshPeriod <= 0 {
		secretRefreshPeriod = 5 * time.Minute
	}
	go startSecretRefreshRunner(ctx, secretRefreshPeriod)

	// gRPC is best-effort alongside REST: failures are logged here while REST
	// keeps owning process lifetime and graceful shutdown.
	var grpcDone sync.WaitGroup
	grpcDone.Add(1)
	go func() {
		defer grpcDone.Done()
		if err := startGRPCServer(ctx, serverApplication); err != nil {
			slog.Error("gRPC server error", "error", err)
		}
	}()
	return grpcDone.Wait
}
