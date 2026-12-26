package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeOrigin(t *testing.T) {
	// A browser's Origin header is always scheme://host[:port] with no path and
	// a lowercase host. Registrations are hand-entered, so they must be reduced
	// to the same shape or a perfectly valid entry silently never matches.
	t.Run("equivalent forms normalise to the same origin", func(t *testing.T) {
		for _, in := range []string{
			"https://app.thirdparty.example",
			"https://app.thirdparty.example/",
			"https://APP.ThirdParty.Example",
			"  https://app.thirdparty.example/callback  ",
		} {
			assert.Equal(t, "https://app.thirdparty.example", normalizeOrigin(in), "input %q", in)
		}
	})

	// TOK-017 / TEN-012: an explicit default port is not part of the browser's
	// Origin, so https://app.example:443 must equal https://app.example.
	t.Run("default ports are dropped", func(t *testing.T) {
		assert.Equal(t, "https://app.example", normalizeOrigin("https://app.example:443"))
		assert.Equal(t, "http://app.example", normalizeOrigin("http://app.example:80/cb"))
		assert.Equal(t, "https://[::1]", normalizeOrigin("https://[::1]:443"))
		// A non-default port for the scheme is kept.
		assert.Equal(t, "http://app.example:443", normalizeOrigin("http://app.example:443"))
	})

	t.Run("port and scheme are part of the origin", func(t *testing.T) {
		assert.Equal(t, "https://app.example:8443", normalizeOrigin("https://app.example:8443"))
		// Different scheme and different port are different origins — collapsing
		// them would let an http site borrow an https registration.
		assert.NotEqual(t, normalizeOrigin("http://app.example"), normalizeOrigin("https://app.example"))
		assert.NotEqual(t, normalizeOrigin("https://app.example"), normalizeOrigin("https://app.example:8443"))
	})

	// Everything below must be rejected outright: returning "" means "deny".
	t.Run("non-origins are rejected", func(t *testing.T) {
		for _, in := range []string{
			"",
			"   ",
			// Sandboxed iframes and file:// contexts send the literal "null".
			// Reflecting it back grants any opaque origin access.
			"null",
			"NULL",
			"javascript:alert(1)",
			"data:text/html,<script>",
			"file:///etc/passwd",
			"ftp://app.example",
			// A bare host is not an origin and must not be coerced into one.
			"app.thirdparty.example",
			"/callback",
		} {
			assert.Empty(t, normalizeOrigin(in), "input %q must be rejected", in)
		}
	})
}

// TEN-012: registering only a redirect URI must be enough for a browser app's
// token exchange. The registry read includes redirect_uri rows of every client
// type except m2m (plus explicit and legacy origin rows), and a redirect URI's
// origin is then allowed.
func TestCORSOriginResolver_DerivesOriginsFromRedirectURIs(t *testing.T) {
	gormDB, mock := newMockGormDBRegex(t)
	mock.ExpectQuery(`client_uris\.type IN .* OR \(client_uris\.type = .* AND clients\.client_type <> `).
		WithArgs("cors_origin_uri", "origin_uri", "redirect_uri", "m2m", "active", "active").
		WillReturnRows(corsOriginRows("https://app.example.com/callback", "com.example.app:/oauth"))

	r := NewCORSOriginResolver(NewCORSOriginRepository(gormDB))
	assert.True(t, r.IsAllowedCORSOrigin(context.Background(), "https://app.example.com"),
		"the origin of a registered redirect URI must be allowed")
	assert.True(t, r.IsAllowedCORSOrigin(context.Background(), "https://app.example.com:443"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCORSOriginResolver_FailsClosed(t *testing.T) {
	// A nil resolver or an unconfigured DB must deny rather than panic — the
	// middleware calls this on the token endpoint's hot path.
	var nilResolver *CORSOriginResolver
	assert.False(t, nilResolver.IsAllowedCORSOrigin(context.Background(), "https://app.example"))

	empty := &CORSOriginResolver{}
	assert.False(t, empty.IsAllowedCORSOrigin(context.Background(), "https://app.example"))
	assert.False(t, empty.IsAllowedCORSOrigin(context.Background(), ""))
}

func TestCORSOriginResolver_MissRefreshesTheRegistry(t *testing.T) {
	// THE SETUP RACE: core's setup registers the console's cors_origin_uri at
	// runtime, seconds before that console's first token exchange. If the cache
	// was loaded just before the registration, the TTL alone leaves the origin
	// denied for up to 30s — a CORS failure the server never logs. A miss on a
	// fresh cache must therefore re-read the registry.
	t.Run("an origin registered after the cache was loaded is allowed on the next lookup", func(t *testing.T) {
		gormDB, mock := newMockGormDBRegex(t)
		// First load: the console's origin is not registered yet.
		mock.ExpectQuery(`client_uris`).WillReturnRows(corsOriginRows())
		// The miss triggers a second read, which now sees the registration.
		mock.ExpectQuery(`client_uris`).WillReturnRows(corsOriginRows("https://console.example"))

		r := NewCORSOriginResolver(NewCORSOriginRepository(gormDB))
		assert.False(t, r.IsAllowedCORSOrigin(context.Background(), "https://console.example"),
			"not registered at first load")
		// Age the miss-refresh slot past the rate limit; the cache itself is
		// still fresh, so only the miss path can trigger the second query.
		r.mu.Lock()
		r.lastMissRefresh = r.lastMissRefresh.Add(-2 * corsOriginMissRefreshInterval)
		r.mu.Unlock()

		assert.True(t, r.IsAllowedCORSOrigin(context.Background(), "https://console.example"),
			"a runtime registration must be honored on the first preflight that asks for it")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	// The re-read must not become a per-request DB query for origins that are
	// simply not registered: repeated misses inside the interval answer from the
	// fresh cache without touching the DB (sqlmock fails on unexpected queries).
	t.Run("misses inside the rate-limit interval do not re-query", func(t *testing.T) {
		gormDB, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`client_uris`).WillReturnRows(corsOriginRows())
		mock.ExpectQuery(`client_uris`).WillReturnRows(corsOriginRows())

		r := NewCORSOriginResolver(NewCORSOriginRepository(gormDB))
		// Load (query 1), then one miss-refresh (query 2) claims the slot.
		assert.False(t, r.IsAllowedCORSOrigin(context.Background(), "https://attacker.example"))
		r.mu.Lock()
		r.lastMissRefresh = r.lastMissRefresh.Add(-2 * corsOriginMissRefreshInterval)
		r.mu.Unlock()
		assert.False(t, r.IsAllowedCORSOrigin(context.Background(), "https://attacker.example"))

		// Further misses inside the interval: cache is fresh, slot is taken — deny
		// with no DB traffic.
		for range 5 {
			assert.False(t, r.IsAllowedCORSOrigin(context.Background(), "https://attacker.example"))
		}
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// ===========================================================================
// End-to-end: the real resolver behind the real middleware stack
// ===========================================================================

// The resolver unit tests match origins in isolation; the middleware unit tests
// stub the resolver out. These drive the REAL CORSMiddleware over the REAL
// CORSOriginResolver and assert on the response headers, so the seam between them
// — which is where this feature was silently dead — cannot come apart unnoticed.
//
// The token endpoint is on the shared API host, so these probe that host
// directly. There is deliberately no RequestTenantMiddleware in the chain: the
// registered-origin decision no longer depends on a request tenant, which is the
// whole reason it now works on the API host.

// corsStack wires the real resolver into the real CORS middleware.
func corsStack(t *testing.T, uris ...string) (http.Handler, sqlmock.Sqlmock) {
	t.Helper()

	// Only the client registry may decide this; the env allow-list and the
	// tenant-host rule must not be able to mask the result.
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	origIdentity, origConsole := config.AppFrontendIdentityHostname, config.AppFrontendConsoleHostname
	config.AppFrontendIdentityHostname = "auth.example.com"
	config.AppFrontendConsoleHostname = "console.auth.example.com"
	t.Cleanup(func() {
		config.AppFrontendIdentityHostname = origIdentity
		config.AppFrontendConsoleHostname = origConsole
	})

	gormDB, mock := newMockGormDBRegex(t)
	mock.ExpectQuery(`client_uris`).WillReturnRows(corsOriginRows(uris...))

	return middleware.CORSMiddleware(NewCORSOriginResolver(NewCORSOriginRepository(gormDB)))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})), mock
}

func corsProbe(h http.Handler, host, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/token", nil)
	r.Host = host
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCORSMiddleware_AllowsARegisteredOriginThroughTheRealResolver(t *testing.T) {
	const registered = "https://app.thirdparty.example"

	// THE CASE THAT WAS DEAD: a third-party console on its own domain, hitting the
	// shared API host that serves /oauth/token. The origin is reflected so the
	// browser lets the SPA read the response...
	t.Run("registered origin is allowed on the shared API host", func(t *testing.T) {
		h, mock := corsStack(t, registered)

		w := corsProbe(h, "identity-api.auth.example.com", registered)

		assert.Equal(t, registered, w.Header().Get("Access-Control-Allow-Origin"),
			"an origin an operator registered must be allowed on the API host, where the token exchange happens")
		assert.Equal(t, "Origin", w.Header().Get("Vary"))
		require.NoError(t, mock.ExpectationsWereMet(), "the registry must actually have been consulted")
	})

	// ...but NEVER with credentials. This is the invariant that replaces per-tenant
	// scoping: with no Access-Control-Allow-Credentials, no cookie is ever sent or
	// readable cross-origin, so a registered origin cannot ride a user's session
	// and the deployment-wide allow-list cannot become a cross-tenant read
	// primitive. A regression here is a security regression, not a cosmetic one.
	t.Run("a registered origin never receives credentials", func(t *testing.T) {
		h, _ := corsStack(t, registered)

		w := corsProbe(h, "identity-api.auth.example.com", registered)

		assert.Equal(t, registered, w.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, w.Header().Get("Access-Control-Allow-Credentials"),
			"registered third-party origins are bearer-only; credentialed CORS would reopen the cross-tenant read primitive")
	})

	// An origin nobody registered gets nothing, on any host.
	t.Run("an unregistered origin is denied", func(t *testing.T) {
		h, _ := corsStack(t, registered)

		w := corsProbe(h, "identity-api.auth.example.com", "https://attacker.example")

		assert.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, w.Header().Get("Access-Control-Allow-Credentials"))
	})
}
