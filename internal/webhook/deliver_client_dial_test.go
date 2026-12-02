package webhook

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-006 case 1: the dial-time check is the authoritative SSRF guard (it is
// what stops DNS rebinding), so it is exercised directly, not only the
// registration-time URL validator.
func TestPinnedSafeDialContext_RefusesRestrictedAddresses(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1:80", "[::1]:80", "0.0.0.0:80", "[::]:80",
		"10.0.0.1:80", "172.16.0.1:80", "192.168.1.1:80",
		"169.254.169.254:80", "[::ffff:169.254.169.254]:80", "[::ffff:127.0.0.1]:80",
		"[fe80::1]:80", "[fc00::1]:80", "224.0.0.1:80", "localhost:80",
	} {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			conn, err := pinnedSafeDialContext(ctx, "tcp", addr)
			if conn != nil {
				_ = conn.Close()
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "disallowed address")
		})
	}
}
