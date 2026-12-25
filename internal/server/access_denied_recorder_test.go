package server

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

type denialEvents struct {
	authevent.AuthEventService
	logged []authevent.AuthEventInput
}

func (d *denialEvents) Log(_ context.Context, in authevent.AuthEventInput) {
	d.logged = append(d.logged, in)
}

func TestAccessDeniedRecorder_WritesTheAuthzFailure(t *testing.T) {
	denied := middleware.AccessDenied{TenantID: 7, ActorUserID: 42, IP: "198.51.100.1", RequiredPermissions: []string{"user:read"}}
	events := &denialEvents{}
	accessDeniedRecorder(events)(context.Background(), denied)

	require.Len(t, events.logged, 1)
	got := events.logged[0]
	assert.Equal(t, authevent.AuthEventTypeAuthzFail, got.EventType)
	assert.Equal(t, authevent.AuthEventResultFailure, got.Result)
	assert.Equal(t, int64(7), got.TenantID)
	assert.Equal(t, int64(42), *got.ActorUserID)
	assert.Equal(t, "198.51.100.1", got.IPAddress)
	assert.Contains(t, *got.Description, "user:read")

	assert.NotPanics(t, func() { accessDeniedRecorder(nil)(context.Background(), denied) })
}
