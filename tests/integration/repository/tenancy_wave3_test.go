//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
)

// MTN-006: a membership row must point at an account of its own tenant.
func TestTenantMembers_MemberIsAnAccountOfTheTenant(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	insert := func(tenantID, userID int64) error {
		return env.DB.Exec(`INSERT INTO tenant_members (tenant_member_uuid, tenant_id, user_id, role) VALUES (gen_random_uuid(), ?, ?, 'member')`, tenantID, userID).Error
	}
	requireFKViolation(t, "tenant A member is tenant B's user", insert(a.tenant, b.user))
	require.NoError(t, insert(a.tenant, a.user), "control: tenant A's own user")
}

// MTN-018: a renamed tenant's old slug is recorded and reserved for any other
// tenant, but not for itself.
func TestTenantSlugHistory_ReservesReleasedSlug(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	repo := tenant.NewTenantRepository(env.DB)
	slug := "old-" + uuid.NewString()[:8]
	require.NoError(t, repo.ReleaseSlug(context.Background(), slug, a.tenant))
	since := time.Now().Add(-tenant.SlugReservationPeriod)

	reserved, err := repo.SlugReservedForOther(context.Background(), slug, b.tenant, since)
	require.NoError(t, err)
	assert.True(t, reserved, "another tenant")
	reserved, err = repo.SlugReservedForOther(context.Background(), slug, 0, since)
	require.NoError(t, err)
	assert.True(t, reserved, "a new tenant")
	reserved, err = repo.SlugReservedForOther(context.Background(), slug, a.tenant, since)
	require.NoError(t, err)
	assert.False(t, reserved, "the tenant that released it")
	reserved, err = repo.SlugReservedForOther(context.Background(), slug, b.tenant, time.Now().Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, reserved, "after the reservation period")
}

// MTN-013: root IT's action on tenant B is a row in B, naming the actor's
// tenant so B's audit list shows the operator's name, plus a twin row in the
// actor's tenant; B never reads the twin.
func TestAuditLog_CrossTenantRowAndTwin(t *testing.T) {
	root, b := seedTenant(t), seedTenant(t)
	require.NoError(t, env.DB.Exec(`UPDATE users SET email = 'op@root.test' WHERE user_id = ?`, root.user).Error)
	repo := auditlog.NewManagementAuditLogRepository(env.DB)
	ctx := tenancy.With(context.Background(), &tenancy.Scope{TenantID: b.tenant, ActorTenant: root.tenant, CrossTenant: true})
	actor := root.user
	action := "tenant.update." + uuid.NewString()[:8]
	require.NoError(t, auditlog.NewManagementAuditLogger(repo).Log(ctx, auditlog.LogEntry{
		TenantID: b.tenant, ActorUserID: &actor, Action: action, ResourceType: "tenant", ResourceID: "x",
	}))

	inB, _, _, err := repo.FindPaginated(ctx, b.tenant, auditlog.ManagementAuditLogFilter{Action: action})
	require.NoError(t, err)
	require.Len(t, inB, 1)
	require.NotNil(t, inB[0].ActorUserName)
	assert.NotEmpty(t, *inB[0].ActorUserName, "B sees the root operator's name")

	inRoot, _, _, err := repo.FindPaginated(ctx, root.tenant, auditlog.ManagementAuditLogFilter{Action: action})
	require.NoError(t, err)
	assert.Len(t, inRoot, 1, "the root twin")
}
