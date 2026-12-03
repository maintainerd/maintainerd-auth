package middleware

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// CORSOriginResolver reports whether an Origin was registered for cross-origin
// access by an active OAuth client. client.CORSOriginResolver satisfies it.
type CORSOriginResolver interface {
	IsAllowedCORSOrigin(ctx context.Context, origin string) bool
}

// registeredCORSOrigins is set once at startup. Nil is valid and simply means
// only the env var and tenant-surface hosts are consulted.
var registeredCORSOrigins CORSOriginResolver

// SetCORSOriginResolver wires the client registry into CORS decisions. Without
// it, a third-party SPA cannot call the token endpoint from its own domain no
// matter what the operator registers in the admin console — see
// client.CORSOriginResolver for why that mattered.
func SetCORSOriginResolver(resolver CORSOriginResolver) {
	registeredCORSOrigins = resolver
}

// CORSMiddleware enforces an origin allow-list drawn from two sources: the
// CORS_ALLOWED_ORIGINS env var (an operator override) and the client registry —
// each active client's `cors_origin_uri` rows plus the origins of its redirect
// URIs (see client.CORSOriginResolver). If no origins are configured the header
// is simply not set.
//
// ONE TIER, NEVER CREDENTIALED. There is no first-party branch: maintainerd's
// own console and identity apps are ordinary registered clients, and their
// browser traffic is same-origin behind the fronting proxy (each frontend host
// proxies /api/ to the backend), so they need no CORS at all — let alone a
// credentialed carve-out keyed on hostname patterns. Every cross-origin caller,
// first-party or external, earns access the same way: a client registration.
// The reflected origin carries no
// Access-Control-Allow-Credentials, so a registered SPA can read its own
// BEARER-authenticated responses (all a PKCE app needs) but can never ride a
// cookie session — which is also what makes the deployment-wide registry lookup
// safe on the shared token host (a credentialed flat allow-list would be a
// cross-tenant read primitive). This is the Google/Auth0 model: per-app
// authorized origins, honored on the shared token host, bearer-only.
func CORSMiddleware(next http.Handler) http.Handler {
	return corsMiddleware(next, true)
}

// InternalCORSMiddleware is CORSMiddleware without the client registry, for the
// internal control plane and management port. Only auth-console tokens are
// accepted there and the console reaches it same-origin, so no registered client
// origin ever needs it; reflecting every tenant's origins there was pure exposure
// (TOK-017). CORS_ALLOWED_ORIGINS still applies.
func InternalCORSMiddleware(next http.Handler) http.Handler {
	return corsMiddleware(next, false)
}

func corsMiddleware(next http.Handler, consultRegistry bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		allowed := allowedOrigins()

		switch {
		case len(allowed) == 1 && allowed[0] == "*":
			w.Header().Set("Access-Control-Allow-Origin", "*")
		case originInList(allowed, origin) || (consultRegistry && originIsRegisteredClient(r, origin)):
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		// DPoP (RFC 9449): a browser SPA sends the proof in a DPoP header and must
		// read DPoP-Nonce / WWW-Authenticate to answer a use_dpop_nonce challenge.
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, DPoP, X-CSRF-Token, X-Request-ID, X-Session-ID, X-Token-Delivery")
		w.Header().Set("Access-Control-Expose-Headers", "DPoP-Nonce, WWW-Authenticate")
		w.Header().Set("Access-Control-Max-Age", "3600")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// originInList compares in normalized form, so an env entry written as
// https://app.example.com:443 or with a trailing slash still matches the
// browser's Origin: https://app.example.com.
func originInList(list []string, origin string) bool {
	normalized := NormalizeOrigin(origin)
	return normalized != "" && slices.ContainsFunc(list, func(entry string) bool {
		return NormalizeOrigin(entry) == normalized
	})
}

// NormalizeOrigin reduces a URL to the scheme://host[:port] form a browser puts
// in the Origin header, so a value stored with a trailing slash, a path, a
// mixed-case host or an explicit default port (:443 for https, :80 for http)
// still matches. Returns "" for anything that is not an absolute http(s) URL —
// notably the literal "null" origin, which sandboxed iframes and some file://
// contexts send and which must never be allowed.
func NormalizeOrigin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "null") {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	if u.Hostname() == "" { // "https://:443" has a port but no host
		return ""
	}
	host := strings.ToLower(u.Host)
	if (scheme == "https" && u.Port() == "443") || (scheme == "http" && u.Port() == "80") {
		host = host[:len(host)-len(":"+u.Port())]
	}
	return scheme + "://" + host
}

// originIsRegisteredClient consults the client registry. Fails closed when no
// resolver is wired.
func originIsRegisteredClient(r *http.Request, origin string) bool {
	if registeredCORSOrigins == nil {
		return false
	}
	return registeredCORSOrigins.IsAllowedCORSOrigin(r.Context(), origin)
}

func allowedOrigins() []string {
	raw := config.GetEnvOrDefault("CORS_ALLOWED_ORIGINS", "")
	if raw == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
