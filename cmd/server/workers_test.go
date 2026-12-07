package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	appserver "github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// testApp is an App with no database: the stores in it are no-ops.
func testApp() *app.App {
	return &app.App{AuthEventService: authevent.NoopService(), AuthEventPartitions: authevent.NewPartitionStore(nil)}
}

// stubWorkers replaces every worker starter with one that blocks until ctx is
// cancelled, and restores them after the test.
func stubWorkers(t *testing.T) {
	t.Helper()
	origRetention := startRetentionRunner
	origTenantRetention := startTenantRetentionRunner
	origHistory := startHistoryRetention
	origPartition := startPartitionManager
	origKeySync := startSigningKeySync
	origKeyRotation := startSigningKeyRotation
	origKeyRotationDays := config.SigningKeyRotationDays
	origSecretRefresh := startSecretRefreshRunner
	origCleanup := startCleanupRunner
	origErasure := startDataErasureWorker
	origGRPC := startGRPCServer
	origSecretRefreshPeriod := config.SecretRefreshPeriodSeconds
	t.Cleanup(func() {
		startRetentionRunner = origRetention
		startTenantRetentionRunner = origTenantRetention
		startHistoryRetention = origHistory
		startPartitionManager = origPartition
		startSigningKeySync = origKeySync
		startSigningKeyRotation = origKeyRotation
		config.SigningKeyRotationDays = origKeyRotationDays
		startSecretRefreshRunner = origSecretRefresh
		startCleanupRunner = origCleanup
		startDataErasureWorker = origErasure
		startGRPCServer = origGRPC
		config.SecretRefreshPeriodSeconds = origSecretRefreshPeriod
	})

	startRetentionRunner = func(ctx context.Context, _ database.JobLock, _ authevent.RetentionDeleter, _ authevent.PartitionDropper, _, _ time.Duration) {
		<-ctx.Done()
	}
	startTenantRetentionRunner = func(ctx context.Context, _ database.JobLock, _ tenant.RetentionPurger, _, _ time.Duration) {
		<-ctx.Done()
	}
	startHistoryRetention = func(ctx context.Context, _ database.JobLock, _ *gorm.DB, _ time.Duration) { <-ctx.Done() }
	startPartitionManager = func(ctx context.Context, _ database.JobLock, _ authevent.PartitionEnsurer, _ time.Duration) {
		<-ctx.Done()
	}
	startSigningKeySync = func(ctx context.Context, _ oauth.SigningKeySyncer, _ time.Duration) { <-ctx.Done() }
	startSigningKeyRotation = func(ctx context.Context, _ oauth.SigningKeyScheduler, _, _ time.Duration) { <-ctx.Done() }
	startSecretRefreshRunner = func(ctx context.Context, _ time.Duration) { <-ctx.Done() }
	startCleanupRunner = func(ctx context.Context, _ oauth.CleanupLock, _ time.Duration, _ []database.ExpiredRowPurge) {
		<-ctx.Done()
	}
	startDataErasureWorker = func(ctx context.Context, _ user.DataErasureService, _ time.Duration) { <-ctx.Done() }
}

// Security runners start with the configured periods.
func TestStartBackgroundWorkers_StartsSecurityRunners(t *testing.T) {
	stubWorkers(t)
	config.SecretRefreshPeriodSeconds = 7

	type workerCall struct {
		name   string
		period time.Duration
	}
	calls := make(chan workerCall, 3)
	startRetentionRunner = func(ctx context.Context, _ database.JobLock, _ authevent.RetentionDeleter, _ authevent.PartitionDropper, _, _ time.Duration) {
		calls <- workerCall{name: "retention"}
		<-ctx.Done()
	}
	startSigningKeySync = func(ctx context.Context, _ oauth.SigningKeySyncer, period time.Duration) {
		calls <- workerCall{name: "key_sync", period: period}
		<-ctx.Done()
	}
	startSecretRefreshRunner = func(ctx context.Context, period time.Duration) {
		calls <- workerCall{name: "secret_refresh", period: period}
		<-ctx.Done()
	}

	ctx, cancel := context.WithCancel(context.Background())
	wait := startBackgroundWorkers(ctx, testApp())

	seen := map[string]time.Duration{}
	for range 3 {
		select {
		case call := <-calls:
			seen[call.name] = call.period
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for background worker startup")
		}
	}
	cancel()
	wait()

	require.Contains(t, seen, "retention")
	assert.Equal(t, oauth.SigningKeySyncInterval, seen["key_sync"])
	assert.Equal(t, 7*time.Second, seen["secret_refresh"])
}

// PLT-039: the scheduled-rotation worker gets SIGNING_KEY_ROTATION_DAYS as a
// period; zero (the default) is how it knows to stay off.
func TestStartBackgroundWorkers_ScheduledKeyRotation(t *testing.T) {
	for _, days := range []int{0, 30} {
		stubWorkers(t)
		config.SigningKeyRotationDays = days
		periods := make(chan [2]time.Duration, 1)
		startSigningKeyRotation = func(ctx context.Context, _ oauth.SigningKeyScheduler, period, interval time.Duration) {
			periods <- [2]time.Duration{period, interval}
			<-ctx.Done()
		}

		ctx, cancel := context.WithCancel(context.Background())
		wait := startBackgroundWorkers(ctx, testApp())
		cancel()
		wait()

		assert.Equal(t, [2]time.Duration{time.Duration(days) * 24 * time.Hour, oauth.SigningKeyRotationCheckInterval}, <-periods)
	}
}

// A non-positive secret refresh period falls back to five minutes.
func TestStartBackgroundWorkers_UsesDefaultSecurityRunnerPeriods(t *testing.T) {
	stubWorkers(t)
	config.SecretRefreshPeriodSeconds = -1

	secretRefreshPeriods := make(chan time.Duration, 1)
	startSecretRefreshRunner = func(ctx context.Context, period time.Duration) {
		secretRefreshPeriods <- period
		<-ctx.Done()
	}

	ctx, cancel := context.WithCancel(context.Background())
	wait := startBackgroundWorkers(ctx, testApp())

	select {
	case period := <-secretRefreshPeriods:
		assert.Equal(t, 5*time.Minute, period)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for secret refresh runner")
	}
	cancel()
	wait()
}

// ARC-014 / PLT-021: shutdown waits for every worker, not only gRPC. Each
// stub finishes some work after ctx is cancelled; wait must not return first.
func TestStartBackgroundWorkers_WaitBlocksUntilEveryWorkerReturns(t *testing.T) {
	stubWorkers(t)

	var stopped atomic.Int32
	slowStop := func(ctx context.Context) {
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		stopped.Add(1)
	}
	startRetentionRunner = func(ctx context.Context, _ database.JobLock, _ authevent.RetentionDeleter, _ authevent.PartitionDropper, _, _ time.Duration) {
		slowStop(ctx)
	}
	startTenantRetentionRunner = func(ctx context.Context, _ database.JobLock, _ tenant.RetentionPurger, _, _ time.Duration) {
		slowStop(ctx)
	}
	startHistoryRetention = func(ctx context.Context, _ database.JobLock, _ *gorm.DB, _ time.Duration) { slowStop(ctx) }
	startPartitionManager = func(ctx context.Context, _ database.JobLock, _ authevent.PartitionEnsurer, _ time.Duration) {
		slowStop(ctx)
	}
	startSigningKeySync = func(ctx context.Context, _ oauth.SigningKeySyncer, _ time.Duration) { slowStop(ctx) }
	startSigningKeyRotation = func(ctx context.Context, _ oauth.SigningKeyScheduler, _, _ time.Duration) { slowStop(ctx) }
	startSecretRefreshRunner = func(ctx context.Context, _ time.Duration) { slowStop(ctx) }
	startCleanupRunner = func(ctx context.Context, _ oauth.CleanupLock, _ time.Duration, _ []database.ExpiredRowPurge) {
		slowStop(ctx)
	}
	startDataErasureWorker = func(ctx context.Context, _ user.DataErasureService, _ time.Duration) { slowStop(ctx) }

	ctx, cancel := context.WithCancel(context.Background())
	wait := startBackgroundWorkers(ctx, testApp())
	cancel()
	wait()

	assert.Equal(t, int32(9), stopped.Load(), "wait returned before every worker stopped")
}

// A worker that ignores cancellation cannot hold shutdown forever.
func TestStartBackgroundWorkers_WaitIsBounded(t *testing.T) {
	stubWorkers(t)
	orig := workerDrainTimeout
	t.Cleanup(func() { workerDrainTimeout = orig })
	workerDrainTimeout = 20 * time.Millisecond

	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	startCleanupRunner = func(context.Context, oauth.CleanupLock, time.Duration, []database.ExpiredRowPurge) { <-stuck }

	ctx, cancel := context.WithCancel(context.Background())
	wait := startBackgroundWorkers(ctx, testApp())
	cancel()

	done := make(chan struct{})
	go func() { wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("wait did not give up on a stuck worker")
	}
}

// Shutdown waits for the gRPC server to finish draining.
func TestStartGRPC_WaitBlocksUntilServerReturns(t *testing.T) {
	stubWorkers(t)
	var returned atomic.Bool
	startGRPCServer = func(ctx context.Context, _ *appserver.Application) error {
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		returned.Store(true)
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	wait := startGRPC(ctx, &appserver.Application{})
	cancel()
	wait()

	assert.True(t, returned.Load())
}
