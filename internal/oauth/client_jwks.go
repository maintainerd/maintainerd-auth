package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

const (
	// clientJWKSCacheTTL bounds how stale a fetched JWKS may be. Short enough that
	// a client rotating its key recovers without operator action, long enough that
	// the token endpoint does not make an outbound request per authentication.
	clientJWKSCacheTTL = 5 * time.Minute
	// clientJWKSMaxBytes caps the response body. A jwks_uri is operator-registered
	// but still points at a third-party host, so an unbounded read is a memory
	// exhaustion primitive against the token endpoint.
	clientJWKSMaxBytes = 512 * 1024
	clientJWKSTimeout  = 5 * time.Second
	// clientJWKSMinRefetch spaces the fetches a key missing from the cached set
	// may cause: anyone can send an assertion with an unknown kid.
	clientJWKSMinRefetch = 30 * time.Second
	// clientJWKSMaxEntries bounds the cache; the entry nearest its expiry goes.
	clientJWKSMaxEntries = 1000
)

// clientJWKSLookupIPAddr is the DNS lookup of every jwks_uri dial; a var so
// tests can play a rebinding or multi-answer resolver (TST-006).
var clientJWKSLookupIPAddr = net.DefaultResolver.LookupIPAddr

// clientKeySets fetches and caches the JWKS documents behind clients' jwks_uri.
type clientKeySets struct {
	http *http.Client
	now  func() time.Time

	mu      sync.Mutex
	entries map[string]cachedClientJWKS
}

type cachedClientJWKS struct {
	raw       []byte
	expiresAt time.Time
	// checkedAt is the last fetch, or the last attempt at one for a missing key.
	checkedAt time.Time
}

func newClientKeySets() *clientKeySets {
	return &clientKeySets{http: newClientJWKSHTTPClient(), now: time.Now, entries: map[string]cachedClientJWKS{}}
}

// clientJWKSResolveAndValidate resolves the target host, rejects any restricted
// resolution, and then dials the exact validated IP — never the hostname — so a
// DNS name cannot rebind to an internal address between the check and the
// connect. The http.Transport still derives TLS ServerName from the URL host, so
// certificate verification is unaffected.
func clientJWKSResolveAndValidate(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("jwks_uri transport: invalid dial address")
	}
	ips, err := clientJWKSLookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("jwks_uri transport: host resolution failed")
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("jwks_uri transport: no addresses resolved")
	}
	for _, ipAddr := range ips {
		// The shared outbound policy: loopback only in development or when an
		// operator allow-listed it (D4, TST-006 case 7).
		if security.IsDisallowedOutbound(host, ipAddr.IP) {
			return nil, fmt.Errorf("jwks_uri resolves to a restricted address")
		}
	}
	dialer := &net.Dialer{Timeout: clientJWKSTimeout}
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
		lastErr = fmt.Errorf("jwks_uri has no usable address")
	}
	return nil, lastErr
}

func newClientJWKSHTTPClient() *http.Client {
	transport := security.NewTransport()
	transport.DialContext = clientJWKSResolveAndValidate
	// A proxy from HTTPS_PROXY would be dialled instead of the validated address.
	transport.Proxy = nil
	return &http.Client{
		Timeout:   clientJWKSTimeout,
		Transport: transport,
		// Re-validate every redirect hop: a compliant https jwks_uri must not be
		// able to bounce the fetch to http or to an IP-literal private/loopback
		// host, and must not redirect indefinitely. The transport independently
		// blocks DNS names that resolve into a restricted range on every hop.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("jwks_uri redirected too many times")
			}
			return validateClientJWKSURI(req.URL.String())
		},
	}
}

// load returns the JWKS behind a client's registered jwks_uri, from the cache
// while it is fresh.
func (s *clientKeySets) load(ctx context.Context, rawURI string) ([]byte, error) {
	uri := strings.TrimSpace(rawURI)
	if err := validateClientJWKSURI(uri); err != nil {
		return nil, err
	}
	s.mu.Lock()
	entry, ok := s.entries[uri]
	s.mu.Unlock()
	if ok && entry.expiresAt.After(s.now()) {
		return entry.raw, nil
	}
	return s.fetch(ctx, uri)
}

// refresh fetches the document again because a key was not in the cached one: a
// client that rotates its key signs with the new one at once. It reports false
// when the document was read less than clientJWKSMinRefetch ago.
func (s *clientKeySets) refresh(ctx context.Context, rawURI string) ([]byte, bool) {
	uri := strings.TrimSpace(rawURI)
	s.mu.Lock()
	entry := s.entries[uri]
	due := s.now().Sub(entry.checkedAt) >= clientJWKSMinRefetch
	if due {
		entry.checkedAt = s.now()
		s.entries[uri] = entry
	}
	s.mu.Unlock()
	if !due {
		return nil, false
	}
	raw, err := s.fetch(ctx, uri)
	return raw, err == nil
}

func (s *clientKeySets) fetch(ctx context.Context, uri string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil) //nolint:gosec // G704: the URI is validated and every hop checks its IP at dial time
	if err != nil {
		return nil, fmt.Errorf("jwks_uri is not a valid absolute URL")
	}
	resp, err := s.http.Do(req) //nolint:gosec // G704: as above
	if err != nil {
		return nil, fmt.Errorf("jwks_uri fetch failed")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("jwks_uri returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, clientJWKSMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("jwks_uri body could not be read")
	}
	if len(body) > clientJWKSMaxBytes {
		return nil, fmt.Errorf("jwks_uri document is too large")
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("jwks_uri did not return valid JSON")
	}
	s.store(uri, body)
	return body, nil
}

func (s *clientKeySets) store(uri string, raw []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if _, known := s.entries[uri]; !known && len(s.entries) >= clientJWKSMaxEntries {
		s.evict(now)
	}
	s.entries[uri] = cachedClientJWKS{raw: raw, expiresAt: now.Add(clientJWKSCacheTTL), checkedAt: now}
}

// evict drops the expired entries, or the one nearest its expiry when none is.
// The caller holds mu.
func (s *clientKeySets) evict(now time.Time) {
	oldest, dropped := "", false
	for uri, entry := range s.entries {
		if !entry.expiresAt.After(now) {
			delete(s.entries, uri)
			dropped = true
			continue
		}
		if oldest == "" || entry.expiresAt.Before(s.entries[oldest].expiresAt) {
			oldest = uri
		}
	}
	if !dropped {
		delete(s.entries, oldest)
	}
}

// validateClientJWKSURI keeps the token endpoint from being used as an SSRF
// primitive. The URI is operator-registered, but the token endpoint is
// unauthenticated up to the point this runs, so anyone who can register a client
// (or compromise the console) would otherwise be able to make this server issue
// GETs to arbitrary internal addresses and observe the outcome through the
// authentication error.
//
// https only, except loopback over http so local development still works, and
// no literal private / link-local / loopback address behind an https URL.
func validateClientJWKSURI(raw string) error {
	if raw == "" {
		return fmt.Errorf("client has no jwks_uri configured")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("jwks_uri is not a valid absolute URL")
	}

	host := u.Hostname()
	isLoopbackName := host == "localhost" || host == "127.0.0.1" || host == "::1"

	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackName {
			return fmt.Errorf("jwks_uri must use https")
		}
		return nil
	default:
		return fmt.Errorf("jwks_uri must use https")
	}

	if ip := net.ParseIP(host); ip != nil {
		if security.IsDisallowedOutbound(host, ip) {
			return fmt.Errorf("jwks_uri must not point at a private or loopback address")
		}
	}
	return nil
}
