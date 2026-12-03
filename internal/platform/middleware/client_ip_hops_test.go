package middleware

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// PLT-005: a VPN client inside the trusted proxy range types its own
// X-Forwarded-For. The CIDR walk skips the real (private) client entry and
// returns the typed one; the hop count does not.
func TestExtractClientIP_HopCount(t *testing.T) {
	t.Cleanup(resetTrustedProxies)
	t.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8")
	t.Setenv("TRUST_ALL_PROXIES", "")
	req := func(xff ...string) *http.Request {
		r, _ := http.NewRequest(http.MethodPost, "/login", nil)
		r.RemoteAddr = "10.0.0.2:5555" // the ingress
		for _, v := range xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		return r
	}

	t.Setenv("TRUSTED_PROXY_HOPS", "")
	resetTrustedProxies()
	assert.Equal(t, "203.0.113.9", extractClientIP(req("203.0.113.9, 10.9.0.7")), "CIDR walk: the typed address wins")

	t.Setenv("TRUSTED_PROXY_HOPS", "1")
	resetTrustedProxies()
	assert.Equal(t, "10.9.0.7", extractClientIP(req("203.0.113.9, 10.9.0.7")), "the address the ingress saw")
	assert.Equal(t, "10.9.0.7", extractClientIP(req("203.0.113.9", "10.9.0.7")), "repeated headers form one list")
	assert.Equal(t, "10.0.0.2", extractClientIP(req()), "no header: the peer")
	assert.Equal(t, "10.0.0.2", extractClientIP(req("garbage")), "malformed: the peer")

	t.Setenv("TRUSTED_PROXY_HOPS", "2")
	resetTrustedProxies()
	assert.Equal(t, "198.51.100.4", extractClientIP(req("203.0.113.9, 198.51.100.4, 10.1.1.1")), "two proxies")
	assert.Equal(t, "198.51.100.4", extractClientIP(req("198.51.100.4")), "shorter chain: leftmost")

	t.Setenv("TRUSTED_PROXY_HOPS", "1")
	resetTrustedProxies()
	untrusted := req("203.0.113.9")
	untrusted.RemoteAddr = "192.0.2.50:1234"
	assert.Equal(t, "192.0.2.50", extractClientIP(untrusted), "an untrusted peer is never asked")
}
