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

// tenantOwnerToken returns a step-up token of a fresh regular tenant's owner,
// with the tenant's UUID and id.
func tenantOwnerToken(t *testing.T, op, slug string) (tenantUUID string, tenantID int64, token string) {
	t.Helper()
	tenantUUID, console, user, pass := regularTenant(t, op, slug)
	session, err := env.Login(console, user, pass)
	require.NoError(t, err)
	token, err = harness.StepUp(session)
	require.NoError(t, err)
	require.NoError(t, env.DB.Raw(`SELECT tenant_id FROM tenants WHERE tenant_uuid = ?`, tenantUUID).Scan(&tenantID).Error)
	return tenantUUID, tenantID, token
}

// TestRootIT_AdministersAnotherTenant (MTN-004 remainder): root IT reads and
// changes another tenant's users through /admin/tenants/{tenant_uuid}/…, the
// write lands in that tenant and is audited there and in the root; a regular
// tenant's owner gets 404 on the same routes, as for a missing tenant.
func TestRootIT_AdministersAnotherTenant(t *testing.T) {
	admin, op := operator(t)
	n := time.Now().UnixNano() % 1_000_000_000
	tenantB, tenantBID, _ := tenantOwnerToken(t, op, fmt.Sprintf("xadb%d", n))
	_, _, tokenA := tenantOwnerToken(t, op, fmt.Sprintf("xada%d", n))
	base := env.Internal.URL + "/api/v1/admin/tenants/" + tenantB

	code, body, err := harness.Do(http.MethodGet, base+"/users", op, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code, string(body))
	assert.Contains(t, string(body), fmt.Sprintf("xadb%d-owner", n), "root IT lists B's users")

	name := fmt.Sprintf("xadnew%d", n)
	code, body, err = harness.Do(http.MethodPost, base+"/users", op, map[string]any{
		"username": name, "email": name + "@integration.test", "password": "Integration-User-Pass-7!", "status": "active",
	})
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, code, string(body))
	var inB int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM users WHERE tenant_id = ? AND username = ?`, tenantBID, name).Scan(&inB).Error)
	assert.Equal(t, int64(1), inB, "the user is created in tenant B")
	var rows []struct{ TenantID, ActorTenantID int64 }
	require.NoError(t, env.DB.Raw(`SELECT tenant_id, actor_tenant_id FROM management_audit_log
		WHERE actor_tenant_id = ? AND resource_type = 'user' AND changes::text LIKE ?`, admin.TenantID, "%"+name+"%").Scan(&rows).Error)
	tenants := map[int64]bool{}
	for _, r := range rows {
		tenants[r.TenantID] = true
	}
	assert.True(t, tenants[tenantBID] && tenants[admin.TenantID], "audited in B and in the root: %+v", rows)

	code, body, err = harness.Do(http.MethodGet, base+"/users", tokenA, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, code, "a regular tenant's owner learns nothing: %s", body)
}
