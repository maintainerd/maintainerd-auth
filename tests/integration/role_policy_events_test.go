//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestRolePolicyEvents_ReachSubscribedWebhook (IAM-032): attaching a policy to
// a role, and detaching it, each write one integration event in the change's
// transaction, and the relay hands it to the tenant's endpoint subscribed to
// that type. An endpoint subscribed to another type, and another tenant's
// subscribe-all endpoint, get nothing; a repeated attach writes no second
// event.
func TestRolePolicyEvents_ReachSubscribedWebhook(t *testing.T) {
	p := newTenantPair(t, "rpe")
	n := time.Now().UnixNano() % 1_000_000_000
	outboxFrom := scalarInt(t, `SELECT coalesce(max(outbox_id), 0) FROM integration_event_outbox`)
	deliveriesFrom := scalarInt(t, `SELECT coalesce(max(delivery_history_id), 0) FROM webhook_delivery_history`)

	// The .invalid hosts never resolve: the attempt is recorded, nothing is sent.
	endpoint := func(op, name string, subscribeAll bool, keys ...string) int64 {
		t.Helper()
		id := created(t, op, "/api/v1/webhook-endpoints/", "webhook_endpoint_id", map[string]any{
			"url": "https://" + name + ".hook.invalid/x", "subscribe_all": subscribeAll, "status": "active",
		})
		t.Cleanup(func() {
			env.DB.Exec(`UPDATE webhook_endpoints SET status = 'inactive' WHERE webhook_endpoint_uuid = ?`, id)
		})
		tenantID := scalarInt(t, `SELECT tenant_id FROM webhook_endpoints WHERE webhook_endpoint_uuid = ?`, id)
		for _, key := range keys {
			typeID := scalar(t, `SELECT event_type_uuid FROM event_types WHERE tenant_id = ? AND key = ?`, tenantID, key)
			status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/webhook-endpoints/"+id+"/subscriptions", op,
				map[string]any{"event_type_id": typeID})
			require.NoError(t, err)
			require.Less(t, status, 300, string(body))
		}
		return scalarInt(t, `SELECT webhook_endpoint_id FROM webhook_endpoints WHERE webhook_endpoint_uuid = ?`, id)
	}
	subscribed := endpoint(p.opA, fmt.Sprintf("rpe-iam-%d", n), false, "iam.role.policy.attached", "iam.role.policy.detached")
	otherType := endpoint(p.opA, fmt.Sprintf("rpe-user-%d", n), false, "user.created")
	otherTenant := endpoint(p.opB, fmt.Sprintf("rpe-b-%d", n), true)

	// The write gate caches "no listener" per tenant until its 25 s tick or a
	// cross-replica invalidation (DAT-009); send that invalidation for A.
	require.Eventually(t, func() bool {
		require.NoError(t, env.Redis.Publish(context.Background(), "event:gate:invalidate", p.idA).Err())
		created(t, p.opA, "/api/v1/policies/", "policy_id", policyBody(fmt.Sprintf("rpe-probe-%d", time.Now().UnixNano())))
		return scalarInt(t, `SELECT count(*) FROM integration_event_outbox WHERE tenant_id = ? AND outbox_id > ?`, p.idA, outboxFrom) > 0
	}, 30*time.Second, 50*time.Millisecond, "integration events must be emitted for tenant A")

	role := created(t, p.opA, "/api/v1/roles/", "role_id", map[string]any{"name": fmt.Sprintf("rpe-role-%d", n), "description": "IAM-032", "status": "active"})
	policy := created(t, p.opA, "/api/v1/policies/", "policy_id", policyBody(fmt.Sprintf("rpe-pol-%d", n)))
	change := func(method string) {
		t.Helper()
		status, body, err := harness.Do(method, env.Internal.URL+"/api/v1/roles/"+role+"/policies/"+policy, p.opA, map[string]any{})
		require.NoError(t, err)
		require.Less(t, status, 300, string(body))
	}
	change(http.MethodPost)
	change(http.MethodPost) // idempotent: no second event
	change(http.MethodDelete)

	events := func(eventType string) int64 {
		return scalarInt(t, `SELECT count(*) FROM integration_event_outbox WHERE outbox_id > ? AND event_type = ? AND tenant_id = ?
			AND subject_type = 'role' AND subject_uuid = ?`, outboxFrom, eventType, p.idA, role)
	}
	assert.Equal(t, int64(1), events("iam.role.policy.attached"), "one attach, one event, the role as subject")
	assert.Equal(t, int64(1), events("iam.role.policy.detached"))

	delivered := func(endpointID int64, eventType string) int64 {
		return scalarInt(t, `SELECT count(*) FROM webhook_delivery_history WHERE delivery_history_id > ? AND webhook_endpoint_id = ? AND event_type = ?`,
			deliveriesFrom, endpointID, eventType)
	}
	require.Eventually(t, func() bool {
		return delivered(subscribed, "iam.role.policy.attached") == 1 && delivered(subscribed, "iam.role.policy.detached") == 1
	}, 30*time.Second, 100*time.Millisecond, "the relay must hand both events to the subscribed endpoint")

	for name, id := range map[string]int64{"an endpoint subscribed to another type": otherType, "another tenant's subscribe-all endpoint": otherTenant} {
		for _, et := range []string{"iam.role.policy.attached", "iam.role.policy.detached"} {
			assert.Zero(t, delivered(id, et), "%s must not receive %s", name, et)
		}
	}
}
