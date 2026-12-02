package security

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
)

// One block-list for every server-side fetch of a caller-chosen URL (webhook,
// federation, client jwks_uri, IdP). IAM-022 added the IPv6 tunnelling forms.
func TestIsDisallowedOutboundIP(t *testing.T) {
	tests := []struct {
		name string
		ip   string
		want bool
	}{
		{name: "loopback", ip: "127.0.0.1", want: true},
		{name: "private", ip: "10.0.0.1", want: true},
		{name: "link local unicast", ip: "169.254.1.1", want: true},
		{name: "link local multicast", ip: "224.0.0.1", want: true},
		{name: "unspecified", ip: "0.0.0.0", want: true},
		{name: "multicast", ip: "ff02::1", want: true},
		{name: "cgnat shared address space", ip: "100.64.1.1", want: true},
		{name: "ietf protocol assignment", ip: "192.0.0.1", want: true},
		{name: "benchmarking range", ip: "198.18.0.1", want: true},
		{name: "nat64 well-known prefix", ip: "64:ff9b::1", want: true},
		{name: "this-network range", ip: "0.1.2.3", want: true},
		{name: "reserved class e", ip: "240.0.0.1", want: true},
		{name: "ipv6 unspecified", ip: "::", want: true},
		{name: "ipv4-mapped loopback", ip: "::ffff:127.0.0.1", want: true},
		{name: "ipv4-compatible loopback", ip: "::127.0.0.1", want: true},
		{name: "6to4 embedding loopback", ip: "2002:7f00:1::1", want: true},
		{name: "nat64 embedding loopback", ip: "64:ff9b::7f00:1", want: true},
		{name: "public ipv6", ip: "2606:4700:4700::1111", want: false},
		{name: "public", ip: "93.184.216.34", want: false},
		{name: "public cloudflare dns", ip: "1.1.1.1", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsDisallowedOutboundIP(net.ParseIP(tt.ip)))
		})
	}
}
