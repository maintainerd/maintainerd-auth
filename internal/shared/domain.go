package shared

import (
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// SameRegistrableDomain reports whether two hosts belong to the same
// registrable domain (eTLD+1): would the browser share a cookie between them?
// Hosts or full URLs are accepted; scheme, port, path, userinfo, case and a
// trailing dot are ignored. It gates a privilege boundary, so it fails closed:
// an empty or unparseable host, a bare public suffix, or a differing IP literal
// never matches, and multi-label suffixes (co.uk, github.io) come from the
// public suffix list. See docs/adr/0001-first-party-clients-by-registrable-domain.md.
func SameRegistrableDomain(a string, b string) bool {
	hostA := registrableDomain(a)
	if hostA == "" {
		return false
	}
	return hostA == registrableDomain(b)
}

// registrableDomain normalizes a host or URL to its eTLD+1, or "" when it has
// none or cannot be determined.
func registrableDomain(value string) string {
	host := normalizeSiteHost(value)
	if host == "" {
		return ""
	}

	// An IP has no registrable domain; compare it as itself.
	if ip := net.ParseIP(host); ip != nil {
		return host
	}

	// A host that IS an ICANN-managed public suffix ("com", "co.uk") has no
	// registrable domain. Returning it would make every client under that suffix
	// share a "site", so it matches nothing.
	if suffix, icann := publicsuffix.PublicSuffix(host); icann && suffix == host {
		return ""
	}

	// A single-label host that is not an ICANN suffix — "localhost", a Docker
	// service name, a bare ".local" label — has no registrable domain either, but
	// it is a legitimate same-site value in development, so compare it literally.
	// Two such hosts match only when they are the same string, which is the same
	// answer an exact comparison would give.
	if !strings.Contains(host, ".") {
		return host
	}

	etldPlusOne, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		// The host is itself a public suffix, or is otherwise not a registrable
		// name. Either way there is no site to share, so it matches nothing.
		return ""
	}
	return etldPlusOne
}

// normalizeSiteHost extracts a comparable hostname from a bare host or a full
// URL.
//
// Distinct from this package's normalizeHost, which is lenient by design (it
// salvages a host from a configured base URL). This one gates a privilege
// boundary, so a value it cannot read cleanly is rejected rather than trimmed
// into something that compares equal to a host the caller never named.
func normalizeSiteHost(value string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}

	// url.Parse only populates Host when a scheme is present; a bare
	// "console.example.com" parses as a path. Both shapes are stored in
	// clients.domain, so both have to work.
	if strings.Contains(v, "://") {
		parsed, err := url.Parse(v)
		if err != nil || parsed.Host == "" {
			return ""
		}
		v = parsed.Host
	}

	// Strip a port. SplitHostPort errors when there is none, which is fine.
	if host, _, err := net.SplitHostPort(v); err == nil {
		v = host
	}

	// A trailing dot denotes the DNS root and does not change the site.
	v = strings.TrimSuffix(v, ".")

	// Hostnames are case-insensitive; cookies are matched case-insensitively.
	v = strings.ToLower(v)

	// Reject anything still carrying URL structure: a value like
	// "example.com/path" or "user@example.com" is not a host, and silently
	// keeping the prefix would compare the wrong string.
	if strings.ContainsAny(v, "/@?#") {
		return ""
	}
	return v
}
