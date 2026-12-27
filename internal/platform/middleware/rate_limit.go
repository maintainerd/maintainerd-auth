package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/telemetry"
	"github.com/redis/go-redis/v9"
)

// Middleware is the common HTTP middleware shape used across the project.
type Middleware func(http.Handler) http.Handler

// RequestRateLimitConfig is the decoded tenant_settings.rate_limit_config policy.
type RequestRateLimitConfig struct {
	Enabled           bool
	RequestsPerWindow int
	WindowDuration    time.Duration
	PerIP             bool
	ExemptIPs         []string
	EndpointOverrides map[string]int
}

// TenantRateLimitReader reads a tenant's stored rate_limit_config.
type TenantRateLimitReader interface {
	GetRateLimitConfig(ctx context.Context, tenantID int64) (map[string]any, error)
}

const tenantRateLimitConfigCacheTTL = 5 * time.Second

var rateLimitHitScript = redis.NewScript(`
local ttl = tonumber(ARGV[1])
local counts = {}
for i, key in ipairs(KEYS) do
	local count = redis.call("INCR", key)
	if count == 1 then
		redis.call("PEXPIRE", key, ttl)
	end
	counts[i] = count
end
return counts
`)

// OptionalMiddleware chains all supplied middleware, or returns a pass-through
// middleware when none is supplied. It lets route packages accept optional
// cross-cutting middleware without repeating nil checks in every route group.
func OptionalMiddleware(mws ...Middleware) Middleware {
	return func(next http.Handler) http.Handler {
		handler := next
		for i := len(mws) - 1; i >= 0; i-- {
			if mws[i] != nil {
				handler = mws[i](handler)
			}
		}
		return handler
	}
}

// IPRateLimitMiddleware limits requests per client and route pattern within a
// sliding window: each route it is mounted on (r.With) gets its own budget.
// Responses exceeding the limit receive 429 Too Many Requests with a Retry-After header.
// A nil rdb disables rate limiting (useful in tests and local dev without Redis).
func IPRateLimitMiddleware(rdb *redis.Client, limit int, window time.Duration) func(http.Handler) http.Handler {
	return ipRateLimit(rdb, limit, window, true)
}

// ClientRateLimitMiddleware limits requests per client across every path: one
// ceiling per client however many routes or 404 paths it spreads over (PLT-011).
// exemptPaths (exact paths) skip it: they carry a dedicated limiter of their own
// (the per-client token and introspection buckets, OAU-008/TOK-007).
func ClientRateLimitMiddleware(rdb *redis.Client, limit int, window time.Duration, exemptPaths ...string) func(http.Handler) http.Handler {
	return ipRateLimit(rdb, limit, window, false, exemptPaths...)
}

func ipRateLimit(rdb *redis.Client, limit int, window time.Duration, perRoute bool, exemptPaths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb == nil || slices.Contains(exemptPaths, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			ip := extractClientIP(r)
			count, ok := recordRateLimitHit(context.WithoutCancel(r.Context()), rdb, ipRateLimitKey(r, ip, perRoute), window)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}

			if count > limit {
				refuseAddress(w, r, ip, "ip_rate_limited", fmt.Sprintf("IP exceeded %d req/%v limit", limit, window), int(window.Seconds()))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// refuseAddress records a refusal for one address and answers 429.
func refuseAddress(w http.ResponseWriter, r *http.Request, ip, event, details string, retryAfter int) {
	security.LogSecurityEvent(r.Context(), security.SecurityEvent{
		EventType: event,
		ClientIP:  ip,
		Endpoint:  r.URL.Path,
		Method:    r.Method,
		Timestamp: time.Now(),
		Details:   details,
		Severity:  "HIGH",
	})
	telemetry.RecordSecurityDenial(r.Context(), telemetry.DenialRateLimit)
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	writeRateLimited(w, r)
}

// oauthProtocolPaths are the endpoints OAuth client libraries call directly;
// they parse RFC 6749 §5.2 errors, not the app envelope (OAU-015).
var oauthProtocolPaths = []string{
	"/oauth/token", "/oauth/revoke", "/oauth/introspect", "/oauth/par",
	"/oauth/device_authorization", "/oauth/ciba", "/oauth/register", "/oauth/userinfo",
}

// writeRateLimited answers 429 (Retry-After is already set). Protocol endpoints
// get the OAuth error shape with the registered retryable code
// temporarily_unavailable; everything else keeps the app envelope.
func writeRateLimited(w http.ResponseWriter, r *http.Request) {
	for _, p := range oauthProtocolPaths {
		if strings.HasSuffix(r.URL.Path, p) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error":             "temporarily_unavailable",
				"error_description": "rate limit exceeded; retry after the Retry-After interval",
			})
			return
		}
	}
	resp.Error(w, http.StatusTooManyRequests, "rate limit exceeded — try again later")
}

// ipRateLimitKey is the limiter key for a client (PLT-011). The raw path used
// to be part of it, so every distinct path (404s included) had its own budget
// and an attacker created one Redis key per request. Now it is the client alone
// or, per route, the client and the chi route pattern (never the raw path).
// IPv6 clients are bucketed by /64, the smallest common allocation, so one
// subscriber cannot rotate through 2^64 budgets.
func ipRateLimitKey(r *http.Request, ip string, perRoute bool) string {
	client := ip
	if parsed := net.ParseIP(ip); parsed != nil && parsed.To4() == nil {
		client = parsed.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}
	if perRoute {
		if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
			return "rl:ip:" + client + ":route:" + rc.RoutePattern()
		}
	}
	return "rl:ip:" + client
}

// TenantRequestRateLimitMiddleware applies the tenant_settings.rate_limit_config
// policy after auth middleware has populated the request AuthContext.
func TenantRequestRateLimitMiddleware(rdb *redis.Client, reader TenantRateLimitReader) func(http.Handler) http.Handler {
	configCache := newTenantRateLimitConfigCache(tenantRateLimitConfigCacheTTL)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := AuthFromRequest(r)
			if rdb == nil || reader == nil || auth.Tenant == nil || changesTenantSettings(auth.User) {
				next.ServeHTTP(w, r)
				return
			}

			cfg := configCache.get(r.Context(), reader, auth.Tenant.TenantID)
			if cfg == nil || !cfg.Enabled {
				next.ServeHTTP(w, r)
				return
			}

			ip := extractClientIP(r)
			if isExemptIP(ip, cfg.ExemptIPs) {
				next.ServeHTTP(w, r)
				return
			}

			limit := cfg.RequestsPerWindow
			pattern := routePattern(r)
			if override, ok := cfg.EndpointOverrides[pattern]; ok {
				limit = override
			} else if override, ok := cfg.EndpointOverrides[r.URL.Path]; ok {
				limit = override
			}
			if limit <= 0 {
				next.ServeHTTP(w, r)
				return
			}

			window := cfg.WindowDuration
			if window <= 0 {
				window = time.Minute
			}

			keys := tenantRateLimitKeys(auth, ip, pattern, cfg)
			counts, ok := recordRateLimitHits(context.WithoutCancel(r.Context()), rdb, keys, window)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			for _, count := range counts {
				if count > limit {
					writeTenantRateLimited(w, r, ip, "tenant_rate_limited", fmt.Sprintf(
						"tenant %d exceeded %d req/%v limit", auth.Tenant.TenantID, limit, window), window)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// ManagementTenantRateLimitMiddleware is the platform's own ceiling on one
// tenant's traffic to each management route (MTN-019). The tenant's
// rate_limit_config is tenant-editable (it can be disabled, or IPs exempted),
// so it cannot also be what protects the shared API from a noisy tenant. This
// limit comes from the deployment's env, applies whatever the tenant set, and
// counts per tenant and route pattern, so walking resource UUIDs does not buy
// fresh budgets. It runs after UserContextMiddleware (it needs the tenant). A
// nil rdb or perMinute <= 0 disables it; a Redis error fails open, as the tenant
// limiter does.
func ManagementTenantRateLimitMiddleware(rdb *redis.Client, perMinute int) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := AuthFromRequest(r)
			if rdb == nil || perMinute <= 0 || auth.Tenant == nil {
				next.ServeHTTP(w, r)
				return
			}
			key := fmt.Sprintf("rl:platform:tenant:%d:route:%s", auth.Tenant.TenantID, routePattern(r))
			if count, ok := recordRateLimitHit(context.WithoutCancel(r.Context()), rdb, key, time.Minute); ok && count > perMinute {
				writeTenantRateLimited(w, r, extractClientIP(r), "platform_tenant_rate_limited", fmt.Sprintf(
					"tenant %d exceeded the platform ceiling of %d req/min on %s", auth.Tenant.TenantID, perMinute, routePattern(r)), time.Minute)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeTenantRateLimited(w http.ResponseWriter, r *http.Request, ip, eventType, details string, window time.Duration) {
	security.LogSecurityEvent(r.Context(), security.SecurityEvent{
		EventType: eventType,
		ClientIP:  ip,
		Endpoint:  r.URL.Path,
		Method:    r.Method,
		Timestamp: time.Now(),
		Details:   details,
		Severity:  "HIGH",
	})
	telemetry.RecordSecurityDenial(r.Context(), telemetry.DenialRateLimit)
	// Rounded up: a window with 300 ms left must not advertise "retry after 0".
	w.Header().Set("Retry-After", strconv.Itoa(int((window+time.Second-1)/time.Second)))
	writeRateLimited(w, r) // OAuth-format body on protocol endpoints
}

// routePattern is the chi route pattern that serves r, such as
// /api/v1/users/{user_uuid}, never the raw path: keyed on the raw path, every
// resource UUID got its own budget and its own Redis key (MTN-019). Middleware
// inside a subrouter has only seen the mount prefix so far, so the full pattern
// is looked up from the root router. An unmatched request shares one bucket.
func routePattern(r *http.Request) string {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		return "unmatched"
	}
	if rctx.Routes != nil {
		if p := rctx.Routes.Find(chi.NewRouteContext(), r.Method, r.URL.Path); p != "" {
			return p
		}
	}
	if p := rctx.RoutePattern(); p != "" {
		return p
	}
	return "unmatched"
}

func recordRateLimitHit(ctx context.Context, rdb *redis.Client, key string, window time.Duration) (int, bool) {
	counts, ok := recordRateLimitHits(ctx, rdb, []string{key}, window)
	if !ok || len(counts) == 0 {
		return 0, ok
	}
	return counts[0], true
}

func recordRateLimitHits(ctx context.Context, rdb *redis.Client, keys []string, window time.Duration) ([]int, bool) {
	if len(keys) == 0 {
		return nil, true
	}
	ttlMillis := window.Milliseconds()
	if ttlMillis <= 0 {
		ttlMillis = int64(time.Minute / time.Millisecond)
	}
	rawCounts, err := rateLimitHitScript.Run(ctx, rdb, keys, ttlMillis).Result()
	if err != nil {
		// Redis failure → allow the request through (fail OPEN), deliberately, and
		// deliberately the opposite of the credential path.
		//
		// This limiter meters ordinary authenticated API traffic, where the cost of
		// a Redis outage failing closed is a total outage of the product for every
		// tenant — a self-inflicted denial of service far worse than the burst of
		// unmetered requests that failing open permits.
		//
		// The credential surface does NOT share this posture: login, MFA and the
		// other brute-forceable paths go through security.CheckRateLimit*, whose
		// limiterOutage fails CLOSED, because there the unmetered burst IS the
		// attack. If you are reconciling these two, reconcile them by keeping them
		// different — the asymmetry is the point, not an oversight.
		return nil, false
	}
	values, ok := rawCounts.([]interface{})
	if !ok {
		return nil, false
	}
	counts := make([]int, 0, len(values))
	for _, value := range values {
		count, ok := value.(int64)
		if !ok {
			return nil, false
		}
		counts = append(counts, int(count))
	}
	return counts, true
}

// defaultRequestsPerWindow mirrors tenant_settings rate_limit defaults. It is a
// fail-SAFE floor: a config that enables rate limiting but omits (or zeroes)
// requests_per_window must not degrade to "no limit". Tenant setting updates do
// whole-object replacement, so a partial PATCH like {"enabled":true} would
// otherwise parse to requests_per_window=0 and the middleware would treat
// limit<=0 as pass-through — an enabled limiter that limits nothing.
const defaultRequestsPerWindow = 100

func mapToRequestRateLimitConfig(cfg map[string]any) *RequestRateLimitConfig {
	rc := &RequestRateLimitConfig{}
	rc.Enabled = boolFromAny(cfg["enabled"])
	rc.RequestsPerWindow = intFromAny(cfg["requests_per_window"])
	rc.WindowDuration = time.Duration(intFromAny(cfg["window_duration_seconds"])) * time.Second
	rc.PerIP = boolFromAny(cfg["per_ip"])
	rc.ExemptIPs = stringSliceFromAny(cfg["exempt_ips"])
	rc.EndpointOverrides = intMapFromAny(cfg["endpoint_overrides"])
	// Fail safe: an enabled limiter with no positive window budget falls back to
	// the default rather than silently allowing unlimited requests.
	if rc.Enabled && rc.RequestsPerWindow <= 0 {
		rc.RequestsPerWindow = defaultRequestsPerWindow
	}
	return rc
}

func tenantRateLimitKeys(auth *authctx.AuthContext, ip, pattern string, cfg *RequestRateLimitConfig) []string {
	base := fmt.Sprintf("rl:tenant:%d", auth.Tenant.TenantID)
	if cfg.PerIP {
		return []string{fmt.Sprintf("%s:ip:%s:%s", base, ip, pattern)}
	}
	return []string{fmt.Sprintf("%s:path:%s", base, pattern)}
}

func boolFromAny(v any) bool {
	b, _ := v.(bool)
	return b
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func stringSliceFromAny(v any) []string {
	switch values := v.(type) {
	case []string:
		return values
	case []any:
		out := make([]string, 0, len(values))
		for _, value := range values {
			if s, ok := value.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func intMapFromAny(v any) map[string]int {
	values, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]int, len(values))
	for key, value := range values {
		out[key] = intFromAny(value)
	}
	return out
}

func isExemptIP(ip string, exemptIPs []string) bool {
	for _, exemptIP := range exemptIPs {
		if exemptIP == ip {
			return true
		}
	}
	return false
}

type tenantRateLimitConfigCache struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[int64]tenantRateLimitConfigCacheEntry
}

type tenantRateLimitConfigCacheEntry struct {
	config    *RequestRateLimitConfig
	expiresAt time.Time
}

func newTenantRateLimitConfigCache(ttl time.Duration) *tenantRateLimitConfigCache {
	return &tenantRateLimitConfigCache{
		ttl:     ttl,
		entries: map[int64]tenantRateLimitConfigCacheEntry{},
	}
}

func (c *tenantRateLimitConfigCache) get(ctx context.Context, reader TenantRateLimitReader, tenantID int64) *RequestRateLimitConfig {
	now := time.Now()
	c.mu.Lock()
	entry, ok := c.entries[tenantID]
	if ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.config
	}
	c.mu.Unlock()

	raw, err := reader.GetRateLimitConfig(ctx, tenantID)
	if err != nil {
		return nil
	}
	config := mapToRequestRateLimitConfig(raw)

	c.mu.Lock()
	c.entries[tenantID] = tenantRateLimitConfigCacheEntry{
		config:    config,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()

	return config
}
