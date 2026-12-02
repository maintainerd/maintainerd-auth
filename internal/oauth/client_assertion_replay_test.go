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

	require.NoError(t, validateAssertionClaims(assertionFor("client-a", jti), a))
	require.NoError(t, validateAssertionClaims(assertionFor("client-b", jti), b), "another client's jti must not collide")
	require.Error(t, validateAssertionClaims(assertionFor("client-a", jti), a))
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

func TestClientAssertionReplay_SharedStore(t *testing.T) {
	store := &ttlJTIStore{ttl: map[string]time.Duration{}}
	SetClientAssertionReplayStore(store)
	t.Cleanup(func() { SetClientAssertionReplayStore(nil) })

	now := time.Now()
	exp := now.Add(5*time.Minute + 30*time.Second)
	assert.True(t, rememberClientAssertion(context.Background(), 7, "j1", exp, now))
	assert.False(t, rememberClientAssertion(context.Background(), 7, "j1", exp, now), "a replay on any replica is refused")
	// Remembered for as long as the assertion is accepted, not a fixed 5 minutes.
	assert.Equal(t, exp.Add(assertionClockSkew).Sub(now), store.ttl["client_assertion:7:j1"])

	store.fail = errors.New("redis down")
	assert.False(t, rememberClientAssertion(context.Background(), 7, "j2", exp, now), "fails closed")
}

func TestClientAssertionReplay_LocalGuardCoversWholeValidity(t *testing.T) {
	now := time.Now()
	exp := now.Add(5*time.Minute + 30*time.Second)
	require.True(t, rememberClientAssertion(context.Background(), 8, "tail", exp, now))
	assert.False(t, rememberClientAssertion(context.Background(), 8, "tail", exp, now.Add(5*time.Minute+20*time.Second)))
}
