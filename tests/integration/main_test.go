//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// env is the one real stack (Postgres 17, Redis 7, migrated schema, wired app,
// production routers) every test in this package runs against.
var env *harness.Env

func TestMain(m *testing.M) {
	var err error
	env, err = harness.Boot(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration harness:", err)
		os.Exit(1)
	}
	// Every request runs on one connection. A handler that asks for a second one
	// while its transaction holds the first hangs here, as it would in production
	// once every pooled connection waits like that (PLT-056).
	sqlDB, err := env.DB.DB()
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration harness:", err)
		os.Exit(1)
	}
	sqlDB.SetMaxOpenConns(1)
	http.DefaultClient.Timeout = 20 * time.Second
	code := m.Run()
	env.Close()
	os.Exit(code)
}

func TestHarness_MigrationsAreIdempotent(t *testing.T) {
	// Boot already applied the registry to a fresh database; a second run on
	// the migrated schema must be a no-op, not an error.
	require.NoError(t, runner.RunMigrations(env.DB, config.MigrationsValidateStrict))
}

func TestHarness_PublicRouterServesHealthAndDiscovery(t *testing.T) {
	resp, err := http.Get(env.Public.URL + "/health")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp, err = http.Get(env.Public.URL + "/.well-known/openid-configuration")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var doc struct {
		Issuer string `json:"issuer"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&doc))
	assert.Equal(t, config.AppPublicHostname, doc.Issuer)
	assert.Equal(t, env.Public.URL, doc.Issuer)
}

func TestHarness_SetupBootstrapIsOneShot(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)

	var status string
	require.NoError(t, env.DB.Raw(`SELECT status FROM tenants WHERE tenant_id = ?`, admin.TenantID).Scan(&status).Error)
	assert.Equal(t, "active", status, "CreateAdmin activates the system tenant, which closes setup")

	_, err = env.App.SetupService.CreateTenant(context.Background(), setup.CreateTenantRequestDTO{Name: "second", DisplayName: "Second"})
	require.Error(t, err, "setup must refuse a second bootstrap")
	_, err = env.App.SetupService.CreateAdmin(context.Background(), setup.CreateAdminRequestDTO{
		Username: "intruder", Email: "intruder@integration.test", Password: "Integration-Harness-Pass-9!",
	})
	require.Error(t, err, "setup must refuse a second admin")
}
