package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	appserver "github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestStartBackgroundWorkers_StartsSecurityRunners(t *testing.T) {
	origRetention := startRetentionRunner
	origKeySync := startSigningKeySync
	origSecretRefresh := startSecretRefreshRunner
	origGRPC := startGRPCServer
	origSecretRefreshPeriod := config.SecretRefreshPeriodSeconds
	t.Cleanup(func() {
		startRetentionRunner = origRetention
		startSigningKeySync = origKeySync
		startSecretRefreshRunner = origSecretRefresh
		startGRPCServer = origGRPC
		config.SecretRefreshPeriodSeconds = origSecretRefreshPeriod
	})

	config.SecretRefreshPeriodSeconds = 7

	type workerCall struct {
		name   string
		period time.Duration
	}
	calls := make(chan workerCall, 4)
	var grpcWg sync.WaitGroup
	grpcWg.Add(1)

	startRetentionRunner = func(context.Context, authevent.RetentionDeleter, *gorm.DB, time.Duration, time.Duration) {
		calls <- workerCall{name: "retention"}
	}
	startSigningKeySync = func(_ context.Context, _ *gorm.DB, period time.Duration) {
		calls <- workerCall{name: "key_sync", period: period}
	}
	startSecretRefreshRunner = func(_ context.Context, period time.Duration) {
		calls <- workerCall{name: "secret_refresh", period: period}
	}
	startGRPCServer = func(context.Context, *appserver.Application) error {
		calls <- workerCall{name: "grpc"}
		grpcWg.Done()
		return nil
	}

	startBackgroundWorkers(
		context.Background(),
		&app.App{AuthEventService: authevent.NoopService()},
		&appserver.Application{},
	)

	seen := map[string]time.Duration{}
	for range 4 {
		select {
		case call := <-calls:
			seen[call.name] = call.period
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for background worker startup")
		}
	}

	grpcWg.Wait()
	require.Contains(t, seen, "retention")
	require.Contains(t, seen, "grpc")
	assert.Equal(t, oauth.SigningKeySyncInterval, seen["key_sync"])
	assert.Equal(t, 7*time.Second, seen["secret_refresh"])
}

func TestStartBackgroundWorkers_UsesDefaultSecurityRunnerPeriods(t *testing.T) {
	origRetention := startRetentionRunner
	origKeySync := startSigningKeySync
	origSecretRefresh := startSecretRefreshRunner
	origGRPC := startGRPCServer
	origSecretRefreshPeriod := config.SecretRefreshPeriodSeconds
	t.Cleanup(func() {
		startRetentionRunner = origRetention
		startSigningKeySync = origKeySync
		startSecretRefreshRunner = origSecretRefresh
		startGRPCServer = origGRPC
		config.SecretRefreshPeriodSeconds = origSecretRefreshPeriod
	})

	config.SecretRefreshPeriodSeconds = -1

	var grpcWg sync.WaitGroup
	grpcWg.Add(1)
	secretRefreshPeriods := make(chan time.Duration, 1)

	startRetentionRunner = func(context.Context, authevent.RetentionDeleter, *gorm.DB, time.Duration, time.Duration) {}
	startSigningKeySync = func(context.Context, *gorm.DB, time.Duration) {}
	startSecretRefreshRunner = func(_ context.Context, period time.Duration) {
		secretRefreshPeriods <- period
	}
	startGRPCServer = func(context.Context, *appserver.Application) error {
		grpcWg.Done()
		return nil
	}

	startBackgroundWorkers(
		context.Background(),
		&app.App{AuthEventService: authevent.NoopService()},
		&appserver.Application{},
	)

	select {
	case period := <-secretRefreshPeriods:
		assert.Equal(t, 5*time.Minute, period)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for secret refresh runner")
	}

	grpcWg.Wait()
}
