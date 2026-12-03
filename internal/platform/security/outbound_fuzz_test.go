package security

import (
	"net"
	"net/netip"
	"testing"
)

// FuzzSafeDial (TST-019 case 12, TST-006): every outbound fetch of a URL
// someone else chose (webhooks, federation, client jwks_uri, IdP calls) dials
// only addresses IsDisallowedOutboundIP lets through. Whatever it lets through
// must be public by an independent oracle built on net/netip, in its IPv4,
// IPv4-mapped and IPv6 spellings.
func FuzzSafeDial(f *testing.F) {
	for _, s := range []string{
		"127.0.0.1", "::1", "0.0.0.0", "::", "10.1.2.3", "172.16.0.1", "192.168.1.1", "100.64.0.1",
		"169.254.169.254", "::ffff:169.254.169.254", "::ffff:127.0.0.1", "fe80::1", "fc00::1", "ff02::1",
		"224.0.0.1", "255.255.255.255", "64:ff9b::7f00:1", "2002:7f00:1::", "2001::1", "::7f00:1",
		"8.8.8.8", "2606:4700:4700::1111", "198.18.0.1", "192.0.0.8",
	} {
		f.Add([]byte(net.ParseIP(s).To16()))
	}

	restricted := []netip.Prefix{}
	for _, c := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4",
		"::/96", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2002::/16", "fc00::/7", "fe80::/10",
		"fec0::/10", "ff00::/8",
	} {
		restricted = append(restricted, netip.MustParsePrefix(c))
	}

	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 4 && len(b) != 16 {
			return
		}
		if IsDisallowedOutboundIP(net.IP(b)) {
			return
		}
		addr, _ := netip.AddrFromSlice(b)
		addr = addr.Unmap()
		for _, p := range restricted {
			if p.Contains(addr) {
				t.Fatalf("%s (in %s) is allowed as an outbound destination", addr, p)
			}
		}
		if addr.IsLoopback() || addr.IsUnspecified() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsMulticast() {
			t.Fatalf("%s is allowed as an outbound destination", addr)
		}
	})
}
