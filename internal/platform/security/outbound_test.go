package security

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/outbound"
)

// withOutboundPolicy installs a deployment policy for one test.
func withOutboundPolicy(t *testing.T, env, cidrs, hosts string) {
	t.Helper()
	require.NoError(t, outbound.Configure(env, cidrs, hosts))
	t.Cleanup(func() { require.NoError(t, outbound.Configure("", "", "")) })
}

// withResolver makes DialOutbound resolve every name to ips.
func withResolver(t *testing.T, ips ...string) {
	t.Helper()
	orig := outboundLookupIPAddr
	t.Cleanup(func() { outboundLookupIPAddr = orig })
	outboundLookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		out := make([]net.IPAddr, len(ips))
		for i, s := range ips {
			out[i] = net.IPAddr{IP: net.ParseIP(s)}
		}
		return out, nil
	}
}

// listen returns a loopback listener's port, accepting and closing connections.
func listen(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
}

// D4: the operator opens private ranges or hosts; metadata stays shut.
func TestIsDisallowedOutbound_DeploymentPolicy(t *testing.T) {
	withOutboundPolicy(t, "production", "10.20.0.0/16", "relay.internal.example")

	assert.False(t, IsDisallowedOutbound("", net.ParseIP("10.20.1.1")), "listed CIDR")
	assert.True(t, IsDisallowedOutbound("", net.ParseIP("10.21.1.1")), "unlisted private address")
	assert.False(t, IsDisallowedOutbound("relay.internal.example", net.ParseIP("192.168.4.4")), "listed host")
	assert.True(t, IsDisallowedOutbound("other.internal.example", net.ParseIP("192.168.4.4")), "unlisted host")
	assert.True(t, IsDisallowedOutbound("", net.ParseIP("127.0.0.1")), "production keeps loopback shut")
	for _, ip := range []string{"169.254.169.254", "fd00:ec2::254", "::ffff:169.254.169.254"} {
		assert.True(t, IsDisallowedOutbound("relay.internal.example", net.ParseIP(ip)), "metadata %s is never opened", ip)
	}
}

func TestIsDisallowedOutbound_DevelopmentOpensLoopbackOnly(t *testing.T) {
	withOutboundPolicy(t, "development", "", "")
	assert.False(t, IsDisallowedOutbound("", net.ParseIP("127.0.0.1")))
	assert.False(t, IsDisallowedOutbound("", net.ParseIP("::1")))
	assert.True(t, IsDisallowedOutbound("", net.ParseIP("10.0.0.1")))
	assert.True(t, IsDisallowedOutbound("", net.ParseIP("169.254.169.254")))
}

func TestDialOutbound(t *testing.T) {
	port := listen(t)
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	ctx := context.Background()

	t.Run("an allow-listed host dials its private address", func(t *testing.T) {
		// Loopback stands in for the private relay: it is the only address a
		// unit test can listen on, and production opens it only when listed.
		withOutboundPolicy(t, "production", "", "relay.internal.example")
		withResolver(t, "127.0.0.1")
		conn, err := DialOutbound(ctx, dialer, "tcp", net.JoinHostPort("relay.internal.example", port))
		require.NoError(t, err)
		_ = conn.Close()
	})
	t.Run("an unlisted host is refused before any connection", func(t *testing.T) {
		withOutboundPolicy(t, "production", "", "relay.internal.example")
		withResolver(t, "127.0.0.1")
		_, err := DialOutbound(ctx, dialer, "tcp", net.JoinHostPort("other.internal.example", port))
		require.ErrorContains(t, err, "restricted address")
		assert.NotContains(t, err.Error(), "127.0.0.1", "the error never echoes the address")
	})
	t.Run("one disallowed answer in a multi-answer response refuses the dial", func(t *testing.T) {
		withOutboundPolicy(t, "production", "", "")
		withResolver(t, "93.184.216.34", "10.0.0.1")
		_, err := DialOutbound(ctx, dialer, "tcp", net.JoinHostPort("mixed.example", port))
		require.ErrorContains(t, err, "restricted address")
	})
	t.Run("an IP literal is checked without a lookup", func(t *testing.T) {
		withOutboundPolicy(t, "production", "", "")
		_, err := DialOutbound(ctx, dialer, "tcp", net.JoinHostPort("127.0.0.1", port))
		require.ErrorContains(t, err, "restricted address")
	})
	t.Run("metadata is refused even for a listed host", func(t *testing.T) {
		withOutboundPolicy(t, "production", "10.0.0.0/8", "relay.internal.example")
		withResolver(t, "169.254.169.254")
		_, err := DialOutbound(ctx, dialer, "tcp", "relay.internal.example:80")
		require.ErrorContains(t, err, "restricted address")
	})
}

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
			assert.Equal(t, tt.want, IsDisallowedOutbound("", net.ParseIP(tt.ip)))
		})
	}
}

func TestNewTransport(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })

	clone := NewTransport()
	assert.NotSame(t, original, clone, "changing it must not change the shared default")
	assert.Positive(t, clone.TLSHandshakeTimeout)

	// Tracing libraries replace the default with their own round tripper.
	http.DefaultTransport = http.NewFileTransport(http.Dir(t.TempDir()))
	assert.Positive(t, NewTransport().TLSHandshakeTimeout)
	assert.Positive(t, NewTransport().IdleConnTimeout)
}
