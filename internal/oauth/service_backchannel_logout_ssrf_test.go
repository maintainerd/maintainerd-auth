package oauth

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIsDeliverableLogoutURI (TST-006 case 11): only an absolute https URL
// with a host, or http on a loopback name for local development, is a logout
// target.
func TestIsDeliverableLogoutURI(t *testing.T) {
	for uri, want := range map[string]bool{
		"https://rp.example.com/logout":     true,
		"  https://rp.example.com/logout  ": true,
		"http://localhost:3000/logout":      true,
		"http://127.0.0.1/logout":           true,
		"http://[::1]/logout":               true,
		"http://rp.example.com/logout":      false,
		"http://169.254.169.254/latest":     false,
		"http://10.0.0.1/logout":            false,
		"file:///etc/passwd":                false,
		"javascript:alert(1)":               false,
		"https:///logout":                   false,
		"/relative/logout":                  false,
		"gopher://rp.example.com/":          false,
		"%zz":                               false,
	} {
		assert.Equal(t, want, isDeliverableLogoutURI(uri), uri)
	}
}

// TestBackchannelLogoutNotifier_DialsThroughTheGuard (TST-006 case 11): the
// wired notifier's transport is the validated, pinned dialer (no environment
// proxy), and it follows no redirect, so an https logout URI that resolves to
// the metadata service is refused at dial time.
func TestBackchannelLogoutNotifier_DialsThroughTheGuard(t *testing.T) {
	n := NewBackchannelLogoutNotifier(nil, nil, nil).(*backchannelLogoutNotifier)
	tr, ok := n.client.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, tr.Proxy, "an environment proxy would be dialled instead of the validated address")
	assert.ErrorIs(t, n.client.CheckRedirect(&http.Request{}, nil), http.ErrUseLastResponse)

	orig := clientJWKSLookupIPAddr
	t.Cleanup(func() { clientJWKSLookupIPAddr = orig })
	clientJWKSLookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}}, nil
	}
	_, err := tr.DialContext(context.Background(), "tcp", "rp.example.com:443")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "restricted address")
}
