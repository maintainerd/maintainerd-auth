package security

import "net"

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

// IsDisallowedOutboundIP reports whether a server-side fetch of a URL someone
// else chose (webhook delivery, federation issuer discovery/JWKS, client
// jwks_uri, IdP calls) must refuse to connect to ip: loopback, private,
// link-local (cloud metadata), multicast, unspecified, reserved, and the IPv6
// forms that tunnel to an IPv4 address. The single list for every such fetch.
func IsDisallowedOutboundIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4 // ::ffff:a.b.c.d is a.b.c.d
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
