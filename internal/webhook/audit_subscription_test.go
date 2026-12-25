package webhook

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// txAuditLogger keeps every row and whether it was written inside the
// business transaction.
type txAuditLogger struct {
	db      *gorm.DB
	entries []auditlog.LogEntry
	inTx    []bool
}

func (l *txAuditLogger) Log(ctx context.Context, e auditlog.LogEntry) error {
	_, tx := database.Conn(ctx, l.db).Statement.ConnPool.(gorm.TxCommitter)
	l.entries = append(l.entries, e)
	l.inTx = append(l.inTx, tx)
	return nil
}

func TestNewSubscriptionAndReplayServices_RequireTheirDeps(t *testing.T) {
	_, err := NewSubscriptionService(SubscriptionServiceDeps{DB: txDB(t)})
	require.Error(t, err, "no recorder")
	_, err = NewReplayService(ReplayServiceDeps{})
	require.Error(t, err, "no recorder")
}

// ARC-002 row 14 and R17: a subscription change records its own row, in the
// transaction that makes the change.
func TestSubscriptionService_RecordsAuditInItsTransaction(t *testing.T) {
	ctx := context.Background()
	ep := newWebhookEndpoint(5)
	et := &event.EventType{EventTypeID: 9, EventTypeUUID: uuid.New(), Key: "user.created", TenantID: 5}
	ets := &mockEventTypeRepo{findByUUIDFn: func(string) (*event.EventType, error) { return et, nil }}
	newSvc := func(t *testing.T, subs *mockWebhookEndpointEventRepo) (SubscriptionService, *txAuditLogger) {
		db := txDB(t)
		l := &txAuditLogger{db: db}
		rec, err := auditlog.NewRecorder(l, nil)
		require.NoError(t, err)
		return must(NewSubscriptionService(SubscriptionServiceDeps{DB: db, Subscriptions: subs, EventTypes: ets, Audit: rec})), l
	}

	t.Run("add and remove", func(t *testing.T) {
		svc, logs := newSvc(t, &mockWebhookEndpointEventRepo{})
		res, err := svc.Add(ctx, ep, et.EventTypeUUID.String())
		require.NoError(t, err)
		assert.Equal(t, "user.created", res.EventTypeKey)
		require.NoError(t, svc.Remove(ctx, ep, et.EventTypeUUID.String()))

		require.Len(t, logs.entries, 2)
		assert.Equal(t, []bool{true, true}, logs.inTx, "each row is written inside the change's transaction")
		add, remove := logs.entries[0], logs.entries[1]
		assert.Equal(t, "webhook_endpoint.add_subscription", add.Action)
		assert.Equal(t, int64(5), add.TenantID)
		assert.Equal(t, ep.WebhookEndpointUUID.String(), add.ResourceID)
		assert.Equal(t, "user.created", auditChanges(t, add)["after"]["event_type_key"])
		assert.Equal(t, "webhook_endpoint.remove_subscription", remove.Action)
		assert.Equal(t, et.EventTypeUUID.String(), auditChanges(t, remove)["before"]["event_type_id"])
	})

	t.Run("a failed or refused change records nothing", func(t *testing.T) {
		svc, logs := newSvc(t, &mockWebhookEndpointEventRepo{
			createFn:           func(*WebhookEndpointEvent) (*WebhookEndpointEvent, error) { return nil, errors.New("duplicate") },
			deleteByIdAndEvtFn: func(int64, int64) error { return errors.New("db down") },
		})
		_, err := svc.Add(ctx, ep, et.EventTypeUUID.String())
		require.Error(t, err)
		require.Error(t, svc.Remove(ctx, ep, et.EventTypeUUID.String()))

		other := newWebhookEndpoint(6) // another tenant's endpoint: the event type is not its
		_, err = svc.Add(ctx, other, et.EventTypeUUID.String())
		require.ErrorIs(t, err, errEventTypeNotFound)
		assert.Empty(t, logs.entries)
	})
}

// ARC-002 row 14: a replay records who re-sent which event where.
func TestReplayService_RecordsAudit(t *testing.T) {
	ctx := context.Background()
	ep := newWebhookEndpoint(5)
	eventID := uuid.New()
	eps := &mockWebhookEndpointRepo{
		findByUUIDAndTenantFn:  func(uuid.UUID, int64) (*WebhookEndpoint, error) { return ep, nil },
		findActiveByTenantIDFn: func(int64) ([]WebhookEndpoint, error) { return []WebhookEndpoint{*ep, *ep}, nil },
	}

	t.Run("one endpoint and all endpoints", func(t *testing.T) {
		rec, logs := testAudit(t)
		calls := 0
		svc := must(NewReplayService(ReplayServiceDeps{Endpoints: eps, Audit: rec, Replay: func(context.Context, WebhookEndpoint, uuid.UUID, bool) error {
			calls++
			if calls == 3 {
				return errors.New("endpoint down")
			}
			return nil
		}}))
		require.NoError(t, svc.ReplayToEndpoint(ctx, 5, ep.WebhookEndpointUUID, eventID))
		res, err := svc.ReplayToAll(ctx, 5, eventID)
		require.NoError(t, err)
		assert.Equal(t, ReplayAllResult{Replayed: 1, Total: 2}, res)

		require.Len(t, logs.entries, 2)
		one, all := logs.entries[0], logs.entries[1]
		assert.Equal(t, "webhook_endpoint.replay", one.Action)
		assert.Equal(t, ep.WebhookEndpointUUID.String(), one.ResourceID)
		assert.Equal(t, eventID.String(), auditChanges(t, one)["after"]["event_id"])
		assert.Equal(t, "webhook_endpoint.replay_all", all.Action)
		assert.Equal(t, int64(5), all.TenantID)
		assert.Equal(t, map[string]any{"event_id": eventID.String(), "replayed": float64(1), "total": float64(2)}, auditChanges(t, all)["after"])
	})

	t.Run("a missing endpoint or failed replay records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		svc := must(NewReplayService(ReplayServiceDeps{Endpoints: &mockWebhookEndpointRepo{}, Audit: rec,
			Replay: func(context.Context, WebhookEndpoint, uuid.UUID, bool) error { return nil }}))
		require.ErrorIs(t, svc.ReplayToEndpoint(ctx, 5, ep.WebhookEndpointUUID, eventID), errEndpointNotFound)

		svc = must(NewReplayService(ReplayServiceDeps{Endpoints: eps, Audit: rec,
			Replay: func(context.Context, WebhookEndpoint, uuid.UUID, bool) error { return errors.New("gone") }}))
		require.Error(t, svc.ReplayToEndpoint(ctx, 5, ep.WebhookEndpointUUID, eventID))
		assert.Empty(t, logs.entries)
	})
}
