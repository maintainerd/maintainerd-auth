package middleware

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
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

// CORSMiddleware enforces an origin allow-list drawn from three sources: the
// CORS_ALLOWED_ORIGINS env var, maintainerd's own tenant surface hosts, and the
// `cors_origin_uri` entries operators register against their OAuth clients.
// A wildcard "*" is never combined with credentials; if no origins are
// configured the header is simply not set.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		allowed := allowedOrigins()

		// TWO TIERS, and the difference between them is `Allow-Credentials`.
		//
		// FIRST-PARTY (env-configured origins + our own tenant-surface hosts) get
		// credentialed CORS: they may read cookie-authenticated responses (profile,
		// sessions, MFA state). This is required for cross-origin prod, where the
		// browser is on {tenant}.auth.<domain> and the API is on its own host.
		//
		// REGISTERED THIRD-PARTY origins (a `cors_origin_uri` on an active client)
		// get the origin reflected but NO credentials. That is deliberate and is the
		// whole reason the registry lookup can be deployment-wide: credentialed CORS
		// on a shared API host cannot be scoped to a tenant (a preflight carries
		// neither tenant host nor client_id), and a credentialed flat allow-list is a
		// cross-tenant read primitive — any tenant registering an origin could read
		// another tenant's users' cookie responses. Dropping credentials removes the
		// ambient cookie entirely, so a registered SPA can still read its own
		// BEARER-authenticated responses (all a PKCE app needs) but can ride no one's
		// session. This is the Google/Auth0 model: per-app authorized origins,
		// honored on the shared token host, bearer-only.
		switch {
		case len(allowed) == 1 && allowed[0] == "*":
			// Wildcard is only safe without credentials.
			w.Header().Set("Access-Control-Allow-Origin", "*")
		case slices.Contains(allowed, origin) || originMatchesTenantHost(origin):
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		case originIsRegisteredClient(r, origin):
			// Reflected, but NOT credentialed — see the block comment above.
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

// originMatchesTenantHost reports whether an Origin header value points at a
// tenant surface that shared.ResolveTenantHost recognizes. Only origins whose
// host is a configured base or a {tenant}.<base> subdomain are accepted, so this
// never opens CORS to arbitrary origins.
func originMatchesTenantHost(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	_, _, _, ok := shared.ResolveTenantHost(u.Host)
	return ok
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
