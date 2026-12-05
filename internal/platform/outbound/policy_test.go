package outbound

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	t.Run("valid lists", func(t *testing.T) {
		p, err := Parse("production", " 10.20.0.0/16, 192.168.1.5 ,fd12:3456::/48,", "mail.internal.example, *.corp.example.,")
		require.NoError(t, err)
		assert.Len(t, p.nets, 3)
		assert.Equal(t, []string{"mail.internal.example", "*.corp.example"}, p.hosts)
		assert.False(t, p.allowLoopback)
	})
	t.Run("empty lists open nothing", func(t *testing.T) {
		p, err := Parse("production", "", "")
		require.NoError(t, err)
		assert.False(t, p.Opens("", net.ParseIP("10.0.0.1")))
	})
	t.Run("development opens loopback", func(t *testing.T) {
		p, err := Parse("development", "", "")
		require.NoError(t, err)
		assert.True(t, p.Opens("", net.ParseIP("127.0.0.1")))
		assert.True(t, p.Opens("", net.ParseIP("::1")))
		assert.False(t, p.Opens("", net.ParseIP("10.0.0.1")), "development opens loopback only")
	})

	invalid := map[string][2]string{
		"bad CIDR":                 {"10.0.0.0/33", ""},
		"not an IP":                {"mail.example", ""},
		"host with a port":         {"", "mail.example:25"},
		"host with a path":         {"", "mail.example/x"},
		"IP literal as a host":     {"", "10.0.0.5"},
		"bad label":                {"", "-bad.example"},
		"bare wildcard":            {"", "*."},
		"metadata IP":              {"169.254.169.254", ""},
		"CIDR holding metadata":    {"169.254.0.0/16", ""},
		"every IPv4 address":       {"0.0.0.0/0", ""},
		"AWS IPv6 metadata":        {"fd00:ec2::/64", ""},
		"every IPv6 address":       {"::/0", ""},
		"Alibaba metadata":         {"100.64.0.0/10", ""},
		"metadata host name":       {"", "metadata.google.internal"},
		"wildcard over a metadata": {"", "*.google.internal"},
	}
	for name, in := range invalid {
		t.Run("refuses "+name, func(t *testing.T) {
			_, err := Parse("production", in[0], in[1])
			require.Error(t, err)
		})
	}
}

func TestPolicyOpens(t *testing.T) {
	p, err := Parse("production", "10.20.0.0/16", "mail.internal.example,*.corp.example")
	require.NoError(t, err)

	assert.True(t, p.Opens("", net.ParseIP("10.20.3.4")), "listed CIDR")
	assert.True(t, p.Opens("relay", net.ParseIP("::ffff:10.20.3.4")), "IPv4-mapped form of a listed address")
	assert.False(t, p.Opens("", net.ParseIP("10.21.0.1")), "outside the CIDR")
	assert.True(t, p.Opens("MAIL.internal.example.", net.ParseIP("10.9.9.9")), "listed host, any case, trailing dot")
	assert.True(t, p.Opens("smtp.corp.example", net.ParseIP("192.168.0.7")), "wildcard subdomain")
	assert.False(t, p.Opens("corp.example", net.ParseIP("192.168.0.7")), "the wildcard does not match its apex")
	assert.False(t, p.Opens("evilcorp.example", net.ParseIP("192.168.0.7")), "suffix without a dot boundary")
	assert.False(t, p.Opens("other.example", net.ParseIP("192.168.0.7")))
	assert.False(t, p.Opens("", net.ParseIP("127.0.0.1")), "production does not open loopback")

	// A listed host never opens a metadata, unspecified or multicast address.
	for _, ip := range []string{"169.254.169.254", "fd00:ec2::254", "100.100.100.200", "0.0.0.0", "::", "224.0.0.1"} {
		assert.False(t, p.Opens("mail.internal.example", net.ParseIP(ip)), ip)
	}
}

func TestConfigure(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	require.Error(t, Configure("production", "169.254.169.254/32", ""))
	assert.False(t, Current().Opens("", net.ParseIP("10.0.0.1")), "a refused config installs nothing")

	require.NoError(t, Configure("production", "10.0.0.0/8", ""))
	assert.True(t, Current().Opens("", net.ParseIP("10.0.0.1")))
}
