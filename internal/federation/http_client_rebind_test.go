package federation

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

// TestFederationResolveAndValidate_DNSRebinding (TST-006 cases 2-3, 5, 9):
// the workload-federation dial resolves once and connects to the validated
// answer; any unsafe answer refuses; the refusal never echoes the address; a
// non-https hop (a downgrade on redirect) is refused before any lookup.
func TestFederationResolveAndValidate_DNSRebinding(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel() // the final dial fails at once, with its address, before any packet leaves

	t.Run("rebinding after validation", func(t *testing.T) {
		dns := withDNS(t, []string{"93.184.216.34"}, []string{"169.254.169.254"})
		_, err := federationResolveAndValidate(cancelled, "tcp", "issuer.example.com:443")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "93.184.216.34:443")
		assert.NotContains(t, err.Error(), "169.254")
		assert.Equal(t, int32(1), dns.calls.Load())
	})
	for name, answer := range map[string][]string{
		"unsafe answer last":  {"93.184.216.34", "10.0.0.1"},
		"unsafe answer first": {"169.254.169.254", "93.184.216.34"},
	} {
		t.Run(name, func(t *testing.T) {
			withDNS(t, answer)
			_, err := federationResolveAndValidate(cancelled, "tcp", "issuer.example.com:443")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "restricted address")
			for _, ip := range answer {
				assert.NotContains(t, err.Error(), ip, "the refusal must not echo a resolved address")
			}
		})
	}
	t.Run("http hop is refused before resolution", func(t *testing.T) {
		dns := withDNS(t, []string{"93.184.216.34"})
		u, _ := url.Parse("http://issuer.example.com/.well-known/jwks.json")
		_, err := (&federationValidatedTransport{}).RoundTrip(&http.Request{URL: u, Header: http.Header{}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only https")
		assert.Zero(t, dns.calls.Load())
	})
}
