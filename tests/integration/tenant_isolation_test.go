//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestTenantIsolation_ManagementRoutesHideOtherTenants (MTN-005): through the
// real router and Postgres, tenant A's owner naming tenant B's records gets
// 404, the same answer as a record that does not exist, and B's rows are
// unchanged. The request tenant comes from A's credential (R1); every lookup is
// scoped to it (R3). The same calls with B's own owner are the control.
func TestTenantIsolation_ManagementRoutesHideOtherTenants(t *testing.T) {
	_, op := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	_, consoleA, userA, passA := regularTenant(t, op, fmt.Sprintf("isoa%d", n))
	tenantB, consoleB, userB, passB := regularTenant(t, op, fmt.Sprintf("isob%d", n))

	tokenA, err := env.Login(consoleA, userA, passA)
	require.NoError(t, err)
	tokenB, err := env.Login(consoleB, userB, passB)
	require.NoError(t, err)

	var bClient, bUser, bRole string
	require.NoError(t, env.DB.Raw(`SELECT c.client_uuid::text FROM clients c JOIN tenants t ON t.tenant_id = c.tenant_id
		WHERE t.tenant_uuid = ? AND c.identifier = ?`, tenantB, consoleB).Scan(&bClient).Error)
	require.NoError(t, env.DB.Raw(`SELECT u.user_uuid::text FROM users u JOIN tenants t ON t.tenant_id = u.tenant_id
		WHERE t.tenant_uuid = ? AND u.username = ?`, tenantB, userB).Scan(&bUser).Error)
	require.NoError(t, env.DB.Raw(`SELECT r.role_uuid::text FROM roles r JOIN tenants t ON t.tenant_id = r.tenant_id
		WHERE t.tenant_uuid = ? LIMIT 1`, tenantB).Scan(&bRole).Error)
	require.NotEmpty(t, bClient)
	require.NotEmpty(t, bUser)
	require.NotEmpty(t, bRole)

	for _, path := range []string{
		"/api/v1/clients/" + bClient,
		"/api/v1/users/" + bUser,
		"/api/v1/roles/" + bRole,
	} {
		code, body, err := harness.Do(http.MethodGet, env.Internal.URL+path, tokenA, nil)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, code, "tenant A reads %s: %s", path, body)

		code, body, err = harness.Do(http.MethodGet, env.Internal.URL+path, tokenB, nil)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, code, "control, tenant B reads %s: %s", path, body)
	}

	// A write through tenant A's credential cannot reach B's client either.
	var before string
	require.NoError(t, env.DB.Raw(`SELECT display_name FROM clients WHERE client_uuid = ?`, bClient).Scan(&before).Error)
	code, _, err := harness.Do(http.MethodPut, env.Internal.URL+"/api/v1/clients/"+bClient, tokenA, map[string]any{"display_name": "hijacked"})
	require.NoError(t, err)
	assert.NotEqual(t, http.StatusOK, code)
	var after string
	require.NoError(t, env.DB.Raw(`SELECT display_name FROM clients WHERE client_uuid = ?`, bClient).Scan(&after).Error)
	assert.Equal(t, before, after, "tenant B's client is unchanged")
}
