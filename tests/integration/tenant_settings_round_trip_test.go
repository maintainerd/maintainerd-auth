//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// MTN-021: a console that loads a tenant settings section and saves it
// unchanged must succeed, and the stored values must not move.
func TestTenantSettings_GetPutRoundTrip(t *testing.T) {
	_, op := operator(t)
	base := env.Internal.URL + "/api/v1/tenant-settings/"
	for _, section := range []string{"rate-limit", "audit", "maintenance"} {
		t.Run(section, func(t *testing.T) {
			code, body, err := harness.Do(http.MethodGet, base+section, op, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, code, string(body))
			before := unwrap(body)

			code, body, err = harness.Do(http.MethodPut, base+section, op, json.RawMessage(before))
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, code, "PUT of the GET body: %s", body)

			code, body, err = harness.Do(http.MethodGet, base+section, op, nil)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, code, string(body))
			assert.JSONEq(t, string(before), string(unwrap(body)), "stored values changed")
		})
	}
}
