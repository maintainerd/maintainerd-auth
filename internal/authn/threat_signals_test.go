package authn

import (
	"context"
	"testing"
	"time"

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

	user := &User{UserID: 42}
	events := &signalEvents{}
	recordLoginThreatSuccess(from("198.51.100.1", "laptop"), events, nil, 7, user, policy)
	require.Len(t, events.logged, 1)
	first := events.logged[0]
	assert.Equal(t, authevent.AuthEventTypeNewDevice, first.EventType)
	assert.Equal(t, int64(7), first.TenantID)
	assert.Equal(t, int64(42), *first.ActorUserID)
	assert.Equal(t, "198.51.100.1", first.IPAddress)
	assert.Equal(t, "laptop", *first.UserAgent)

	events.logged = nil
	recordLoginThreatSuccess(from("198.51.100.1", "laptop"), events, nil, 7, user, policy)
	assert.Empty(t, events.logged, "the same device and address raise nothing")

	recordLoginThreatSuccess(from("203.0.113.7", "laptop"), events, nil, 7, user, policy)
	require.NotEmpty(t, events.logged)
	assert.Equal(t, authevent.AuthEventTypeImpossibleTravel, events.logged[len(events.logged)-1].EventType)

	assert.NotPanics(t, func() { recordLoginThreatSuccess(from("192.0.2.1", "phone"), nil, nil, 7, user, policy) })
}

// The holder of an account is told about a sign-in from another browser or
// system, once, and not about the first one, another address or an update of
// the same browser (AUN-040).
func TestRecordLoginThreatSuccess_TellsTheHolderAboutANewDevice(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	security.InitRateLimiter(rdb)
	t.Cleanup(func() {
		security.InitRateLimiter(nil)
		_ = rdb.Close()
	})
	const (
		windows    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36"
		windowsNew = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.1.0 Safari/537.36"
		iphone     = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1"
	)
	sent := make(chan string, 8)
	notify := func(_ context.Context, tenantID int64, to, change string) {
		assert.Equal(t, int64(7), tenantID)
		sent <- to + ": " + change
	}
	on := &security.ThreatConfig{NewDeviceNotificationEnabled: true}
	verified := &User{UserID: 1, Email: "maya@example.com", IsEmailVerified: true}
	signIn := func(user *User, ip, agent string, policy *security.ThreatConfig) {
		ctx := context.WithValue(context.WithValue(context.Background(), middleware.ClientIPKey, ip), middleware.UserAgentKey, agent)
		recordLoginThreatSuccess(ctx, nil, notify, 7, user, policy)
	}
	nothing := func(why string) {
		t.Helper()
		assert.Never(t, func() bool { return len(sent) > 0 }, 50*time.Millisecond, 10*time.Millisecond, why)
	}

	signIn(verified, "198.51.100.1", windows, on)
	nothing("the first device")
	signIn(verified, "203.0.113.9", windows, on)
	nothing("another address")
	signIn(verified, "203.0.113.9", windowsNew, on)
	nothing("an update of the browser")

	signIn(verified, "203.0.113.9", iphone, on)
	select {
	case message := <-sent:
		assert.Contains(t, message, "maya@example.com: ")
		assert.Contains(t, message, "Safari on iPhone, address 203.0.113.9")
	case <-time.After(time.Second):
		t.Fatal("no notice for a new device")
	}
	signIn(verified, "203.0.113.9", iphone, on)
	nothing("the same device again")

	unverified := &User{UserID: 2, Email: "somebody@example.com"}
	signIn(unverified, "198.51.100.1", windows, on)
	signIn(unverified, "198.51.100.1", iphone, on)
	nothing("an address nobody has proved to own")

	off := &User{UserID: 3, Email: "off@example.com", IsEmailVerified: true}
	signIn(off, "198.51.100.1", windows, &security.ThreatConfig{})
	signIn(off, "198.51.100.1", iphone, &security.ThreatConfig{})
	nothing("the switch is off")
}

func TestDeviceName(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15":         "Safari on Mac",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0": "Edge on Windows",
		"Mozilla/5.0 (Linux; Android 16; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36":         "Chrome on Android",
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                        "Firefox on Linux",
		"curl/8.5.0": "an unknown browser on an unknown system",
	} {
		assert.Equal(t, want, deviceName(agent))
	}
}
