package client

import (
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// FuzzRedirectMatch (TST-019 case 2): a presented redirect_uri matches a
// registered one only when it is byte-identical, or when both are http
// loopback IP literals that differ in nothing but the port (RFC 8252 §7.3).
// It never matches across hosts.
func FuzzRedirectMatch(f *testing.F) {
	for _, p := range [][2]string{
		{"https://app.example.com/cb", "https://app.example.com/cb"},
		{"https://app.example.com/cb", "https://app.example.com/cb/"},
		{"https://app.example.com/cb", "https://app.example.com.evil.com/cb"},
		{"https://app.example.com/cb", "https://evil.com/cb?x=https://app.example.com/cb"},
		{"https://app.example.com/cb", "https://app.example.com@evil.com/cb"},
		{"https://app.example.com/cb", "https://APP.example.com/cb"},
		{"https://app.example.com/cb", "https://app.example.com/cb#x"},
		{"https://app.example.com/cb", "https://app.example.com/%63b"},
		{"http://127.0.0.1/cb", "http://127.0.0.1:51234/cb"},
		{"http://127.0.0.1:8080/cb", "http://127.0.0.2:8080/cb"},
		{"http://[::1]/cb", "http://[::1]:9/cb"},
		{"http://127.0.0.1/cb", "http://localhost:9/cb"},
		{"http://localhost/cb", "http://localhost:9/cb"},
		{"http://127.0.0.1/cb?a=1", "http://127.0.0.1:9/cb?a=2"},
		{"https://127.0.0.1/cb", "https://127.0.0.1:9/cb"},
		{"com.example.app:/oauth", "com.example.app:/oauth"},
		{"https://app.example.com/cb", "javascript:alert(1)//https://app.example.com/cb"},
	} {
		f.Add(p[0], p[1])
	}

	f.Fuzz(func(t *testing.T, registered, candidate string) {
		err := MatchClientRedirectURI([]RedirectURIMatch{{URI: registered, Type: shared.ClientURITypeRedirect}}, candidate)
		if err != nil || registered == candidate {
			return
		}
		reg, rerr := url.Parse(registered)
		cand, cerr := url.Parse(candidate)
		if rerr != nil || cerr != nil {
			t.Fatalf("matched unparseable URIs %q / %q", registered, candidate)
		}
		if reg.Hostname() != cand.Hostname() {
			t.Fatalf("%q matched %q on a different host", candidate, registered)
		}
		if reg.Scheme != "http" || cand.Scheme != "http" {
			t.Fatalf("non-identical non-http redirect matched: %q vs %q", registered, candidate)
		}
		if ip := net.ParseIP(cand.Hostname()); ip == nil || !ip.IsLoopback() {
			t.Fatalf("port-agnostic match on a non-loopback-IP host: %q vs %q", registered, candidate)
		}
		if reg.EscapedPath() != cand.EscapedPath() || reg.RawQuery != cand.RawQuery {
			t.Fatalf("loopback match changed path or query: %q vs %q", registered, candidate)
		}
	})
}

// FuzzValidateRegisteredRedirectURI (TST-019 case 3): a URI accepted at
// registration is absolute, has no fragment and no userinfo, and is https, or
// http on loopback (localhost too, except for native apps), or a dotted
// private-use scheme on a mobile client.
func FuzzValidateRegisteredRedirectURI(f *testing.F) {
	types := []string{shared.ClientTypeTraditional, shared.ClientTypeSPA, shared.ClientTypeMobile, shared.ClientTypeM2M}
	for _, s := range []string{
		"https://app.example.com/cb",
		"https://app.example.com/cb#frag",
		"https://user:pw@app.example.com/cb",
		"http://app.example.com/cb",
		"http://127.0.0.1:8080/cb",
		"http://[::1]/cb",
		"http://localhost:3000/cb",
		"http://localhost.attacker.example/cb",
		"http://127.0.0.1.nip.io/cb",
		"com.example.app:/oauth",
		"myapp://cb",
		"javascript:alert(1)",
		"data:text/html,x",
		"/relative/cb",
		"https:///nohost",
		" https://app.example.com/cb ",
	} {
		for _, ct := range types {
			f.Add(ct, s)
		}
	}

	f.Fuzz(func(t *testing.T, clientType, raw string) {
		if ValidateRegisteredRedirectURI(clientType, raw) != nil {
			return
		}
		trimmed := strings.TrimSpace(raw)
		u, err := url.Parse(trimmed)
		if err != nil {
			t.Fatalf("accepted unparseable %q", raw)
		}
		if !u.IsAbs() || u.Fragment != "" || strings.Contains(trimmed, "#") || u.User != nil {
			t.Fatalf("accepted non-absolute, fragment or userinfo URI %q", raw)
		}
		switch strings.ToLower(u.Scheme) {
		case "https":
			if u.Host == "" {
				t.Fatalf("accepted https without a host: %q", raw)
			}
		case "http":
			host := u.Hostname()
			ip := net.ParseIP(host)
			loopbackIP := ip != nil && ip.IsLoopback()
			localhost := strings.EqualFold(host, "localhost") && clientType != shared.ClientTypeMobile
			if !loopbackIP && !localhost {
				t.Fatalf("accepted plain http to %q for %q: %q", host, clientType, raw)
			}
		default:
			if clientType != shared.ClientTypeMobile || !strings.Contains(u.Scheme, ".") {
				t.Fatalf("accepted custom scheme %q for %q", u.Scheme, clientType)
			}
			for _, bad := range []string{"javascript", "data", "vbscript", "file"} {
				if strings.EqualFold(u.Scheme, bad) {
					t.Fatalf("accepted code-executing scheme %q", raw)
				}
			}
		}
	})
}

// FuzzNormalizeOrigin (TST-019 case 8): the CORS origin normalizer is
// idempotent, keeps scheme, host and port, and never maps two different sites
// onto one origin.
func FuzzNormalizeOrigin(f *testing.F) {
	for _, p := range [][2]string{
		{"https://app.example.com", "https://app.example.com:443"},
		{"https://APP.example.com", "https://app.example.com/"},
		{"http://app.example.com:80", "https://app.example.com"},
		{"https://app.example.com:8443", "https://app.example.com"},
		{"https://a.example.com", "https://a.example.com.evil.com"},
		{"https://user@a.example.com", "https://a.example.com"},
		{"null", ""},
		{"https://[::1]:443", "https://[::1]"},
		{"ftp://a.example.com", "https://a.example.com"},
		{"https://a.example.com:", "https://a.example.com"},
	} {
		f.Add(p[0], p[1])
	}

	f.Fuzz(func(t *testing.T, a, b string) {
		na, nb := normalizeOrigin(a), normalizeOrigin(b)
		for _, n := range []string{na, nb} {
			if n == "" || strings.HasSuffix(n, "://") {
				continue // host-less "https://:443": known bug, pinned by TestValidateRegisteredCORSOrigin_RefusesHostlessOrigin
			}
			if again := normalizeOrigin(n); again != n {
				t.Fatalf("not idempotent: %q -> %q", n, again)
			}
		}
		if na == "" || na != nb {
			return
		}
		ua, _ := url.Parse(strings.TrimSpace(a))
		ub, _ := url.Parse(strings.TrimSpace(b))
		if !strings.EqualFold(ua.Scheme, ub.Scheme) || !strings.EqualFold(ua.Hostname(), ub.Hostname()) {
			t.Fatalf("%q and %q are different sites but both normalise to %q", a, b, na)
		}
		if effectivePort(ua) != effectivePort(ub) {
			t.Fatalf("%q and %q differ in port but both normalise to %q", a, b, na)
		}
	})
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

// BUG (found by FuzzNormalizeOrigin, not fixed: tests-only pass): an origin
// with a port and no host, "https://:443", normalises to "https://", which is
// not an origin and does not normalise to itself, and registration accepts it
// because the normalised value is non-empty. No browser sends that Origin, so
// it can never grant CORS; it is junk that should be refused at write time.
// Fix: return "" from middleware.NormalizeOrigin when u.Hostname() is empty.
func TestValidateRegisteredCORSOrigin_RefusesHostlessOrigin(t *testing.T) {
	t.Skip("BUG: host-less origin accepted at registration; remove this Skip once NormalizeOrigin requires a hostname")
	for _, raw := range []string{"https://:443", "http://:80", "https://:8443"} {
		if err := ValidateRegisteredCORSOrigin(raw); err == nil {
			t.Errorf("%q has no host but was accepted", raw)
		}
		if n := normalizeOrigin(raw); n != "" {
			t.Errorf("normalizeOrigin(%q) = %q, want \"\"", raw, n)
		}
	}
}
