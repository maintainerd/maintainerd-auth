package oauth

import (
	"context"
	"errors"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-029: the assertion replay guard was keyed by jti alone, per process, and
// forgot a jti 5 minutes after first use although the assertion stayed valid
// until exp + skew.

func assertionFor(clientID, jti string) jwtlib.MapClaims {
	return jwtlib.MapClaims{
		"iss": clientID, "sub": clientID, "aud": config.AppPublicHostname, "jti": jti,
		"iat": float64(time.Now().Unix()), "exp": float64(time.Now().Add(2 * time.Minute).Unix()),
	}
}

func TestClientAssertionReplay_JTIIsPerClient(t *testing.T) {
	jti := newTestAssertionJTI()
	a := &Client{ClientID: 1, Identifier: ptr.Ptr("client-a")}
	b := &Client{ClientID: 2, Identifier: ptr.Ptr("client-b")}

	require.NoError(t, validateAssertionClaims(context.Background(), testAssertionReplay, assertionFor("client-a", jti), a))
	require.NoError(t, validateAssertionClaims(context.Background(), testAssertionReplay, assertionFor("client-b", jti), b), "another client's jti must not collide")
	require.Error(t, validateAssertionClaims(context.Background(), testAssertionReplay, assertionFor("client-a", jti), a))
}

type ttlJTIStore struct {
	ttl  map[string]time.Duration
	fail error
}

func (f *ttlJTIStore) DenyJTI(_ context.Context, jti string, ttl time.Duration) error {
	if f.fail != nil {
		return f.fail
	}
	f.ttl[jti] = ttl
	return nil
}

func (f *ttlJTIStore) IsJTIDenied(_ context.Context, jti string) (bool, error) {
	if f.fail != nil {
		return false, f.fail
	}
	_, ok := f.ttl[jti]
	return ok, nil
}

func (f *ttlJTIStore) ClaimJTI(ctx context.Context, jti string, ttl time.Duration) (bool, error) {
	if used, err := f.IsJTIDenied(ctx, jti); err != nil || used {
		return false, err
	}
	return true, f.DenyJTI(ctx, jti, ttl)
}

func TestClientAssertionReplay_SharedStore(t *testing.T) {
	store := &ttlJTIStore{ttl: map[string]time.Duration{}}
	replay := NewClientAssertionReplay(store)

	now := time.Now()
	exp := now.Add(5*time.Minute + 30*time.Second)
	assert.True(t, replay.remember(context.Background(), 7, "j1", exp, now))
	assert.False(t, replay.remember(context.Background(), 7, "j1", exp, now), "a replay on any replica is refused")
	// Remembered for as long as the assertion is accepted, not a fixed 5 minutes.
	assert.Equal(t, exp.Add(assertionClockSkew).Sub(now), store.ttl["client_assertion:7:j1"])

	store.fail = errors.New("redis down")
	assert.False(t, replay.remember(context.Background(), 7, "j2", exp, now), "fails closed")
}

func TestClientAssertionReplay_LocalGuardCoversWholeValidity(t *testing.T) {
	replay := NewClientAssertionReplay(nil)
	now := time.Now()
	exp := now.Add(5*time.Minute + 30*time.Second)
	require.True(t, replay.remember(context.Background(), 8, "tail", exp, now))
	assert.False(t, replay.remember(context.Background(), 8, "tail", exp, now.Add(5*time.Minute+20*time.Second)))
}

// ARC-003: the replay check is injected, not a package global. A service built
// without one refuses every assertion rather than accepting replays.
func TestClientAssertionReplay_UnwiredFailsClosed(t *testing.T) {
	var replay *ClientAssertionReplay
	now := time.Now()
	assert.False(t, replay.remember(context.Background(), 9, "j", now.Add(time.Minute), now))

	err := validateAssertionClaims(context.Background(), nil, assertionFor("client-c", newTestAssertionJTI()), &Client{ClientID: 9, Identifier: ptr.Ptr("client-c")})
	require.EqualError(t, err, "assertion has already been used")
}

// One replay check shared by two endpoints: a jti spent at one is spent at the other.
func TestClientAssertionReplay_SharedAcrossServices(t *testing.T) {
	replay := NewClientAssertionReplay(nil)
	client := &Client{ClientID: 10, Identifier: ptr.Ptr("client-d")}
	claims := assertionFor("client-d", newTestAssertionJTI())

	require.NoError(t, validateAssertionClaims(context.Background(), replay, claims, client))
	require.Error(t, validateAssertionClaims(context.Background(), replay, claims, client))
}

// testAssertionReplay is the replay check the package's tests share, as the
// services built in internal/app share one.
var testAssertionReplay = NewClientAssertionReplay(nil)
