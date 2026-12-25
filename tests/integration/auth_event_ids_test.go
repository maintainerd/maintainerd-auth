//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
)

// TestAuthEvents_GetTheirOwnID (DAT-030): every event was stored with id 0, so
// the cursor list ended after its first page and two events of one microsecond
// collided on the primary key, which lost the second audit row.
func TestAuthEvents_GetTheirOwnID(t *testing.T) {
	ctx := context.Background()
	admin, err := env.Bootstrap(ctx)
	require.NoError(t, err)
	_, err = env.Login(admin.ConsoleClientID, admin.Username, admin.Password)
	require.NoError(t, err)
	var tenantID int64
	require.NoError(t, env.DB.Raw(`SELECT tenant_id FROM tenants WHERE is_system`).Scan(&tenantID).Error)

	repo := authevent.NewAuthEventRepository(env.DB)
	eventType, sameInstant := "dat_030_ids", time.Now().UTC().Truncate(time.Microsecond)
	const events = 5
	for range events {
		_, err := repo.Create(ctx, &authevent.AuthEvent{
			AuthEventUUID: uuid.New(), TenantID: tenantID, IPAddress: "192.0.2.1", Category: "SYSTEM",
			EventType: eventType, Severity: "INFO", Result: "success", CreatedAt: sameInstant,
		})
		require.NoError(t, err)
	}

	seen, cursor := map[uuid.UUID]bool{}, int64(0)
	for page := 0; page < events; page++ {
		got, err := repo.FindPaginated(ctx, authevent.AuthEventRepositoryGetFilter{TenantID: &tenantID, EventType: &eventType, Cursor: &cursor, Limit: 2})
		require.NoError(t, err)
		for _, e := range got.Data {
			assert.NotZero(t, e.AuthEventID)
			assert.False(t, seen[e.AuthEventUUID], "a page repeated an event")
			seen[e.AuthEventUUID] = true
		}
		if got.NextCursor == nil || len(got.Data) == 0 {
			break
		}
		cursor = *got.NextCursor
	}
	assert.Len(t, seen, events, "the cursor reaches every event")
}

// DAT-030: an event with no address, from a job or a caller that has none, is
// stored without one; it used to be refused by the inet column and lost.
func TestAuthEvents_WithoutAnAddressAreStored(t *testing.T) {
	admin, _ := operator(t)
	svc := authevent.NewAuthEventService(authevent.NewAuthEventRepository(env.DB))
	for name, ip := range map[string]string{"dat_030_none": "", "dat_030_bad": "not-an-address", "dat_030_v6": "2001:db8::1"} {
		svc.Log(context.Background(), authevent.AuthEventInput{TenantID: admin.TenantID, IPAddress: ip, Category: authevent.AuthEventCategorySystem,
			EventType: name, Severity: authevent.AuthEventSeverityInfo, Result: authevent.AuthEventResultSuccess})
		var stored []string
		require.NoError(t, env.DB.Raw(`SELECT coalesce(host(ip_address), 'none') FROM auth_events WHERE event_type = ?`, name).Scan(&stored).Error)
		want := "none"
		if name == "dat_030_v6" {
			want = ip
		}
		assert.Equal(t, []string{want}, stored, name)
	}
}
