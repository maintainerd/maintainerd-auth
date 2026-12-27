package middleware

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

const (
	tenantMaintenanceConfigCacheTTL = 5 * time.Second
	defaultMaintenanceMessage       = "The system is currently undergoing maintenance. Please try again later."
)

// TenantMaintenanceReader reads a tenant's stored maintenance_config.
type TenantMaintenanceReader interface {
	GetMaintenanceConfig(ctx context.Context, tenantID int64) (map[string]any, error)
}

type MaintenanceConfig struct {
	Enabled        bool
	Message        string
	ScheduledStart *time.Time
	ScheduledEnd   *time.Time
}

// TenantMaintenanceMiddleware applies tenant_settings.maintenance_config after
// auth middleware has populated the request AuthContext. Whoever may lift the
// maintenance passes: signing in to the console runs through the public API (the
// session check, the authorize step, a due second factor), and an operator
// stopped there had no way to switch it off again (TEN-033).
func TenantMaintenanceMiddleware(reader TenantMaintenanceReader) func(http.Handler) http.Handler {
	configCache := newTenantMaintenanceConfigCache(tenantMaintenanceConfigCacheTTL)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := AuthFromRequest(r)
			if reader == nil || auth.Tenant == nil || isMaintenanceExcludedPath(r.URL.Path) || changesTenantSettings(auth.User) {
				next.ServeHTTP(w, r)
				return
			}

			cfg := configCache.get(r.Context(), reader, auth.Tenant.TenantID)
			if cfg == nil || !cfg.isActive(time.Now()) {
				next.ServeHTTP(w, r)
				return
			}

			if cfg.ScheduledEnd != nil && time.Now().Before(*cfg.ScheduledEnd) {
				retryAfter := int(time.Until(*cfg.ScheduledEnd).Seconds())
				if retryAfter > 0 {
					w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				}
			}
			resp.ErrorWithCode(w, http.StatusServiceUnavailable, "maintenance_mode", cfg.Message)
		})
	}
}

// AuthEndpointMaintenanceMiddleware applies a tenant's maintenance window to the
// PRE-AUTH credential surface (login, register, password reset, SMS, magic
// link, recovery, OAuth token/PAR/device/CIBA/authorize). Without this, a tenant
// in maintenance could still authenticate and would only hit the 503 wall on the
// first authenticated call; during a DB migration the login writes themselves
// (sessions, lockout, refresh tokens) are exactly what the window means to
// freeze.
//
// The tenants checked are the ones the request authenticates against (every
// client it names) and its trusted request host (see gateTenants), so a caller
// off the tenant's subdomain is gated too (TEN-001). The operator path — the
// tenant's console client or console host — is never blocked, so an operator
// can always sign in to the console to lift maintenance. The sign-in page itself
// is on the identity host, so a request there that names the console client and
// no other is the operator path too (TEN-033). A failure to resolve
// the request's tenants fails closed.
func AuthEndpointMaintenanceMiddleware(reader TenantMaintenanceReader, resolver TenantGateResolver) func(http.Handler) http.Handler {
	configCache := newTenantMaintenanceConfigCache(tenantMaintenanceConfigCacheTTL)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if reader == nil || resolver == nil || isMaintenanceExcludedPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			r, tenants, err := gateTenants(r, resolver)
			if err != nil {
				resp.Error(w, http.StatusServiceUnavailable, "Access temporarily unavailable")
				return
			}
			for _, t := range tenants {
				if t.Console || onlyConsoleNamed(tenants, t) {
					continue
				}
				cfg := configCache.get(r.Context(), reader, t.ID)
				if cfg == nil || !cfg.isActive(time.Now()) {
					continue
				}
				if cfg.ScheduledEnd != nil && time.Now().Before(*cfg.ScheduledEnd) {
					if retryAfter := int(time.Until(*cfg.ScheduledEnd).Seconds()); retryAfter > 0 {
						w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
					}
				}
				resp.ErrorWithCode(w, http.StatusServiceUnavailable, "maintenance_mode", cfg.Message)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// changesTenantSettings reports whether user may edit the tenant's operational
// settings. The limits a tenant sets itself, maintenance and the request rate, do
// not hold for them: whoever sets one too tight must be able to sign in and undo
// it (TEN-033). The platform's own limits hold for everybody.
func changesTenantSettings(user *authctx.AuthUser) bool {
	return user != nil && UserHasPermission(user, "tenant-setting:update")
}

// onlyConsoleNamed reports whether t, named by the request host, is the tenant of
// a request whose clients are all that tenant's console. Naming the console
// beside another client opens nothing: the other one is gated on its own.
func onlyConsoleNamed(tenants []GateTenant, t GateTenant) bool {
	return t.ByHost && slices.ContainsFunc(tenants, func(o GateTenant) bool { return o.ID == t.ID && o.Console })
}

func (cfg *MaintenanceConfig) isActive(now time.Time) bool {
	if cfg == nil || !cfg.Enabled {
		return false
	}
	if cfg.ScheduledStart != nil && now.Before(*cfg.ScheduledStart) {
		return false
	}
	if cfg.ScheduledEnd != nil && !now.Before(*cfg.ScheduledEnd) {
		return false
	}
	return true
}

func mapToMaintenanceConfig(raw map[string]any) *MaintenanceConfig {
	cfg := &MaintenanceConfig{
		Enabled: boolFromAny(raw["enabled"]),
		Message: stringFromAny(raw["message"]),
	}
	if strings.TrimSpace(cfg.Message) == "" {
		cfg.Message = defaultMaintenanceMessage
	}
	cfg.ScheduledStart = timePtrFromAny(raw["scheduled_start"])
	cfg.ScheduledEnd = timePtrFromAny(raw["scheduled_end"])
	return cfg
}

func stringFromAny(v any) string {
	s, _ := v.(string)
	return s
}

func timePtrFromAny(v any) *time.Time {
	switch value := v.(type) {
	case time.Time:
		return &value
	case string:
		if strings.TrimSpace(value) == "" {
			return nil
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil
		}
		return &parsed
	default:
		return nil
	}
}

func isMaintenanceExcludedPath(path string) bool {
	switch strings.TrimRight(path, "/") {
	case "/health", "/healthz", "/ready", "/readyz", "/livez":
		return true
	default:
		return false
	}
}

type tenantMaintenanceConfigCache struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[int64]tenantMaintenanceConfigCacheEntry
}

type tenantMaintenanceConfigCacheEntry struct {
	config    *MaintenanceConfig
	expiresAt time.Time
}

func newTenantMaintenanceConfigCache(ttl time.Duration) *tenantMaintenanceConfigCache {
	return &tenantMaintenanceConfigCache{
		ttl:     ttl,
		entries: map[int64]tenantMaintenanceConfigCacheEntry{},
	}
}

func (c *tenantMaintenanceConfigCache) get(ctx context.Context, reader TenantMaintenanceReader, tenantID int64) *MaintenanceConfig {
	now := time.Now()
	c.mu.Lock()
	entry, ok := c.entries[tenantID]
	if ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.config
	}
	c.mu.Unlock()

	raw, err := reader.GetMaintenanceConfig(ctx, tenantID)
	if err != nil {
		return nil
	}
	config := mapToMaintenanceConfig(raw)

	c.mu.Lock()
	c.entries[tenantID] = tenantMaintenanceConfigCacheEntry{
		config:    config,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()

	return config
}
