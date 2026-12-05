package setup

import (
	"os"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// TestMain runs the package as a development instance, where the REST wizard is
// open; the gate tests switch to production explicitly with withAppEnv.
func TestMain(m *testing.M) {
	config.AppEnv = "development"
	os.Exit(m.Run())
}

// Both predicates read package-level config, so a test that flips one has to put
// it back or it leaks into every test that runs after it.

func withControlPlaneEnabled(t *testing.T, enabled bool) {
	t.Helper()
	orig := config.ControlPlaneEnabled
	t.Cleanup(func() { config.ControlPlaneEnabled = orig })
	config.ControlPlaneEnabled = enabled
}

func withConfiguredCredential(t *testing.T, token string) {
	t.Helper()
	orig := config.SetupBootstrapToken
	t.Cleanup(func() { config.SetupBootstrapToken = orig })
	config.SetupBootstrapToken = token
}

func withAppEnv(t *testing.T, env string) {
	t.Helper()
	orig := config.AppEnv
	t.Cleanup(func() { config.AppEnv = orig })
	config.AppEnv = env
}
