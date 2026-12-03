//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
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
	code := m.Run()
	env.Close()
	os.Exit(code)
}

func TestHarness_MigrationsAreIdempotent(t *testing.T) {
	// Boot already applied the registry to a fresh database; a second run on
	// the migrated schema must be a no-op, not an error.
	require.NoError(t, runner.RunMigrations(env.DB))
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
