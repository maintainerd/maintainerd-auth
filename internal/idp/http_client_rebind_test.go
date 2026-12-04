package idp

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scriptedDNS answers the n-th lookup with answers[n] (the last one repeats).
type scriptedDNS struct {
	answers [][]string
	calls   atomic.Int32
}

func (d *scriptedDNS) lookup(_ context.Context, _ string) ([]net.IPAddr, error) {
	i := int(d.calls.Add(1)) - 1
	if i >= len(d.answers) {
		i = len(d.answers) - 1
	}
	var out []net.IPAddr
	for _, s := range d.answers[i] {
		out = append(out, net.IPAddr{IP: net.ParseIP(s)})
	}
	return out, nil
}

func withDNS(t *testing.T, answers ...[]string) *scriptedDNS {
	t.Helper()
	d := &scriptedDNS{answers: answers}
	orig := lookupIPAddr
	lookupIPAddr = d.lookup
	t.Cleanup(func() { lookupIPAddr = orig })
	return d
}

// TestResolveAndValidate_DNSRebinding (TST-006 cases 2-3): the dial resolves
// once and connects to the validated answer; a rebinding second answer is never
// looked up, and any unsafe answer in a multi-answer response refuses the dial.
// Each hop of the round trip is checked again (redirects included, case 4).
func TestResolveAndValidate_DNSRebinding(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel() // the final dial fails at once, with its address, before any packet leaves

	t.Run("rebinding after validation", func(t *testing.T) {
		dns := withDNS(t, []string{"93.184.216.34"}, []string{"169.254.169.254"})
		_, err := resolveAndValidate(cancelled, "tcp", "idp.example.com:443")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "93.184.216.34:443")
		assert.NotContains(t, err.Error(), "169.254")
		assert.Equal(t, int32(1), dns.calls.Load())
	})
	for name, answer := range map[string][]string{
		"unsafe answer last":  {"93.184.216.34", "10.0.0.1"},
		"unsafe answer first": {"169.254.169.254", "93.184.216.34"},
		"NAT64 metadata":      {"93.184.216.34", "64:ff9b::a9fe:a9fe"},
	} {
		t.Run(name, func(t *testing.T) {
			withDNS(t, answer)
			_, err := resolveAndValidate(cancelled, "tcp", "idp.example.com:443")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "restricted address")
		})
	}

	t.Run("round trip of a hop that now resolves to metadata", func(t *testing.T) {
		withDNS(t, []string{"169.254.169.254"})
		u, _ := url.Parse("https://idp.example.com/.well-known/openid-configuration")
		_, err := (&idpValidatedTransport{wrapped: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("a restricted hop must not reach the wrapped transport")
			return nil, nil
		})}).RoundTrip(&http.Request{URL: u, Header: http.Header{}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "restricted address")
	})
}

// TestTestConnection_RefusalIsOpaque (TST-006 case 9): the admin "test
// connection" call echoes transport errors. A refused dial must not tell the
// caller which internal address a name resolves to (an internal-DNS oracle).
func TestTestConnection_RefusalIsOpaque(t *testing.T) {
	withDNS(t, []string{"10.1.2.3"})
	res, err := (&federationService{}).TestConnection(context.Background(), TestConnectionRequestDTO{DiscoveryURL: "https://idp.corp.example"})
	require.NoError(t, err)
	require.False(t, res.Success)
	require.NotEmpty(t, res.Checks)
	assert.Contains(t, res.Checks[0].Error, "restricted address")
	assert.NotContains(t, res.Checks[0].Error, "10.1.2.3", "the resolved internal address must not be echoed")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
