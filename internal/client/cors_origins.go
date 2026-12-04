package client

import (
	"context"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// corsOriginCacheTTL bounds how long a registration change takes to take
// effect. Short enough that an operator adding an origin in the admin console
// sees it work almost immediately, long enough that the token endpoint is not
// doing a DB round trip per preflight.
const corsOriginCacheTTL = 30 * time.Second

// corsOriginMissRefreshInterval rate-limits the reload a cache MISS may trigger.
// A miss re-reads the registry because origins are registered at runtime — most
// consequentially by core's setup, which creates the console client and its
// cors_origin_uri seconds before that console's very first token exchange. With
// only the TTL, that preflight can land inside a stale window and the browser
// reports a CORS failure the server never sees. The interval keeps the re-read
// from becoming a per-request DB query for origins that are simply not
// registered: an attacker spamming preflights from an unknown origin costs at
// most one registry query per interval.
const corsOriginMissRefreshInterval = time.Second

// CORSOriginResolver answers whether an Origin is allowed for an active OAuth
// client of an active tenant, anywhere in this deployment: a registered
// `cors_origin_uri` (or legacy `origin_uri`), or the origin of one of the
// client's redirect URIs (any type except m2m). The lookup is deployment-wide
// because the shared token host has no tenant to scope by; that is safe only
// because the middleware never sends credentials for these origins, so no
// cookie is exposed across tenants. Suspended clients and tenants drop out.
// See docs/adr/0002-cors-origins-from-client-registrations-bearer-only.md.
type CORSOriginResolver struct {
	db *gorm.DB

	mu sync.RWMutex
	// cache is the deployment-wide set of registered origins (normalized). A nil
	// map means "not loaded / expired", distinct from a loaded-but-empty map.
	cache  map[string]bool
	loaded time.Time
	// lastMissRefresh is when a cache miss last triggered a reload; see
	// corsOriginMissRefreshInterval.
	lastMissRefresh time.Time
}

func NewCORSOriginResolver(db *gorm.DB) *CORSOriginResolver {
	return &CORSOriginResolver{db: db}
}

// IsAllowedCORSOrigin reports whether origin is allowed for a currently-active
// client of an active tenant, anywhere in this deployment (see the type doc).
// Fails CLOSED: an unparseable origin or any lookup error denies.
//
// The ctx is accepted for the DB call only; the decision is NOT scoped to the
// request's tenant — see the type doc for why that is both necessary (the shared
// API host carries no tenant) and safe (the caller emits no credentials for a
// registered origin).
func (r *CORSOriginResolver) IsAllowedCORSOrigin(ctx context.Context, origin string) bool {
	normalized := normalizeOrigin(origin)
	if normalized == "" || r == nil || r.db == nil {
		return false
	}
	if set, fresh := r.cached(); fresh {
		if set[normalized] {
			return true
		}
		// A miss on a fresh cache may just mean the origin was registered after
		// the last load (setup and operators add clients at runtime). Re-read the
		// registry — rate-limited — so a registration is honored on the first
		// preflight that asks for it, not up to a TTL later.
		if !r.allowMissRefresh() {
			return false
		}
	}
	return r.refresh(ctx)[normalized]
}

// allowMissRefresh reports whether a cache miss may trigger a registry reload
// now, and claims the slot when it may. At most one miss-driven reload per
// corsOriginMissRefreshInterval, deployment-wide per instance.
func (r *CORSOriginResolver) allowMissRefresh() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Since(r.lastMissRefresh) < corsOriginMissRefreshInterval {
		return false
	}
	r.lastMissRefresh = time.Now()
	return true
}

func (r *CORSOriginResolver) cached() (map[string]bool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.cache == nil || time.Since(r.loaded) > corsOriginCacheTTL {
		return nil, false
	}
	return r.cache, true
}

// refresh reloads the whole allow-list in one query. The set is small (one row
// per registered origin per client) and this runs at most once per TTL, far
// cheaper than a per-request DB lookup keyed on the Origin header.
//
// The result is a flat set of origins: the CORS decision it drives is
// non-credentialed, so which tenant registered an origin does not change the
// answer (see the type doc). The active-client / active-tenant filters stay —
// those are a real control, not a scoping convenience.
func (r *CORSOriginResolver) refresh(ctx context.Context) map[string]bool {
	var uris []string
	err := r.db.WithContext(ctx).
		Model(&ClientURI{}).
		Select("client_uris.uri AS uri").
		Joins("JOIN clients ON clients.client_id = client_uris.client_id").
		Joins("JOIN tenants ON tenants.tenant_id = clients.tenant_id").
		Where("(client_uris.type IN ? OR (client_uris.type = ? AND clients.client_type <> ?))",
			[]string{shared.ClientURITypeCORSOrigin, shared.ClientURITypeOrigin},
			shared.ClientURITypeRedirect, shared.ClientTypeM2M).
		Where("client_uris.deleted_at IS NULL").
		// The clients side is joined with a raw string, so GORM's soft-delete scope
		// covers client_uris only. Without this predicate a soft-deleted client's
		// origin stays in the allow-list; that it currently does not is incidental
		// (DeleteByUUID soft-deletes the ClientURI rows first), not a guarantee.
		Where("clients.deleted_at IS NULL").
		Where("clients.status = ?", shared.StatusActive).
		// A suspended or deleted tenant must not keep a live cross-origin grant on a
		// surface that still resolves.
		Where("tenants.deleted_at IS NULL").
		Where("tenants.status = ?", shared.StatusActive).
		Scan(&uris).Error

	set := make(map[string]bool)
	if err != nil {
		// Fail closed, and do NOT cache the failure — a transient DB blip should
		// not blackhole CORS for the whole TTL.
		return set
	}
	for _, uri := range uris {
		if normalized := normalizeOrigin(uri); normalized != "" {
			set[normalized] = true
		}
	}

	r.mu.Lock()
	r.cache = set
	r.loaded = time.Now()
	r.mu.Unlock()
	return set
}

// normalizeOrigin is the one origin normalizer the CORS middleware also uses for
// the env allow-list, so both sides agree on default ports and casing.
var normalizeOrigin = middleware.NormalizeOrigin
