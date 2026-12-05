package federation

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

// federationHTTPClient returns a validated, timed HTTP client for outbound OIDC
// calls (issuer discovery, JWKS fetch). It blocks connections to loopback,
// link-local, cloud-metadata, multicast, reserved, and RFC-1918 private ranges,
// and enforces a hard timeout so a slow/hostile issuer cannot pin the request
// goroutine. Mirrors the SSRF protection used by the idp package.
func federationHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = federationResolveAndValidate
	// A proxy from HTTPS_PROXY would be dialled instead of the validated address,
	// and would then connect to the internal target on our behalf.
	transport.Proxy = nil
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: &federationValidatedTransport{wrapped: transport},
	}
}

var federationHTTPClientFactory = federationHTTPClient

type federationValidatedTransport struct {
	wrapped http.RoundTripper
}

// federationMaxBodyBytes caps discovery and JWKS bodies: go-oidc reads them
// with io.ReadAll, so a hostile issuer could otherwise exhaust memory.
const federationMaxBodyBytes = 1 << 20

// lookupIPAddr is the DNS lookup of every federation dial; a var so tests can
// play a rebinding or multi-answer resolver (TST-006).
var lookupIPAddr = net.DefaultResolver.LookupIPAddr

func federationResolveAndValidate(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("federation validated transport: invalid dial address %q: %w", addr, err)
	}
	ips, err := lookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("federation validated transport: host resolution failed for %s: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("federation validated transport: no addresses resolved for %s", host)
	}
	for _, ipAddr := range ips {
		if security.IsDisallowedOutbound(host, ipAddr.IP) {
			return nil, fmt.Errorf("federation validated transport: %s resolves to a restricted address", host) // never echo the IP (TST-006)
		}
	}
	// Dial the validated IP(s), never the hostname, to close the DNS-rebinding
	// window between validation and connect. The transport still sets TLS
	// ServerName from the URL host, so certificate verification is unaffected.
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
		lastErr = fmt.Errorf("federation validated transport: no usable address for %s", host)
	}
	return nil, lastErr
}

func (t *federationValidatedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL == nil {
		return nil, errors.New("federation validated transport: request has no URL")
	}
	// The issuer is validated as https, but go-oidc fetches whatever jwks_uri
	// discovery advertises; an http JWKS could be swapped on-path.
	if req.URL.Scheme != "https" {
		return nil, errors.New("federation validated transport: only https is allowed")
	}
	host := req.URL.Hostname()
	if host == "" || strings.TrimSpace(host) != host {
		return nil, errors.New("federation validated transport: invalid hostname")
	}
	ips, err := lookupIPAddr(req.Context(), host)
	if err != nil {
		return nil, fmt.Errorf("federation validated transport: host resolution failed for %s: %w", host, err)
	}
	for _, ipAddr := range ips {
		if security.IsDisallowedOutbound(host, ipAddr.IP) {
			return nil, fmt.Errorf("federation validated transport: %s resolves to a restricted address", host) // never echo the IP (TST-006)
		}
	}
	wrapped := t.wrapped
	if wrapped == nil {
		wrapped = http.DefaultTransport
	}
	resp, err := wrapped.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	resp.Body = http.MaxBytesReader(nil, resp.Body, federationMaxBodyBytes)
	return resp, nil
}
