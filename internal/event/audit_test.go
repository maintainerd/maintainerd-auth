package event

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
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

// typesByID adds FindByID to stubEventTypeRepo for the route update path.
type typesByID struct{ stubEventTypeRepo }

func (s typesByID) FindByID(context.Context, any, ...string) (*EventType, error) { return s.et, nil }

// stubRouteRepo is an in-memory EventRouteRepository for the audit tests.
type stubRouteRepo struct {
	EventRouteRepository
	route     *EventRoute
	deleteErr error
}

func (s *stubRouteRepo) Create(_ context.Context, r *EventRoute) (*EventRoute, error) {
	r.EventRouteUUID = uuid.New()
	s.route = r
	return r, nil
}
func (s *stubRouteRepo) FindByUUID(context.Context, any, ...string) (*EventRoute, error) {
	return s.route, nil
}
func (s *stubRouteRepo) UpdateByUUID(_ context.Context, _ any, data any) (*EventRoute, error) {
	updated := *s.route
	updated.Enabled = data.(map[string]any)["enabled"].(bool)
	return &updated, nil
}
func (s *stubRouteRepo) DeleteByUUID(context.Context, any) error { return s.deleteErr }

// stubTenantEventTypeRepo is an in-memory TenantEventTypeRepository.
type stubTenantEventTypeRepo struct {
	TenantEventTypeRepository
	existing *TenantEventType
}

func (s *stubTenantEventTypeRepo) FindByTenantIDAndEventTypeID(context.Context, int64, int64) (*TenantEventType, error) {
	return s.existing, nil
}
func (s *stubTenantEventTypeRepo) UpdateByID(_ context.Context, _ any, data any) (*TenantEventType, error) {
	updated := *s.existing
	updated.Enabled = data.(map[string]any)["enabled"].(bool)
	return &updated, nil
}
func (s *stubTenantEventTypeRepo) Create(_ context.Context, t *TenantEventType) (*TenantEventType, error) {
	t.TenantEventTypeUUID = uuid.New()
	return t, nil
}

func TestNewEventServices_RequireAnAuditRecorder(t *testing.T) {
	_, err := NewEventRouteService(nil, nil, nil, nil, nil)
	require.Error(t, err)
	_, err = NewTenantEventTypeConfigService(nil, nil, nil, nil, nil)
	require.Error(t, err)
}

func TestEventRouteService_RecordsAudit(t *testing.T) {
	ctx := context.Background()
	et := &EventType{EventTypeID: 3, EventTypeUUID: uuid.New(), TenantID: 1, Key: "user.created", IsActive: true}
	gate := NewWriteGate(gateEventTypes{}, nil, nil, nil, nil)

	rec, logs := testAudit(t)
	routes := &stubRouteRepo{}
	svc := must(NewEventRouteService(nil, routes, typesByID{stubEventTypeRepo{et: et}}, gate, rec))

	created, err := svc.Create(ctx, 1, et.EventTypeUUID.String())
	require.NoError(t, err)
	routeUUID := uuid.MustParse(created.EventRouteUUID)
	_, err = svc.Update(ctx, 1, routeUUID, false)
	require.NoError(t, err)
	require.NoError(t, svc.Delete(ctx, 1, routeUUID))

	require.Len(t, logs.entries, 3)
	for i, action := range []string{"event_route.create", "event_route.update", "event_route.delete"} {
		e := logs.entries[i]
		assert.Equal(t, action, e.Action)
		assert.Equal(t, "event_route", e.ResourceType)
		assert.Equal(t, int64(1), e.TenantID)
		assert.Equal(t, routeUUID.String(), e.ResourceID)
	}
	assert.Equal(t, "user.created", auditChanges(t, logs.entries[0])["after"]["event_type_key"])
	c := auditChanges(t, logs.entries[1])
	assert.Equal(t, true, c["before"]["enabled"])
	assert.Equal(t, false, c["after"]["enabled"])

	t.Run("another tenant's route or a failed delete records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		routes := &stubRouteRepo{route: &EventRoute{EventRouteUUID: routeUUID, TenantID: 2}}
		svc := must(NewEventRouteService(nil, routes, stubEventTypeRepo{et: et}, gate, rec))
		require.Error(t, svc.Delete(ctx, 1, routeUUID))

		routes = &stubRouteRepo{route: &EventRoute{EventRouteUUID: routeUUID, TenantID: 1}, deleteErr: errors.New("db down")}
		svc = must(NewEventRouteService(nil, routes, stubEventTypeRepo{et: et}, gate, rec))
		require.Error(t, svc.Delete(ctx, 1, routeUUID))
		assert.Empty(t, logs.entries)
	})
}

func TestTenantEventTypeConfigService_RecordsAudit(t *testing.T) {
	ctx := context.Background()
	et := &EventType{EventTypeID: 3, EventTypeUUID: uuid.New(), TenantID: 1, Key: "user.created", IsActive: true}
	gate := NewWriteGate(gateEventTypes{}, nil, nil, nil, nil)

	t.Run("first toggle has no before", func(t *testing.T) {
		rec, logs := testAudit(t)
		svc := must(NewTenantEventTypeConfigService(nil, &stubTenantEventTypeRepo{}, stubEventTypeRepo{et: et}, gate, rec))
		_, err := svc.SetEnabled(ctx, 1, uuid.NewString(), et.EventTypeUUID.String(), false)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "tenant_event_type.set_enabled", e.Action)
		c := auditChanges(t, e)
		assert.Nil(t, c["before"])
		assert.Equal(t, false, c["after"]["enabled"])
		assert.Equal(t, "user.created", c["after"]["event_type_key"])
	})

	t.Run("a later toggle keeps the before state", func(t *testing.T) {
		rec, logs := testAudit(t)
		existing := &TenantEventType{TenantEventTypeID: 8, TenantEventTypeUUID: uuid.New(), TenantID: 1, EventTypeID: 3, Enabled: false}
		svc := must(NewTenantEventTypeConfigService(nil, &stubTenantEventTypeRepo{existing: existing}, stubEventTypeRepo{et: et}, gate, rec))
		_, err := svc.SetEnabled(ctx, 1, uuid.NewString(), et.EventTypeUUID.String(), true)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		assert.Equal(t, existing.TenantEventTypeUUID.String(), logs.entries[0].ResourceID)
		c := auditChanges(t, logs.entries[0])
		assert.Equal(t, false, c["before"]["enabled"])
		assert.Equal(t, true, c["after"]["enabled"])
	})
}
