package webhook

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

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

// cancelled is a context that makes the final dial fail at once, before any
// packet leaves, with the dialed address in the error.
func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// TestPinnedSafeDialContext_DNSRebinding (TST-006 cases 2-3): the host is
// resolved once and the validated answer is the one dialed, so a resolver that
// rebinds to the metadata address on a second lookup never gets one; any
// unsafe answer in a multi-answer response refuses the whole dial.
func TestPinnedSafeDialContext_DNSRebinding(t *testing.T) {
	t.Run("rebinding after validation", func(t *testing.T) {
		dns := withDNS(t, []string{"93.184.216.34"}, []string{"169.254.169.254"})
		_, err := pinnedSafeDialContext(cancelled(), "tcp", "hooks.example.com:443")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "93.184.216.34:443", "the validated answer is the one dialed")
		assert.NotContains(t, err.Error(), "169.254")
		assert.Equal(t, int32(1), dns.calls.Load(), "no second lookup between validation and connect")
	})
	for name, answer := range map[string][]string{
		"unsafe answer last":  {"93.184.216.34", "10.0.0.1"},
		"unsafe answer first": {"169.254.169.254", "93.184.216.34"},
		"mapped metadata":     {"93.184.216.34", "::ffff:169.254.169.254"},
	} {
		t.Run(name, func(t *testing.T) {
			withDNS(t, answer)
			_, err := pinnedSafeDialContext(cancelled(), "tcp", "hooks.example.com:443")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "disallowed address")
		})
	}
}

// TestSafeDeliveryClient_Redirects (TST-006 cases 4-5): every redirect hop is
// re-validated: a hop to the metadata service or a private literal, an
// https→http downgrade and an over-long chain are refused.
func TestSafeDeliveryClient_Redirects(t *testing.T) {
	hop := func(raw string, via int) error {
		u, err := url.Parse(raw)
		require.NoError(t, err)
		req := (&http.Request{URL: u}).WithContext(context.Background())
		return SafeDeliveryClient.CheckRedirect(req, make([]*http.Request, via))
	}
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/hook",
		"https://[::ffff:127.0.0.1]/hook",
		"http://93.184.216.34/hook", // downgrade to http
	} {
		assert.Error(t, hop(target, 1), target)
	}
	assert.NoError(t, hop("https://93.184.216.34/hook", 1), "control: a public https hop is followed")
	assert.Error(t, hop("https://93.184.216.34/hook", 10), "a chain past the limit is refused")
}

// TestPinnedSafeDialContext_NumericHostForms (TST-006 case 6): decimal, hex
// and octal spellings of 127.0.0.1 are not IP literals to the URL parser, so
// they reach the resolver; whatever it makes of them, the dial never connects
// to the local host.
func TestPinnedSafeDialContext_NumericHostForms(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	for _, host := range []string{"2130706433", "0x7f.1", "017700000001", "0x7f000001", "127.1"} {
		t.Run(host, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			conn, err := pinnedSafeDialContext(ctx, "tcp", net.JoinHostPort(host, port))
			if conn != nil {
				_ = conn.Close()
			}
			assert.Error(t, err, "a numeric spelling of loopback must not connect")
		})
	}
}
