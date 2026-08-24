package middleware

import (
	"context"
	"net/http"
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
// CORS_ALLOWED_ORIGINS env var (an operator override) and the `cors_origin_uri`
// entries operators register against their OAuth clients. If no origins are
// configured the header is simply not set.
//
// ONE TIER, NEVER CREDENTIALED. There is no first-party branch: maintainerd's
// own console and identity apps are ordinary registered clients, and their
// browser traffic is same-origin behind the fronting proxy (each frontend host
// proxies /api/ to the backend), so they need no CORS at all — let alone a
// credentialed carve-out keyed on hostname patterns. Every cross-origin caller,
// first-party or external, earns access the same way: a client registration
// with a cors_origin_uri. The reflected origin carries no
// Access-Control-Allow-Credentials, so a registered SPA can read its own
// BEARER-authenticated responses (all a PKCE app needs) but can never ride a
// cookie session — which is also what makes the deployment-wide registry lookup
// safe on the shared token host (a credentialed flat allow-list would be a
// cross-tenant read primitive). This is the Google/Auth0 model: per-app
// authorized origins, honored on the shared token host, bearer-only.
func CORSMiddleware(next http.Handler) http.Handler {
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
		case slices.Contains(allowed, origin) || originIsRegisteredClient(r, origin):
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token, X-Request-ID, X-Session-ID, X-Token-Delivery")
		w.Header().Set("Access-Control-Max-Age", "3600")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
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
