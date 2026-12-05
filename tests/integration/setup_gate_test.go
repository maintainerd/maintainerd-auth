//go:build integration

package integration_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// TestSetupGate_RESTWizardRequiresTokenOrLoopback (D13) drives the real
// internal router: with SETUP_BOOTSTRAP_TOKEN set the wizard demands it in
// X-Setup-Token; without one, production accepts only a direct loopback peer.
// The harness instance is already set up, so a request the gate lets through
// reaches the service and is refused as "locked" instead.
func TestSetupGate_RESTWizardRequiresTokenOrLoopback(t *testing.T) {
	origEnv, origToken, origCP := config.AppEnv, config.SetupBootstrapToken, config.ControlPlaneEnabled
	t.Cleanup(func() {
		config.AppEnv, config.SetupBootstrapToken, config.ControlPlaneEnabled = origEnv, origToken, origCP
	})
	config.ControlPlaneEnabled = false

	post := func(headers map[string]string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, env.Internal.URL+"/api/v1/setup/create_tenant",
			strings.NewReader(`{"name":"gate","display_name":"Gate"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}

	t.Run("token configured", func(t *testing.T) {
		config.AppEnv, config.SetupBootstrapToken = "production", "integration-setup-token"

		code, body := post(nil)
		assert.Equal(t, http.StatusUnauthorized, code, body)
		assert.Contains(t, body, "X-Setup-Token")

		code, body = post(map[string]string{"X-Setup-Token": "wrong"})
		assert.Equal(t, http.StatusUnauthorized, code, body)

		code, body = post(map[string]string{"X-Setup-Token": "integration-setup-token"})
		assert.NotEqual(t, http.StatusUnauthorized, code, body)
		assert.Less(t, code, 500, body)
		assert.NotContains(t, body, "X-Setup-Token", "the right token passes the gate")
	})

	t.Run("production without a token", func(t *testing.T) {
		config.AppEnv, config.SetupBootstrapToken = "production", ""

		// The harness listens on loopback, so a direct call passes the gate.
		code, body := post(nil)
		assert.NotContains(t, body, "SETUP_BOOTSTRAP_TOKEN", "a direct loopback peer passes the gate")
		assert.Less(t, code, 500, body)

		// A relayed request is remote, whatever address it claims.
		code, body = post(map[string]string{"X-Forwarded-For": "127.0.0.1"})
		assert.Equal(t, http.StatusForbidden, code, body)
		assert.Contains(t, body, "SETUP_BOOTSTRAP_TOKEN")
	})

	t.Run("status says whether a token is required", func(t *testing.T) {
		config.SetupBootstrapToken = "integration-setup-token"
		res, err := http.Get(env.Internal.URL + "/api/v1/setup/status")
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Contains(t, string(body), `"setup_token_required":true`)
		assert.NotContains(t, string(body), "integration-setup-token")
	})
}
