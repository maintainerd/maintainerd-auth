package oauth

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-022: the jwks_uri fetch shares the outbound block-list, so the IPv6 forms
// that reach the host or an internal IPv4 address are refused before dialling.
func TestClientJWKSDialRefusesSpecialIPv6(t *testing.T) {
	for _, addr := range []string{"[::]:443", "[64:ff9b::a00:1]:443", "[2002:a00:1::1]:443", "0.1.2.3:443"} {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			_, err := clientJWKSResolveAndValidate(ctx, "tcp", addr)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "restricted")
		})
	}
}

func TestClientJWKSClientIgnoresProxyEnvironment(t *testing.T) {
	assert.Nil(t, newClientJWKSHTTPClient().Transport.(*http.Transport).Proxy)
}
