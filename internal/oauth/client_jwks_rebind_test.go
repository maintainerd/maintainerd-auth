package oauth

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClientJWKSResolveAndValidate_DNSRebinding (TST-006 cases 2-3): the
// jwks_uri dial resolves once and connects to the validated answer; any unsafe
// answer in a multi-answer response refuses the dial.
func TestClientJWKSResolveAndValidate_DNSRebinding(t *testing.T) {
	var calls atomic.Int32
	answers := [][]string{{"93.184.216.34"}, {"169.254.169.254"}}
	orig := clientJWKSLookupIPAddr
	t.Cleanup(func() { clientJWKSLookupIPAddr = orig })
	clientJWKSLookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		i := min(int(calls.Add(1))-1, len(answers)-1)
		var out []net.IPAddr
		for _, s := range answers[i] {
			out = append(out, net.IPAddr{IP: net.ParseIP(s)})
		}
		return out, nil
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel() // the final dial fails at once, with its address, before any packet leaves

	_, err := clientJWKSResolveAndValidate(cancelled, "tcp", "keys.example.com:443")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "93.184.216.34:443", "the validated answer is the one dialed")
	assert.NotContains(t, err.Error(), "169.254")
	assert.Equal(t, int32(1), calls.Load(), "no second lookup between validation and connect")

	for _, multi := range [][]string{{"93.184.216.34", "10.0.0.1"}, {"169.254.169.254", "93.184.216.34"}} {
		answers, calls = [][]string{multi}, atomic.Int32{}
		_, err := clientJWKSResolveAndValidate(cancelled, "tcp", "keys.example.com:443")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "restricted address", "%v", multi)
	}
}

// TestClientJWKSHTTPClient_Redirects (TST-006 cases 4-5): every redirect hop of
// a jwks_uri fetch is re-validated.
func TestClientJWKSHTTPClient_Redirects(t *testing.T) {
	c := newClientJWKSHTTPClient()
	hop := func(raw string, via int) error {
		u, err := url.Parse(raw)
		require.NoError(t, err)
		return c.CheckRedirect(&http.Request{URL: u}, make([]*http.Request, via))
	}
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/jwks.json",
		"http://keys.example.com/jwks.json", // https -> http downgrade
	} {
		assert.Error(t, hop(target, 1), target)
	}
	assert.NoError(t, hop("https://keys.example.com/jwks.json", 1), "control: a public https hop is followed")
	assert.Error(t, hop("https://keys.example.com/jwks.json", 5), "a chain past the limit is refused")
}

// TestFetchClientJWKS_BodyLimit (TST-006 case 8): an oversized jwks_uri
// document is refused at the cap instead of being read whole, and is not
// cached.
func TestFetchClientJWKS_BodyLimit(t *testing.T) {
	var served atomic.Int64
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := strings.Repeat(" ", 64*1024)
		for i := 0; i < 64; i++ { // 4 MiB, far past the 512 KiB cap
			n, err := w.Write([]byte(chunk))
			served.Add(int64(n))
			if err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	orig := clientJWKSHTTPClient
	clientJWKSHTTPClient = srv.Client()
	t.Cleanup(func() { clientJWKSHTTPClient = orig })

	// A public-looking https name (validateClientJWKSURI refuses loopback
	// literals over https), dialed to the test server.
	u, _ := url.Parse(srv.URL)
	uri := "https://keys.example.com:" + u.Port() + "/jwks.json"
	clientJWKSHTTPClient.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, u.Host)
	}
	_, err := fetchClientJWKS(uri)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too large")
	clientJWKSCache.mu.RLock()
	_, cached := clientJWKSCache.entries[uri]
	clientJWKSCache.mu.RUnlock()
	assert.False(t, cached)
}
