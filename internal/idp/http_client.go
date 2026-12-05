package idp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// idpHTTPClient returns a validated, timed HTTP client for all outbound IdP
// calls (OIDC discovery, OAuth2 code exchange, token exchange, userinfo). It
// blocks connections to loopback, link-local, cloud-metadata, multicast,
// reserved, and RFC-1918 private ranges, and enforces a hard timeout so a
// slow/hostile provider cannot pin the request goroutine indefinitely.
func idpHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = resolveAndValidate
	// A proxy from HTTPS_PROXY would be dialled instead of the validated address.
	transport.Proxy = nil
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &idpValidatedTransport{
			wrapped: transport,
		},
	}
}

var idpHTTPClientFactory = idpHTTPClient

// lookupIPAddr is the DNS lookup of every IdP dial; a var so tests can play a
// rebinding or multi-answer resolver (TST-006).
var lookupIPAddr = net.DefaultResolver.LookupIPAddr

// idpValidatedTransport resolves the target hostname to its IP(s) and rejects
// any connection to a restricted address before the dial, preventing SSRF to
// internal infrastructure. The wrapped transport handles the actual connection.
type idpValidatedTransport struct {
	wrapped http.RoundTripper
}

// maxUpstreamResponseBytes caps how much is read from an upstream provider
// response (userinfo, OIDC discovery, GitHub /user/emails). These are small JSON
// documents; the cap stops a hostile or compromised upstream from returning a
// multi-gigabyte body and exhausting memory on the login/callback path. Mirrors
// the JWKS cap in internal/oauth.
const maxUpstreamResponseBytes = 1 << 20 // 1 MiB

func resolveAndValidate(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// The transport always dials host:port; a missing port means a malformed
		// target, so fail closed rather than guess.
		return nil, fmt.Errorf("idp validated transport: invalid dial address %q: %w", addr, err)
	}
	ips, err := lookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("idp validated transport: host resolution failed for %s: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("idp validated transport: no addresses resolved for %s", host)
	}
	for _, ipAddr := range ips {
		if security.IsDisallowedOutbound(host, ipAddr.IP) {
			return nil, fmt.Errorf("idp validated transport: %s resolves to a restricted address", host) // never echo the IP (TST-006)
		}
	}
	// Dial the exact IP(s) we just validated — NEVER the hostname. Handing the
	// hostname to the dialer lets it run its own second DNS lookup, so a
	// rebinding record (public IP at validation, internal IP at dial) could
	// point the connection at an address the checks above never saw. The
	// transport still derives TLS ServerName from the URL host, so certificate
	// verification is unaffected.
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var lastErr error
	for _, ipAddr := range ips {
		conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
		if derr != nil {
			lastErr = derr
			continue
		}
		return conn, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("idp validated transport: no usable address for %s", host)
	}
	return nil, lastErr
}

func (t *idpValidatedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL == nil {
		return nil, errors.New("idp validated transport: request has no URL")
	}
	host := req.URL.Hostname()
	if host == "" {
		return nil, errors.New("idp validated transport: request has empty hostname")
	}
	if strings.TrimSpace(host) != host {
		return nil, errors.New("idp validated transport: hostname is not valid")
	}
	ips, err := lookupIPAddr(req.Context(), host)
	if err != nil {
		return nil, fmt.Errorf("idp validated transport: host resolution failed for %s: %w", host, err)
	}
	for _, ipAddr := range ips {
		if security.IsDisallowedOutbound(host, ipAddr.IP) {
			return nil, fmt.Errorf("idp validated transport: %s resolves to a restricted address", host) // never echo the IP (TST-006)
		}
	}
	if t.wrapped == nil {
		return http.DefaultTransport.RoundTrip(req)
	}
	return t.wrapped.RoundTrip(req)
}
