package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// captureAuditLogger keeps every audit row a service writes.
type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// discardAudit is the recorder of tests that do not look at audit rows.
func discardAudit() *auditlog.Recorder {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	if err != nil {
		panic(err)
	}
	return rec
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func auditChanges(t *testing.T, e auditlog.LogEntry) map[string]map[string]any {
	t.Helper()
	var c map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(e.Changes), &c))
	return c
}

func TestNewWebhookEndpointService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewWebhookEndpointService(&mockWebhookEndpointRepo{}, nil)
	require.Error(t, err)
}

func TestWebhookEndpointService_RecordsAudit(t *testing.T) {
	ctx := context.Background()

	t.Run("create never records the signing secret", func(t *testing.T) {
		rec, logs := testAudit(t)
		svc := must(NewWebhookEndpointService(&mockWebhookEndpointRepo{}, rec))
		res, err := svc.Create(ctx, 5, "https://hooks.example.com", true, nil, nil, "d", shared.StatusActive)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, int64(5), e.TenantID)
		assert.Equal(t, "webhook_endpoint.create", e.Action)
		assert.Equal(t, "webhook_endpoint", e.ResourceType)
		assert.NotContains(t, e.Changes, res.SigningSecret)
		assert.Equal(t, "https://hooks.example.com", auditChanges(t, e)["after"]["url"])
	})

	t.Run("update with a rotated secret", func(t *testing.T) {
		rec, logs := testAudit(t)
		ep := newWebhookEndpoint(5)
		svc := must(NewWebhookEndpointService(&mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return ep, nil },
		}, rec))
		_, err := svc.Update(ctx, 5, ep.WebhookEndpointUUID, "https://new.example.com", true, true, nil, nil, "d", shared.StatusActive)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "webhook_endpoint.update", e.Action)
		assert.Equal(t, ep.WebhookEndpointUUID.String(), e.ResourceID)
		assert.NotContains(t, e.Changes, ep.SecretEncrypted)
		c := auditChanges(t, e)
		assert.Equal(t, "https://example.com/webhook", c["before"]["url"])
		assert.Equal(t, "https://new.example.com", c["after"]["url"])
		assert.Equal(t, true, c["after"]["secret_rotated"])
	})

	t.Run("set status and delete", func(t *testing.T) {
		rec, logs := testAudit(t)
		ep := newWebhookEndpoint(5)
		svc := must(NewWebhookEndpointService(&mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return ep, nil },
		}, rec))
		_, err := svc.UpdateStatus(ctx, 5, ep.WebhookEndpointUUID, shared.StatusInactive)
		require.NoError(t, err)
		_, err = svc.Delete(ctx, 5, ep.WebhookEndpointUUID)
		require.NoError(t, err)
		require.Len(t, logs.entries, 2)
		assert.Equal(t, "webhook_endpoint.set_status", logs.entries[0].Action)
		c := auditChanges(t, logs.entries[0])
		assert.Equal(t, shared.StatusActive, c["before"]["status"])
		assert.Equal(t, shared.StatusInactive, c["after"]["status"])
		assert.Equal(t, "webhook_endpoint.delete", logs.entries[1].Action)
	})

	t.Run("a missing endpoint or failed write records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		ep := newWebhookEndpoint(5)
		svc := must(NewWebhookEndpointService(&mockWebhookEndpointRepo{}, rec))
		_, err := svc.Delete(ctx, 5, ep.WebhookEndpointUUID)
		require.Error(t, err)

		svc = must(NewWebhookEndpointService(&mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return ep, nil },
			deleteByUUIDFn:        func(any) error { return errors.New("db down") },
		}, rec))
		_, err = svc.Delete(ctx, 5, ep.WebhookEndpointUUID)
		require.Error(t, err)
		assert.Empty(t, logs.entries)
	})
}
