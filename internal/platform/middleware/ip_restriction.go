package middleware

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
)

type IPRestriction struct {
	Type      string
	IPAddress string
}

type TenantIPRestrictionReader interface {
	GetActiveIPRestrictions(ctx context.Context, tenantID int64) ([]IPRestriction, error)
}

const ipRestrictionCacheTTL = 5 * time.Second

// TenantIPRestrictionMiddleware enforces a tenant's IP allow/deny rules on
// AUTHENTICATED routes, where auth.Tenant is already set from the session. It
// fails OPEN on a cold rule-load error (kept as-is: an authenticated user
// mid-session should not be ejected by a transient store blip; the login surface
// — see AuthEndpointIPRestrictionMiddleware — is the one that fails closed).
func TenantIPRestrictionMiddleware(reader TenantIPRestrictionReader) func(http.Handler) http.Handler {
	cache := newIPRestrictionCache()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if reader == nil {
				next.ServeHTTP(w, r)
				return
			}
			auth := AuthFromRequest(r)
			if auth == nil || auth.Tenant == nil {
				next.ServeHTTP(w, r)
				return
			}
			// ok ignored → cold error yields nil rules → allow (fail-open).
			rules, _ := cache.get(r.Context(), reader, auth.Tenant.TenantID)
			if !enforceIPRules(w, r, rules) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// AuthEndpointIPRestrictionMiddleware enforces a tenant's IP allow/deny rules on
// the PRE-AUTH credential surface (login, register, password reset, SMS login,
// magic link, recovery, and the OAuth token/PAR/device/CIBA/authorize
// endpoints). This is the primary purpose of an IP allowlist for an IAM —
// restricting WHERE users may authenticate from — which the post-auth middleware
// above cannot cover because no session (and thus no auth.Tenant) exists yet.
//
// The rules enforced are those of the tenant the request authenticates against
// (every client it names) and of its trusted request host (see gateTenants).
// The host alone is not enough: a caller off the tenant's subdomain, such as a
// script on the API host, matched no tenant and skipped the check while the
// login still ran for the client_id's tenant (TEN-001). Rules are loaded per
// tenant, so one tenant's allowlist never affects another tenant.
//
// Fail posture (product decision): a tenant whose rules cannot be loaded must
// NOT be reachable — it may have an allowlist we cannot verify. The cache serves
// the last known ruleset through transient blips (per-tenant); a cold load error
// with no cached state, or a failure to resolve the request's tenants, fails
// closed (503). A request that names no client and no tenant host has no tenant
// to scope rules to and is allowed through.
func AuthEndpointIPRestrictionMiddleware(reader TenantIPRestrictionReader, resolver TenantGateResolver) func(http.Handler) http.Handler {
	cache := newIPRestrictionCache()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if reader == nil || resolver == nil {
				next.ServeHTTP(w, r)
				return
			}

			r, tenants, err := gateTenants(r, resolver)
			if err != nil {
				slog.ErrorContext(r.Context(), "ip restriction: failing closed, could not resolve tenant",
					"path", logging.Sanitize(r.URL.Path), "error", logging.Sanitize(err.Error()))
				resp.Error(w, http.StatusServiceUnavailable, "Access temporarily unavailable")
				return
			}
			for _, t := range tenants {
				rules, loaded := cache.get(r.Context(), reader, t.ID)
				if !loaded {
					// Cold load error for an identified tenant: fail CLOSED. The tenant
					// may restrict logins to specific IPs and we cannot verify it.
					slog.ErrorContext(r.Context(), "ip restriction: failing closed, could not load rules",
						"tenant_id", t.ID, "path", logging.Sanitize(r.URL.Path))
					resp.Error(w, http.StatusServiceUnavailable, "Access temporarily unavailable")
					return
				}
				if !enforceIPRules(w, r, rules) {
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// enforceIPRules evaluates the client IP against rules, writing a 403 and
// returning false when denied. len(rules)==0 means the tenant has no policy and
// the request proceeds.
func enforceIPRules(w http.ResponseWriter, r *http.Request, rules []IPRestriction) bool {
	if len(rules) == 0 {
		return true
	}
	if !IPAllowed(extractClientIP(r), rules) {
		telemetry.RecordSecurityDenial(r.Context(), telemetry.DenialIPBlocked)
		resp.Error(w, http.StatusForbidden, "Access denied by IP restriction policy")
		return false
	}
	return true
}

// IPAllowed reports whether the rules let clientIP in: no deny rule matches it,
// and an allow rule does when there is any.
func IPAllowed(clientIP string, rules []IPRestriction) bool {
	ip := net.ParseIP(clientIP)
	if ip == nil {
		return true
	}

	var hasDeny, hasAllow bool
	for _, rule := range rules {
		match := matchIP(ip, rule.IPAddress)
		switch rule.Type {
		case "deny":
			hasDeny = true
			if match {
				return false
			}
		case "allow":
			hasAllow = true
		}
	}

	if hasDeny && !hasAllow {
		return true
	}

	if hasAllow {
		for _, rule := range rules {
			if rule.Type == "allow" && matchIP(ip, rule.IPAddress) {
				return true
			}
		}
		return false
	}

	return true
}

func matchIP(clientIP net.IP, ruleAddr string) bool {
	_, cidr, err := net.ParseCIDR(ruleAddr)
	if err == nil {
		return cidr.Contains(clientIP)
	}
	ruleIP := net.ParseIP(ruleAddr)
	if ruleIP == nil {
		return false
	}
	return clientIP.Equal(ruleIP)
}

type ipRestrictionCacheEntry struct {
	rules     []IPRestriction
	expiresAt time.Time
}

type ipRestrictionCache struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[int64]ipRestrictionCacheEntry
}

func newIPRestrictionCache() *ipRestrictionCache {
	return &ipRestrictionCache{ttl: ipRestrictionCacheTTL, entries: map[int64]ipRestrictionCacheEntry{}}
}

// get returns the tenant's active rules. loaded is false ONLY on a cold load
// error — i.e., the store errored and there is no cached entry to fall back on.
// A transient error with a cached entry serves the stale rules (fail to last
// known state) so a blip neither over-blocks a no-rules tenant nor drops a
// restricted tenant's allowlist.
func (c *ipRestrictionCache) get(ctx context.Context, reader TenantIPRestrictionReader, tenantID int64) (rules []IPRestriction, loaded bool) {
	now := time.Now()
	c.mu.Lock()
	entry, has := c.entries[tenantID]
	c.mu.Unlock()
	if has && now.Before(entry.expiresAt) {
		return entry.rules, true
	}

	fresh, err := reader.GetActiveIPRestrictions(ctx, tenantID)
	if err != nil {
		if has {
			// Serve stale through the transient error.
			return entry.rules, true
		}
		return nil, false
	}

	c.mu.Lock()
	c.entries[tenantID] = ipRestrictionCacheEntry{rules: fresh, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()
	return fresh, true
}
