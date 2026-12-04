//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/maintainerd/maintainerd-auth/internal/app"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
)

// freshDatabase creates and migrates an empty database in the harness's
// Postgres container. The shared database is already bootstrapped, and a setup
// race needs an instance nobody has set up yet.
func freshDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	name := "setup_race_" + uuid.NewString()[:8]
	require.NoError(t, env.DB.Exec(`CREATE DATABASE `+name).Error)
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		os.Getenv("DB_HOST"), os.Getenv("DB_PORT"), os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), name)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		_ = env.DB.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`).Error
	})
	require.NoError(t, runner.RunMigrations(db))
	return db
}

// raceN runs fn(i) n times concurrently, released together by a start barrier.
func raceN(n int, fn func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn(i)
		}()
	}
	close(start)
	wg.Wait()
}

// TestSetup_ConcurrentBootstrapHasOneWinner (TST-012 case 11): several setup
// runs reaching a fresh instance at once create exactly one system tenant and
// one bootstrap admin (super-admin, tenant owner), and the system tenant leaves
// `pending` (the setup lock) once.
func TestSetup_ConcurrentBootstrapHasOneWinner(t *testing.T) {
	ctx := context.Background()
	db := freshDatabase(t)
	a, err := app.NewApp(ctx, db, env.Redis)
	require.NoError(t, err)
	// NewApp repoints process-wide resolvers (tenant refs, CORS origins; ARC-003)
	// at this throwaway database. Re-wire them to the shared one before it is
	// dropped, or every later test in the package fails its tenant checks.
	t.Cleanup(func() {
		_, err := app.NewApp(ctx, env.DB, env.Redis)
		require.NoError(t, err)
	})

	const n = 6
	var tenants atomic.Int32
	raceN(n, func(i int) {
		if _, err := a.SetupService.CreateTenant(ctx, setup.CreateTenantRequestDTO{Name: fmt.Sprintf("system%d", i), DisplayName: "System"}); err == nil {
			tenants.Add(1)
		}
	})
	assert.Equal(t, int32(1), tenants.Load(), "exactly one CreateTenant wins")
	var systemTenants int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM tenants WHERE is_system`).Scan(&systemTenants).Error)
	require.Equal(t, int64(1), systemTenants)

	var admins atomic.Int32
	raceN(n, func(i int) {
		_, err := a.SetupService.CreateAdmin(ctx, setup.CreateAdminRequestDTO{
			Username: fmt.Sprintf("racer%d", i), Email: fmt.Sprintf("racer%d@integration.test", i), Password: "Integration-Harness-Pass-9!",
		})
		if err == nil {
			admins.Add(1)
		}
	})
	assert.Equal(t, int32(1), admins.Load(), "exactly one CreateAdmin wins")

	var superAdmins, owners int64
	require.NoError(t, db.Raw(`SELECT count(DISTINCT ur.user_id) FROM user_roles ur JOIN roles r ON r.role_id = ur.role_id
		WHERE r.name = 'super-admin' AND r.is_system`).Scan(&superAdmins).Error)
	require.NoError(t, db.Raw(`SELECT count(*) FROM tenant_members tm JOIN tenants t ON t.tenant_id = tm.tenant_id
		WHERE t.is_system AND tm.role = 'owner'`).Scan(&owners).Error)
	assert.Equal(t, int64(1), superAdmins, "one bootstrap super-admin")
	assert.Equal(t, int64(1), owners, "one owner of the system tenant")

	var completed atomic.Int32
	raceN(n, func(int) {
		if res, err := a.SetupService.CompleteSetup(ctx); err == nil && res.IsSetupComplete {
			completed.Add(1)
		}
	})
	assert.Equal(t, int32(n), completed.Load(), "CompleteSetup is idempotent under concurrency")
	var status string
	require.NoError(t, db.Raw(`SELECT status FROM tenants WHERE is_system`).Scan(&status).Error)
	assert.Equal(t, "active", status)
	_, err = a.SetupService.CreateAdmin(ctx, setup.CreateAdminRequestDTO{Username: "late", Email: "late@integration.test", Password: "Integration-Harness-Pass-9!"})
	assert.Error(t, err, "the lock holds after the race")
}
