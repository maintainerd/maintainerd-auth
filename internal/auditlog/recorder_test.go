package auditlog

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

func TestNewRecorder_RequiresALogger(t *testing.T) {
	_, err := NewRecorder(nil, nil)
	require.Error(t, err)
}

func TestRecorder_Record(t *testing.T) {
	id := uuid.New()
	userCtx := middleware.WithAuthContextValue(context.Background(), &authctx.AuthContext{User: &authctx.AuthUser{UserID: 7}})

	t.Run("success with a change", func(t *testing.T) {
		l := &captureLogger{}
		r, err := NewRecorder(l, nil)
		require.NoError(t, err)
		r.Record(userCtx, Event{TenantID: 3, Action: "update", ResourceType: "thing", ResourceID: id.String(), ResourceUUID: &id,
			Change: Change{Before: map[string]any{"name": "a"}, After: map[string]any{"name": "b"}}})
		require.Len(t, l.got, 1)
		e := l.got[0]
		assert.Equal(t, int64(3), e.TenantID)
		require.NotNil(t, e.ActorUserID)
		assert.Equal(t, int64(7), *e.ActorUserID)
		assert.Equal(t, "success", e.Outcome)
		assert.JSONEq(t, `{"before":{"name":"a"},"after":{"name":"b"}}`, e.Changes)
		assert.Equal(t, &id, e.ResourceUUID)
	})

	t.Run("one side only omits the other", func(t *testing.T) {
		l := &captureLogger{}
		r, _ := NewRecorder(l, nil)
		r.Record(userCtx, Event{Action: "create", Change: Change{After: map[string]any{"name": "a"}}})
		assert.JSONEq(t, `{"after":{"name":"a"}}`, l.got[0].Changes)
	})

	t.Run("a reason alone is recorded", func(t *testing.T) {
		l := &captureLogger{}
		r, _ := NewRecorder(l, nil)
		r.Record(context.Background(), Event{Action: "tenant.set_billing_status", Change: Change{Reason: "billing"}})
		assert.JSONEq(t, `{"reason":"billing"}`, l.got[0].Changes)
	})

	t.Run("failure without a change or a user", func(t *testing.T) {
		l := &captureLogger{}
		r, _ := NewRecorder(l, nil)
		r.Record(context.Background(), Event{Action: "delete", Err: errors.New("boom")})
		e := l.got[0]
		assert.Equal(t, "failure", e.Outcome)
		assert.Empty(t, e.Changes)
		assert.Nil(t, e.ActorUserID)
	})

	t.Run("an unencodable snapshot still writes the row", func(t *testing.T) {
		l := &captureLogger{}
		r, _ := NewRecorder(l, nil)
		r.Record(userCtx, Event{Action: "update", Change: Change{After: make(chan int)}})
		require.Len(t, l.got, 1)
		assert.Equal(t, "{}", l.got[0].Changes)
	})

	t.Run("a failed write does not panic or propagate", func(t *testing.T) {
		l := &captureLogger{err: errors.New("db down")}
		r, _ := NewRecorder(l, nil)
		r.Record(userCtx, Event{Action: "update"})
		assert.Len(t, l.got, 1)
	})
}
