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
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	appserver "github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

var (
	startRetentionRunner       = authevent.StartRetentionRunner
	startTenantRetentionRunner = tenant.StartRetentionRunner
	startHistoryRetention      = auditlog.StartHistoryRetentionRunner
	startPartitionManager      = authevent.StartPartitionManager
	startSigningKeySync        = oauth.StartSigningKeySync
	startSigningKeyRotation    = oauth.StartSigningKeyRotation
	startSecretRefreshRunner   = runner.StartSecretRefreshRunner
	startCleanupRunner         = oauth.StartCleanupRunner
	startDataErasureWorker     = user.StartDataErasureWorker
	startGRPCServer            = appserver.StartGRPCServer
)

// Advisory-lock keys of the singleton jobs (PLT-035), one per job and distinct
// from oauth's cleanup key ("maintcln"), so a job never waits on another.
const (
	retentionLockKey       int64 = 0x6d61696e74726574 // "maintret"
	tenantRetentionLockKey int64 = 0x6d61696e7474656e // "maintten"
	historyLockKey         int64 = 0x6d61696e74686973 // "mainthis"
	partitionLockKey       int64 = 0x6d61696e74707274 // "maintprt"
)

// workerDrainTimeout bounds how long shutdown waits for the workers to return,
// so one stuck in a slow query cannot keep the process from closing its stores.
var workerDrainTimeout = 30 * time.Second

// startBackgroundWorkers is the one place background workers start (ARC-014).
// Every worker blocks until ctx is cancelled and runs in its own goroutine; the
// returned wait blocks until all of them have returned (or workerDrainTimeout).
func startBackgroundWorkers(ctx context.Context, application *app.App) (wait func()) {
	var wg sync.WaitGroup
	run := func(worker func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			worker()
		}()
	}

	// Read the start hooks here, not inside the goroutines: a worker that has not
	// started yet must not race whoever swaps a hook back (tests do), since wait
	// may give up on a stuck worker without a happens-before edge.
	retention, tenantRetention, history, cleanup, erasure, partitions, keySync, secretRefresh, keyRotation :=
		startRetentionRunner, startTenantRetentionRunner, startHistoryRetention, startCleanupRunner,
		startDataErasureWorker, startPartitionManager, startSigningKeySync, startSecretRefreshRunner, startSigningKeyRotation

	// Event outbox relay, webhook retrier, event retention and the write-gate
	// cache refresh, built idle by app.NewApp.
	for _, worker := range application.BackgroundWorkers() {
		run(func() { worker(ctx) })
	}

	// Retention runs periodically and exits when ctx is cancelled.
	run(func() {
		retention(ctx, database.NewJobLock(application.DB, retentionLockKey), application.AuthEventService, application.AuthEventPartitions, authevent.DefaultRetentionPeriod, authevent.DefaultRetentionInterval)
	})
	run(func() {
		tenantRetention(ctx, database.NewJobLock(application.DB, tenantRetentionLockKey), application.TenantRetention, tenant.DefaultTenantRetentionPeriod, tenant.DefaultTenantRetentionInterval)
	})
	// Audit/history tables age out by each tenant's audit retention (DAT-010).
	run(func() {
		history(ctx, database.NewJobLock(application.DB, historyLockKey), application.DB, auditlog.DefaultHistoryRetentionInterval)
	})

	// Ephemeral-row cleanup runs at 5-minute intervals to prevent unbounded
	// growth of short-lived tables (OAuth codes, tokens, challenges, OTPs,
	// broker sessions, etc.).
	run(func() { cleanup(ctx, application.CleanupLock, 5*time.Minute, application.ExpiredRowPurges) })

	// GDPR Article 17 erasure worker: anonymizes users whose erasure request is
	// due and not under legal hold. Distinct from the DELETE-expired cleanup jobs
	// because erasure is a multi-table anonymization.
	run(func() { erasure(ctx, application.DataErasureService, 15*time.Minute) })

	// auth_events has no DEFAULT partition, so the current month is ensured
	// before anything serves; the manager then pre-creates the next months daily.
	if err := application.AuthEventPartitions.EnsurePartitions(ctx); err != nil {
		slog.WarnContext(ctx, "partition manager: initial ensure failed", "error", err)
	}
	run(func() {
		partitions(ctx, database.NewJobLock(application.DB, partitionLockKey), application.AuthEventPartitions, 24*time.Hour)
	})

	// Every replica reloads the shared signing-key set, so a key rotated, retired
	// or marked compromised on one replica takes effect on all of them.
	run(func() { keySync(ctx, application.KeyRotationService, oauth.SigningKeySyncInterval) })

	// Scheduled rotation (PLT-039) returns at once unless
	// SIGNING_KEY_ROTATION_DAYS is set; every replica runs it, and the rotation
	// lock lets one act. Manual rotation (POST /oauth/signing-keys/rotate)
	// works either way.
	rotationPeriod := time.Duration(config.SigningKeyRotationDays) * 24 * time.Hour
	run(func() {
		keyRotation(ctx, application.KeyRotationService, rotationPeriod, oauth.SigningKeyRotationCheckInterval)
	})

	secretRefreshPeriod := time.Duration(config.SecretRefreshPeriodSeconds) * time.Second
	if secretRefreshPeriod <= 0 {
		secretRefreshPeriod = 5 * time.Minute
	}
	run(func() { secretRefresh(ctx, secretRefreshPeriod) })

	return func() {
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(workerDrainTimeout):
			slog.WarnContext(ctx, "background workers did not stop in time; shutting down without them")
		}
	}
}

// startGRPC runs the gRPC server until ctx is cancelled. gRPC is best-effort
// alongside REST: failures are logged here while REST keeps owning process
// lifetime. The returned wait blocks until the server has drained.
func startGRPC(ctx context.Context, serverApplication *appserver.Application) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := startGRPCServer(ctx, serverApplication); err != nil {
			slog.ErrorContext(ctx, "gRPC server error", "error", err)
		}
	}()
	return func() { <-done }
}
