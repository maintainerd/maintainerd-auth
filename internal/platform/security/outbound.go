package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/outbound"
)

// outboundLookupIPAddr is the one DNS lookup of DialOutbound; a var so tests
// can play a rebinding or multi-answer resolver.
var outboundLookupIPAddr = net.DefaultResolver.LookupIPAddr

// DialOutbound is the pinned dial for a server-side connection: it resolves the
// host once, refuses if ANY answer is disallowed (so a multi-answer response
// cannot smuggle a private address), then dials the checked IP literals, never
// the name, so a second resolution cannot rebind it. Errors never echo the IP.
func DialOutbound(ctx context.Context, dialer *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("outbound dial: invalid address %q: %w", addr, err)
	}
	var ips []net.IP
	if literal := net.ParseIP(host); literal != nil {
		ips = []net.IP{literal}
	} else {
		resolved, rerr := outboundLookupIPAddr(ctx, host)
		if rerr != nil {
			return nil, fmt.Errorf("outbound dial: resolve %s: %w", host, rerr)
		}
		for _, a := range resolved {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("outbound dial: no addresses for %s", host)
	}
	for _, ip := range ips {
		if IsDisallowedOutbound(host, ip) {
			return nil, fmt.Errorf("outbound dial: %s resolves to a restricted address; an operator can open it with OUTBOUND_ALLOWED_HOSTS or OUTBOUND_ALLOWED_CIDRS", host)
		}
	}
	var lastErr error
	for _, ip := range ips {
		conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	return nil, errors.Join(errors.New("outbound dial: no usable address for "+host), lastErr)
}

// blockedOutboundNets are the unsafe ranges net.IP's helpers do not classify.
var blockedOutboundNets = func() []*net.IPNet {
	cidrs := []string{
		"0.0.0.0/8",      // "this network" (RFC 1122)
		"100.64.0.0/10",  // CGNAT shared space (RFC 6598)
		"192.0.0.0/24",   // IETF protocol assignments (RFC 6890)
		"198.18.0.0/15",  // benchmarking (RFC 2544)
		"240.0.0.0/4",    // reserved, incl. broadcast
		"::/96",          // IPv4-compatible (deprecated), incl. :: and ::1
		"64:ff9b::/96",   // NAT64 well-known prefix (RFC 6052)
		"64:ff9b:1::/48", // NAT64 local-use prefix (RFC 8215)
		"2001::/32",      // Teredo: embeds an IPv4 address
		"2002::/16",      // 6to4: embeds an IPv4 address
		"fec0::/10",      // site-local (deprecated)
	}
	nets := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		nets = append(nets, n)
	}
	return nets
}()

// NewTransport returns a transport with net/http's default timeouts and pool,
// for a client that sets its own dialer.
func NewTransport() *http.Transport {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		return t.Clone()
	}
	// A library replaced the default (tracing does); keep its limits.
	return &http.Transport{
		ForceAttemptHTTP2: true, MaxIdleConns: 100, IdleConnTimeout: 90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second, ExpectContinueTimeout: time.Second,
	}
}

// IsDisallowedOutboundIP is IsDisallowedOutbound for a destination known only
// by address (an IP-literal URL, or a check with no host at hand).
func IsDisallowedOutboundIP(ip net.IP) bool { return IsDisallowedOutbound("", ip) }

// IsDisallowedOutbound reports whether a server-side fetch (webhook delivery,
// federation discovery/JWKS, client jwks_uri, IdP calls, SMTP, SMS) must refuse
// to connect to ip, reached as host: loopback, private, link-local (cloud
// metadata), CGNAT, multicast, unspecified, reserved, and the IPv6 forms that
// tunnel to an IPv4 address. The single list for every such fetch. The
// deployment policy (OUTBOUND_ALLOWED_CIDRS / OUTBOUND_ALLOWED_HOSTS, loopback
// in development) may open some of it, never a cloud metadata address (D4).
func IsDisallowedOutbound(host string, ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4 // ::ffff:a.b.c.d is a.b.c.d
	}
	if outbound.Current().Opens(host, ip) {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	for _, n := range blockedOutboundNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
