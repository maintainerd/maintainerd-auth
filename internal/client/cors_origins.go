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
// client of an active tenant, anywhere in this deployment. An origin is allowed
// when it is registered as a `cors_origin_uri`, or when it is the origin of one
// of the client's `redirect_uri`s (any client type except m2m).
//
// Redirect URI origins count because a redirect URI is where this service sends
// the authorization code, so its origin is by definition the origin the app runs
// on and exchanges the code from (the Auth0 / Keycloak "+" model; setup's
// EnsureConsoleClient derives the same way). Before, an operator who registered
// only redirect URIs got a working authorize leg and a silently blocked token
// exchange (TEN-012). `cors_origin_uri` stays as the list of EXTRA origins.
// Legacy `origin_uri` ("Allowed Origins") rows are honoured as extra origins too:
// the API no longer accepts that type (TEN-022), and existing rows must not stop
// working or become silently inert.
//
// It exists because the client registry has always accepted a `cors_origin_uri`
// URI type — it is in the table's CHECK constraint, write validation accepts it,
// and the admin console lets an operator add one — but nothing ever read those
// rows at request time. CORS was decided solely by the CORS_ALLOWED_ORIGINS env
// var plus maintainerd's own console/identity hostnames, so a third-party SPA on
// its own domain could complete the redirect leg of authorization-code + PKCE (a
// top-level navigation, which CORS does not police) and then have its fetch() to
// /oauth/token blocked by the browser. The authorization code was valid and the
// exchange would have succeeded; the failure was entirely client-side and
// invisible in server logs.
//
// THE LOOKUP IS DEPLOYMENT-WIDE, AND THAT IS SAFE ONLY BECAUSE THE CALLER DOES
// NOT EMIT CREDENTIALS FOR IT. An earlier design scoped this per tenant, because
// a match used to make the middleware send Access-Control-Allow-Credentials:
// true — and a credentialed flat allow-list is a cross-tenant read primitive
// (any tenant registering an origin could read another tenant's users' cookie
// responses). That scoping keyed on the REQUEST HOST's tenant, which works on the
// per-tenant frontend hosts but is impossible on the shared API host that serves
// /oauth/token: a CORS preflight there carries neither a tenant host nor a
// client_id, so there is nothing to scope by, and the lookup failed closed —
// leaving the whole feature dead on the one host where the token exchange
// happens.
//
// The resolution is not to scope harder but to drop credentials for registered
// origins (see middleware.CORSMiddleware): the origin is reflected so a PKCE SPA
// can read its own BEARER-authenticated responses, but no cookie is ever exposed,
// so there is no cross-tenant primitive to prevent and no need to know the tenant
// at request time. There is no credentialed tier for anyone. This is the
// Google/Auth0 model: per-app authorized origins, honored on the shared token
// host, bearer-only.
//
// The active-client / active-tenant filters in refresh() remain — a suspended
// client or tenant must not keep a live origin — because that is a real control
// independent of credentials.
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
