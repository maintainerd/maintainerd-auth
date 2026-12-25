//go:build integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// C-TEN-84 (TEN-030): with no email delivery, inviting a member is refused with
// what to fix, and no pending invite is left behind.
func TestInviteMember_WithoutEmailDelivery(t *testing.T) {
	admin, op := operator(t)
	const email = "no-mail@integration.test"
	var configs int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM email_config`).Scan(&configs).Error)
	require.Zero(t, configs, "the stack has no email delivery")
	var tenant string
	require.NoError(t, env.DB.Raw(`SELECT tenant_uuid FROM tenants WHERE tenant_id = ?`, admin.TenantID).Scan(&tenant).Error)

	status, raw, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/tenants/"+tenant+"/members/invites", op,
		map[string]string{"email": email, "role": "member"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, status, string(raw))
	assert.Contains(t, string(raw), "email delivery is not set up")
	var invites int64
	require.NoError(t, env.DB.Raw(`SELECT count(*) FROM invites WHERE invited_email = ?`, email).Scan(&invites).Error)
	assert.Zero(t, invites)
}
