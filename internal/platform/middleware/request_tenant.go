package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// RequestTenant is the tenant a browser request is actually on, derived
// server-side from the request's own host — NEVER from a caller-supplied
// tenant_id. It closes the cross-tenant hole where an external app could drive a
// client_id from tenant A while the browser is on tenant B's subdomain.
type RequestTenant struct {
	// Surface is the resolved frontend surface (identity/console).
	Surface string
	// Slug is the tenant DNS label; empty for the system-tenant (bare) host.
	Slug string
	// IsSystem is true when the request host is the bare system-tenant host.
	IsSystem bool
	// OK is true when the request host matched a configured base (so Surface,
	// Slug and IsSystem are meaningful). When false the host is unrecognized and
	// callers must fall back to their existing tenant-resolution behavior.
	OK bool
}

type requestTenantKey struct{}

// ResolveRequestTenant derives the request's tenant from the request itself,
// topology-agnostically. The tenant subdomain reaches the backend differently
// per deployment:
//
//   - Cross-origin (API on its own host): the browser sends the tenant surface
//     in the Origin header.
//   - Same-origin via per-app nginx (dev and same-origin prod): there is no
//     Origin on same-origin requests, but nginx forwards the tenant host in the
//     Host header (proxy_set_header Host $host) and may also set
//     X-Forwarded-Host.
//
// It therefore tries, in order, the host from Origin, then X-Forwarded-Host,
// then Host, and returns the first that shared.ResolveTenantHost recognizes. The
// base host is org-configured; no domain label (".auth."/".console.") is ever
// hardcoded.
func ResolveRequestTenant(r *http.Request) RequestTenant {
	candidates := []string{
		hostFromOrigin(r.Header.Get("Origin")),
		r.Header.Get("X-Forwarded-Host"),
		r.Host,
	}
	for _, h := range candidates {
		if h == "" {
			continue
		}
		if surface, slug, isSystem, ok := shared.ResolveTenantHost(h); ok {
			return RequestTenant{Surface: surface, Slug: slug, IsSystem: isSystem, OK: true}
		}
	}
	return RequestTenant{}
}

// ResolveRequestTenantTrusted is ResolveRequestTenant hardened for use as a
// SECURITY decision (IP restriction on the login surface). It trusts the
// forwarded host headers (Origin, X-Forwarded-Host) ONLY when the peer is a
// trusted proxy — the same discipline extractClientIP applies to
// X-Forwarded-For. Direct-to-origin, only the real Host is honored, so an
// attacker who can reach the origin cannot spoof a different (unrestricted)
// tenant via a forged X-Forwarded-Host header. The plain ResolveRequestTenant
// stays for non-security tenant hints (e.g. branding) where a spoofed host is
// harmless.
func ResolveRequestTenantTrusted(r *http.Request) RequestTenant {
	var candidates []string
	if trustAllProxies || isTrustedProxy(remoteAddrIP(r)) {
		candidates = append(candidates, hostFromOrigin(r.Header.Get("Origin")), r.Header.Get("X-Forwarded-Host"))
	}
	candidates = append(candidates, r.Host)
	for _, h := range candidates {
		if h == "" {
			continue
		}
		if surface, slug, isSystem, ok := shared.ResolveTenantHost(h); ok {
			return RequestTenant{Surface: surface, Slug: slug, IsSystem: isSystem, OK: true}
		}
	}
	return RequestTenant{}
}

// GateTenant is one tenant whose policy a pre-auth gate (IP restriction,
// maintenance, status) enforces for a request.
type GateTenant struct {
	ID     int64
	Status string
	// Console marks the operator path: the tenant's seeded console client, or
	// the console host. Maintenance never blocks it, so an operator can always
	// reach the console to lift it. Status does (MTN-003). IP rules still apply.
	Console bool
	// ByHost is true when the request host named the tenant, not a client.
	ByHost bool
	// Client is the client that named the tenant; zero when the host did.
	Client GateClient
}

// GateClient is what the gates' read of a client also says about it, so the
// token endpoint does not read the same row again (DAT-028).
type GateClient struct {
	Identifier   string
	ID           int64
	Status       string
	DPoPRequired bool
}

// GateClientFromContext returns the client identifier the gates resolved for this
// request, with its tenant. ok is false when no gate ran or none read that client.
func GateClientFromContext(ctx context.Context, identifier string) (GateClient, int64, bool) {
	tenants, _ := ctx.Value(gateTenantsKey{}).([]GateTenant)
	for _, t := range tenants {
		if identifier != "" && t.Client.Identifier == identifier {
			return t.Client, t.ID, true
		}
	}
	return GateClient{}, 0, false
}

// TenantGateResolver maps the tenant identities a request presents to tenants.
// ok is false when the identity names no tenant. err is a lookup failure, which
// every gate treats as fail-closed.
type TenantGateResolver interface {
	ResolveTenantBySlug(ctx context.Context, slug string) (GateTenant, bool, error)
	ResolveTenantByClientID(ctx context.Context, clientID string) (GateTenant, bool, error)
}

type gateTenantsKey struct{}

// gateTenants returns every tenant whose policy governs r: the tenant of each
// client the request names, plus the tenant of the request host.
//
// The tenant a credential endpoint authenticates against comes from the
// client_id, not the host, so keying the gates on the host alone let any caller
// off the tenant's subdomain skip them (TEN-001). Handlers read the client_id
// from different places (HTTP Basic, form body, query, signed-URL query, JSON
// body), so every candidate is collected and every one is gated: whichever the
// handler uses is always among them, and naming extra clients can only add
// policy, never remove it.
//
// The result is memoised on the returned request so the next gate does not look
// it up again.
func gateTenants(r *http.Request, resolver TenantGateResolver) (*http.Request, []GateTenant, error) {
	if cached, ok := r.Context().Value(gateTenantsKey{}).([]GateTenant); ok {
		return r, cached, nil
	}
	ctx := r.Context()
	var tenants []GateTenant
	for _, id := range requestClientIDs(r) {
		t, ok, err := resolver.ResolveTenantByClientID(ctx, id)
		if err != nil {
			return r, nil, err
		}
		if ok {
			tenants = append(tenants, t)
		}
	}
	ctx = withAnonymousScope(ctx, tenants)
	if rt := ResolveRequestTenantTrusted(r); rt.OK {
		t, ok, err := resolver.ResolveTenantBySlug(ctx, rt.Slug)
		if err != nil {
			return r, nil, err
		}
		if ok {
			t.Console, t.ByHost = rt.Surface == shared.FrontendSurfaceConsole, true
			tenants = append(tenants, t)
		}
	}
	return r.WithContext(context.WithValue(ctx, gateTenantsKey{}, tenants)), tenants, nil
}

// withAnonymousScope writes the request's tenancy.Scope on the anonymous
// credential surface (R1): the tenant that owns the client it names, with no
// actor. Clients of two tenants name none, and a principal's scope written
// before the gates (federated bearer tokens) is kept. Identifier throttles key
// on it so one tenant cannot lock an address out of another (MTN-015).
func withAnonymousScope(ctx context.Context, clientTenants []GateTenant) context.Context {
	if len(clientTenants) == 0 || tenancy.FromContext(ctx) != nil {
		return ctx
	}
	for _, t := range clientTenants[1:] {
		if t.ID != clientTenants[0].ID {
			return ctx
		}
	}
	return tenancy.With(ctx, &tenancy.Scope{TenantID: clientTenants[0].ID, Status: clientTenants[0].Status})
}

// requestClientIDs collects every client_id the request carries, read the same
// way the handlers read it: HTTP Basic username, query and form values (what
// r.FormValue / PostFormValue / URL.Query see), and a JSON body's "client_id"
// (backup-code recovery). The JSON body is restored for the handler.
func requestClientIDs(r *http.Request) []string {
	var ids []string
	if id, _, ok := r.BasicAuth(); ok {
		ids = append(ids, id)
	}
	if r.Body != nil && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		if b, err := io.ReadAll(r.Body); err == nil {
			r.Body = io.NopCloser(bytes.NewReader(b))
			var body struct {
				ClientID string `json:"client_id"`
			}
			// Same decoder the handlers use, so it settles on the same value.
			if json.NewDecoder(bytes.NewReader(b)).Decode(&body) == nil {
				ids = append(ids, body.ClientID)
			}
		}
	}
	// Mirrors r.FormValue (32 MB, as net/http's default); a body that fails to
	// parse here fails in the handler too.
	_ = r.ParseMultipartForm(32 << 20) // #nosec G120 -- every plane caps the body at 1 MiB (mountCommonMiddleware)
	ids = append(ids, r.Form["client_id"]...)
	// RFC 7523 §3: a private_key_jwt client may omit client_id and name itself
	// only in the assertion's sub, which the token endpoint then uses (MTN-003).
	// Unverified is enough here: naming a client can only add policy.
	for _, a := range r.Form["client_assertion"] {
		claims := jwtlib.MapClaims{}
		// CodeQL false positive: sub only picks which tenant's gate to add; the token endpoint verifies the signature (oauth/authentication.go).
		if _, _, err := jwtlib.NewParser().ParseUnverified(a, claims); err == nil {
			sub, _ := claims["sub"].(string)
			ids = append(ids, sub)
		}
	}

	out := ids[:0]
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// hostFromOrigin extracts the host component from an Origin header value
// (scheme://host[:port]). Returns "" when the value is empty or unparseable.
func hostFromOrigin(origin string) string {
	if origin == "" {
		return ""
	}
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return u.Host
}

// WithRequestTenant stores the resolved request tenant in ctx.
func WithRequestTenant(ctx context.Context, rt RequestTenant) context.Context {
	return context.WithValue(ctx, requestTenantKey{}, rt)
}

// RequestTenantFromContext returns the request tenant stored by
// RequestTenantMiddleware. ok is false when no request tenant was stored.
func RequestTenantFromContext(ctx context.Context) (RequestTenant, bool) {
	rt, ok := ctx.Value(requestTenantKey{}).(RequestTenant)
	return rt, ok
}

// RequestTenantMiddleware resolves the request's tenant from its own host and
// stores it in the context so downstream handlers/services can make the request
// host authoritative for tenant binding. It never rejects a request; an
// unrecognized host is stored with OK=false so callers fall back to their
// existing behavior. Authorize binds clients with it, a security decision, so
// forwarded host headers count only from a trusted proxy (MTN-017).
func RequestTenantMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt := ResolveRequestTenantTrusted(r)
		next.ServeHTTP(w, r.WithContext(WithRequestTenant(r.Context(), rt)))
	})
}
