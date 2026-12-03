//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestRootTenant_SelfRegistrationClosedByDefault (MTN-010): setup seeds the
// root (platform IT) tenant closed to public sign-up, so POST /register with
// its public identity client is refused. A regular tenant seeded by the same
// baseline stays open.
func TestRootTenant_SelfRegistrationClosedByDefault(t *testing.T) {
	admin, err := env.Bootstrap(context.Background())
	require.NoError(t, err)

	var identityClient string
	require.NoError(t, env.DB.Raw(`SELECT identifier FROM clients WHERE tenant_id = ? AND name = ?`,
		admin.TenantID, shared.SystemClientNameAuthIdentity).Scan(&identityClient).Error)
	require.NotEmpty(t, identityClient)

	status, body, err := harness.Do(http.MethodPost,
		env.Public.URL+"/api/v1/register?client_id="+url.QueryEscape(identityClient), "",
		map[string]any{"username": "stranger", "fullname": "Stranger", "email": "stranger@example.com", "password": "Stranger-Pass-1234!"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, status, string(body))
	assert.Contains(t, strings.ToLower(string(body)), "self-registration is disabled")

	// registrationOpen reports (security setting, every system client) for a tenant.
	registrationOpen := func(tenantID int64) (bool, bool) {
		var setting bool
		require.NoError(t, env.DB.Raw(`SELECT (registration_config->>'self_registration_enabled')::boolean
			FROM security_settings WHERE tenant_id = ?`, tenantID).Scan(&setting).Error)
		var closedClients int64
		require.NoError(t, env.DB.Raw(`SELECT count(*) FROM clients WHERE tenant_id = ? AND is_system AND NOT allow_registration`,
			tenantID).Scan(&closedClients).Error)
		return setting, closedClients == 0
	}
	setting, clients := registrationOpen(admin.TenantID)
	assert.False(t, setting, "root tenant: self_registration_enabled")
	assert.False(t, clients, "root tenant: system clients allow_registration")

	var regular int64
	require.NoError(t, env.DB.Raw(`INSERT INTO tenants (tenant_uuid, name, display_name) VALUES (gen_random_uuid(), ?, 'Regular') RETURNING tenant_id`,
		"r-"+uuid.NewString()[:8]).Scan(&regular).Error)
	require.NoError(t, seeder.SeedTenant(env.DB, regular, "test"))
	setting, clients = registrationOpen(regular)
	assert.True(t, setting, "regular tenant: self_registration_enabled")
	assert.True(t, clients, "regular tenant: system clients allow_registration")
}
