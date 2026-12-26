package authn

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

type signalEvents struct {
	authevent.AuthEventService
	logged []authevent.AuthEventInput
}

func (s *signalEvents) Log(_ context.Context, in authevent.AuthEventInput) {
	s.logged = append(s.logged, in)
}

// Each signal a login raises becomes one auth event of the tenant, recorded by
// the login's own event service (ARC-003).
func TestRecordLoginThreatSuccess_LogsEachSignal(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	security.InitRateLimiter(rdb)
	t.Cleanup(func() {
		security.InitRateLimiter(nil)
		_ = rdb.Close()
	})
	policy := &security.ThreatConfig{NewDeviceNotificationEnabled: true, ImpossibleTravelDetectionEnabled: true}
	from := func(ip, agent string) context.Context {
		return context.WithValue(context.WithValue(context.Background(), middleware.ClientIPKey, ip), middleware.UserAgentKey, agent)
	}

	events := &signalEvents{}
	recordLoginThreatSuccess(from("198.51.100.1", "laptop"), events, 7, 42, policy)
	require.Len(t, events.logged, 1)
	first := events.logged[0]
	assert.Equal(t, authevent.AuthEventTypeNewDevice, first.EventType)
	assert.Equal(t, int64(7), first.TenantID)
	assert.Equal(t, int64(42), *first.ActorUserID)
	assert.Equal(t, "198.51.100.1", first.IPAddress)
	assert.Equal(t, "laptop", *first.UserAgent)

	events.logged = nil
	recordLoginThreatSuccess(from("198.51.100.1", "laptop"), events, 7, 42, policy)
	assert.Empty(t, events.logged, "the same device and address raise nothing")

	recordLoginThreatSuccess(from("203.0.113.7", "laptop"), events, 7, 42, policy)
	require.NotEmpty(t, events.logged)
	assert.Equal(t, authevent.AuthEventTypeImpossibleTravel, events.logged[len(events.logged)-1].EventType)

	assert.NotPanics(t, func() { recordLoginThreatSuccess(from("192.0.2.1", "phone"), nil, 7, 42, policy) })
}
