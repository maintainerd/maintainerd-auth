package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-006 case 1: the jwks_uri fetch is reachable from the unauthenticated token
// endpoint, so its dial-time guard is exercised directly. Loopback is allowed
// here on purpose (local-dev jwks_uri); every internal / metadata range is not.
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
