package oauth

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/outbound"
)

// TST-006 case 1: the jwks_uri fetch is reachable from the unauthenticated token
// endpoint, so its dial-time guard is exercised directly. Loopback is reachable
// in development only (see the loopback test below); no internal / metadata
// range is.
func TestClientJWKSResolveAndValidate_RefusesRestrictedAddresses(t *testing.T) {
	for _, addr := range []string{
		"10.0.0.1:80", "172.16.0.1:80", "192.168.1.1:80", "100.64.0.1:80",
		"169.254.169.254:80", "[::ffff:169.254.169.254]:80",
		"[fe80::1]:80", "[fc00::1]:80", "224.0.0.1:80",
	} {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			conn, err := clientJWKSResolveAndValidate(ctx, "tcp", addr)
			if conn != nil {
				_ = conn.Close()
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "restricted address")
		})
	}
}

// TST-006 case 7 (D4): loopback is no longer a standing exception. Production
// refuses a loopback jwks_uri unless the operator lists it; development (the
// package default, see TestMain) opens it.
func TestClientJWKSResolveAndValidate_LoopbackFollowsTheOutboundPolicy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	addr := ln.Addr().String()
	dial := func() error {
		conn, err := clientJWKSResolveAndValidate(context.Background(), "tcp", addr)
		if conn != nil {
			_ = conn.Close()
		}
		return err
	}
	t.Cleanup(func() { require.NoError(t, outbound.Configure("development", "", "")) })

	require.NoError(t, outbound.Configure("production", "", ""))
	assert.ErrorContains(t, dial(), "restricted address", "production refuses loopback")
	assert.ErrorContains(t, validateClientJWKSURI("https://127.0.0.1/jwks"), "private or loopback")

	require.NoError(t, outbound.Configure("production", "127.0.0.1", ""))
	assert.NoError(t, dial(), "an operator-listed loopback is reachable")

	require.NoError(t, outbound.Configure("development", "", ""))
	assert.NoError(t, dial(), "development opens loopback")
}
