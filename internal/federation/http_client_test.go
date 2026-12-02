package federation

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-022: the dial guard must refuse IPv6 forms that reach the host or an
// internal IPv4 address (unspecified, NAT64, 6to4, IPv4-compatible).
func TestFederationDialRefusesSpecialIPv6(t *testing.T) {
	for _, addr := range []string{"[::]:443", "[64:ff9b::7f00:1]:443", "[2002:7f00:1::1]:443", "[::127.0.0.1]:443", "0.1.2.3:443"} {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			_, err := federationResolveAndValidate(ctx, "tcp", addr)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "restricted")
		})
	}
}

func TestFederationClientIgnoresProxyEnvironment(t *testing.T) {
	transport := federationHTTPClient().Transport.(*federationValidatedTransport).wrapped.(*http.Transport)
	assert.Nil(t, transport.Proxy, "a proxy would be dialled instead of the validated address")
}

func TestFederationTransportRefusesHTTP(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "http://issuer.example.com/jwks", nil)
	_, err := (&federationValidatedTransport{}).RoundTrip(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "https")
}

type bigBody struct{}

func (bigBody) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("a", federationMaxBodyBytes+1)))}, nil
}

func TestFederationTransportCapsBody(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://93.184.216.34/jwks", nil)
	resp, err := (&federationValidatedTransport{wrapped: bigBody{}}).RoundTrip(req)
	require.NoError(t, err)
	_, err = io.ReadAll(resp.Body)
	assert.Error(t, err)
}
