// Package outbound holds the deployment's outbound-connection policy (D4): what
// an operator opened beyond the default deny-list that
// security.IsDisallowedOutbound applies to every server-side fetch (JWKS,
// discovery, webhooks, IdP, SMTP, SMS). Tenants cannot change it. It is a leaf
// package so config.Init can parse it at boot without an import cycle.
package outbound

import (
	"fmt"
	"net"
	"strings"
	"sync/atomic"
)

// cloudMetadataIPs are the well-known instance-metadata and credential
// endpoints. They are never opened, whatever the operator lists.
var cloudMetadataIPs = []string{
	"169.254.169.254", // AWS, GCP, Azure, DigitalOcean, OpenStack, Oracle
	"169.254.170.2",   // AWS ECS task metadata and credentials
	"169.254.170.23",  // AWS EKS Pod Identity agent
	"fd00:ec2::254",   // AWS IMDS over IPv6
	"fd00:ec2::23",    // AWS EKS Pod Identity agent over IPv6
	"100.100.100.200", // Alibaba Cloud
	"192.0.0.192",     // Oracle Cloud (legacy)
	"169.254.0.23",    // Tencent Cloud
	"169.254.42.42",   // Scaleway
}

// cloudMetadataHosts are metadata service names that resolve to the addresses above.
var cloudMetadataHosts = []string{"metadata.google.internal", "metadata.goog", "metadata.tencentyun.com", "metadata.azure.com"}

var parsedMetadataIPs = func() []net.IP {
	ips := make([]net.IP, len(cloudMetadataIPs))
	for i, s := range cloudMetadataIPs {
		ips[i] = net.ParseIP(s)
	}
	return ips
}()

// IsCloudMetadata reports whether ip is a cloud instance-metadata endpoint.
func IsCloudMetadata(ip net.IP) bool {
	for _, m := range parsedMetadataIPs {
		if m.Equal(ip) {
			return true
		}
	}
	return false
}

// Policy is what the operator opened. The zero value opens nothing.
type Policy struct {
	allowLoopback bool
	nets          []*net.IPNet
	hosts         []string // lower-case; "*.example.com" matches every subdomain
}

var current atomic.Pointer[Policy]

// Configure parses and installs the process-wide policy; config.Init calls it,
// so an invalid entry fails boot.
func Configure(appEnv, cidrs, hosts string) error {
	p, err := Parse(appEnv, cidrs, hosts)
	if err != nil {
		return err
	}
	current.Store(p)
	return nil
}

// Current returns the installed policy, or the empty one before Configure.
func Current() *Policy {
	if p := current.Load(); p != nil {
		return p
	}
	return &Policy{}
}

// Parse builds a policy from OUTBOUND_ALLOWED_CIDRS and OUTBOUND_ALLOWED_HOSTS
// (comma lists). Development opens loopback. A CIDR that contains a cloud
// metadata address, a metadata host name, or a malformed entry is an error.
func Parse(appEnv, cidrs, hosts string) (*Policy, error) {
	p := &Policy{allowLoopback: appEnv == "development"}
	for entry := range strings.SplitSeq(cidrs, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		n, err := parseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("OUTBOUND_ALLOWED_CIDRS: invalid entry %q: %w", entry, err)
		}
		for _, m := range parsedMetadataIPs {
			if n.Contains(m) {
				return nil, fmt.Errorf("OUTBOUND_ALLOWED_CIDRS: %q contains the cloud metadata address %s, which can never be allowed", entry, m)
			}
		}
		p.nets = append(p.nets, n)
	}
	for entry := range strings.SplitSeq(hosts, ",") {
		entry = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(entry), "."))
		if entry == "" {
			continue
		}
		if err := validHostPattern(entry); err != nil {
			return nil, fmt.Errorf("OUTBOUND_ALLOWED_HOSTS: invalid entry %q: %w", entry, err)
		}
		for _, m := range cloudMetadataHosts {
			if entry == m || (strings.HasPrefix(entry, "*.") && strings.HasSuffix(m, entry[1:])) {
				return nil, fmt.Errorf("OUTBOUND_ALLOWED_HOSTS: %q names a cloud metadata service, which can never be allowed", entry)
			}
		}
		p.hosts = append(p.hosts, entry)
	}
	return p, nil
}

// Opens reports whether the operator opened a connection to ip (reached as
// host, which may be empty) despite the default deny-list. Never for a cloud
// metadata, unspecified or multicast address.
func (p *Policy) Opens(host string, ip net.IP) bool {
	if ip == nil || IsCloudMetadata(ip) || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	if p.allowLoopback && ip.IsLoopback() {
		return true
	}
	for _, n := range p.nets {
		if n.Contains(ip) {
			return true
		}
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	for _, h := range p.hosts {
		if h == host || (strings.HasPrefix(h, "*.") && strings.HasSuffix(host, h[1:])) {
			return true
		}
	}
	return false
}

// parseCIDR accepts a CIDR or a bare IP (a single-host network).
func parseCIDR(s string) (*net.IPNet, error) {
	if !strings.Contains(s, "/") {
		ip := net.ParseIP(s)
		if ip == nil {
			return nil, fmt.Errorf("not an IP address or CIDR")
		}
		bits := 128
		if v4 := ip.To4(); v4 != nil {
			ip, bits = v4, 32
		}
		return &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}, nil
	}
	_, n, err := net.ParseCIDR(s)
	return n, err
}

// validHostPattern accepts a DNS name, optionally with a leading "*." label.
// IP literals belong in OUTBOUND_ALLOWED_CIDRS.
func validHostPattern(s string) error {
	if net.ParseIP(s) != nil {
		return fmt.Errorf("an IP address; list it in OUTBOUND_ALLOWED_CIDRS")
	}
	name := strings.TrimPrefix(s, "*.")
	if name == "" || len(name) > 253 {
		return fmt.Errorf("not a host name")
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("not a host name")
		}
		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return fmt.Errorf("not a host name")
			}
		}
	}
	return nil
}
