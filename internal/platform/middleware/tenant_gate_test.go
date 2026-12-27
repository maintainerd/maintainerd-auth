package middleware

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TEN-001: the pre-auth gates used to pick their tenant from the request host
// only. A caller not on the tenant's subdomain (a script on the API host, an app
// on its own domain, every /oauth/token call) matched no tenant and skipped all
// three gates, while the login still ran for the client_id's tenant. These pin
// the gates to the tenant the request authenticates against.

const apiHost = "api.other.com" // not a tenant host

func restrictedReader() *stubIPReader {
	// Tenant 1 only admits 10/8; httptest's client IP is 192.0.2.1.
	return &stubIPReader{rulesByTenant: map[int64][]IPRestriction{1: {{Type: "allow", IPAddress: "10.0.0.0/8"}}}}
}

func gateResolver() *stubSlugResolver {
	return &stubSlugResolver{
		idByClient: map[string]int64{"acme-app": 1, "acme-console": 1, "beta-app": 2},
		console:    map[string]bool{"acme-console": true},
	}
}

func serve(h func(http.Handler) http.Handler, r *http.Request, next http.HandlerFunc) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h(next).ServeHTTP(rec, r)
	return rec
}

func formRequest(path string, form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Host = apiHost
	return r
}

func TestAuthEndpointIPRestriction_KeyedOnClientNotHost(t *testing.T) {
	withTenantBases(t)
	gate := AuthEndpointIPRestrictionMiddleware(restrictedReader(), gateResolver())
	reached := func(called *bool) http.HandlerFunc {
		return func(http.ResponseWriter, *http.Request) { *called = true }
	}

	t.Run("login query client_id on the API host is blocked", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=acme-app", nil)
		r.Host = apiHost
		var called bool
		rec := serve(gate, r, reached(&called))
		assert.False(t, called)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("token endpoint form client_id is blocked and the body survives", func(t *testing.T) {
		gate := AuthEndpointIPRestrictionMiddleware(&stubIPReader{}, gateResolver())
		r := formRequest("/api/v1/oauth/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {"acme-app"}})
		var grant string
		serve(gate, r, func(_ http.ResponseWriter, r *http.Request) { grant = r.PostFormValue("grant_type") })
		assert.Equal(t, "client_credentials", grant, "handler must still read the form")

		r = formRequest("/api/v1/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {"acme-app"}})
		var called bool
		rec := serve(AuthEndpointIPRestrictionMiddleware(restrictedReader(), gateResolver()), r, reached(&called))
		assert.False(t, called)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("HTTP Basic client is blocked", func(t *testing.T) {
		r := formRequest("/api/v1/oauth/token", url.Values{"grant_type": {"client_credentials"}})
		r.SetBasicAuth("acme-app", "secret")
		var called bool
		rec := serve(gate, r, reached(&called))
		assert.False(t, called)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	// The token handler reads Basic first, PAR/device read the form; naming an
	// unrestricted client in one place must not hide the restricted one.
	t.Run("an extra unrestricted client cannot mask the restricted one", func(t *testing.T) {
		r := formRequest("/api/v1/oauth/par", url.Values{"client_id": {"acme-app"}})
		r.SetBasicAuth("beta-app", "secret")
		var called bool
		rec := serve(gate, r, reached(&called))
		assert.False(t, called)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("JSON body client_id (backup-code recovery) is blocked and the body survives", func(t *testing.T) {
		body := `{"email":"a@b.c","client_id":"acme-app"}`
		r := httptest.NewRequest(http.MethodPost, "/api/v1/recovery/backup-code", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Host = apiHost
		var called bool
		rec := serve(gate, r, reached(&called))
		assert.False(t, called)
		assert.Equal(t, http.StatusForbidden, rec.Code)

		r = httptest.NewRequest(http.MethodPost, "/api/v1/recovery/backup-code", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var got string
		serve(AuthEndpointIPRestrictionMiddleware(&stubIPReader{}, gateResolver()), r, func(_ http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			got = string(b)
		})
		assert.Equal(t, body, got)
	})

	t.Run("unknown client is left to the handler", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=nobody", nil)
		r.Host = apiHost
		var called bool
		serve(gate, r, reached(&called))
		assert.True(t, called)
	})

	// It used to pass the request on when the tenant lookup failed.
	t.Run("resolver error fails closed", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=acme-app", nil)
		var called bool
		rec := serve(AuthEndpointIPRestrictionMiddleware(&stubIPReader{}, &stubSlugResolver{err: errors.New("db down")}), r, reached(&called))
		assert.False(t, called)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	})
}

// MTN-005 (R1, anonymous surface): the gates write the request's one
// tenancy.Scope, the tenant that owns the client it names. The identifier
// throttles behind them (MTN-015) read it from there.
func TestGateWritesAnonymousScope(t *testing.T) {
	resolver := &stubSlugResolver{idByClient: map[string]int64{"acme-app": 7, "acme-console": 7, "beta-app": 8}}
	scopeAfterGate := func(r *http.Request) *tenancy.Scope {
		var got *tenancy.Scope
		serve(AuthEndpointTenantStatusMiddleware(resolver), r, func(_ http.ResponseWriter, r *http.Request) {
			got = tenancy.FromContext(r.Context())
		})
		return got
	}

	t.Run("the client's tenant, with no actor", func(t *testing.T) {
		got := scopeAfterGate(httptest.NewRequest(http.MethodPost, "/api/v1/forgot-password?client_id=acme-app", nil))
		require.NotNil(t, got)
		assert.Equal(t, tenancy.Scope{TenantID: 7, Status: "active"}, *got)
	})
	t.Run("clients of one tenant agree", func(t *testing.T) {
		r := formRequest("/api/v1/oauth/token?client_id=acme-app", url.Values{"client_id": {"acme-console"}})
		got := scopeAfterGate(r)
		require.NotNil(t, got)
		assert.Equal(t, int64(7), got.TenantID)
	})
	t.Run("clients of two tenants name no tenant", func(t *testing.T) {
		r := formRequest("/api/v1/oauth/token?client_id=acme-app", url.Values{"client_id": {"beta-app"}})
		assert.Nil(t, scopeAfterGate(r))
	})
	t.Run("unknown client", func(t *testing.T) {
		assert.Nil(t, scopeAfterGate(httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=nobody", nil)))
	})
	t.Run("an authenticated scope is kept", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=acme-app", nil)
		principal := &tenancy.Scope{TenantID: 8, ActorTenant: 8}
		r = r.WithContext(tenancy.With(r.Context(), principal))
		assert.Same(t, principal, scopeAfterGate(r))
	})
}

func TestAuthEndpointTenantStatus_KeyedOnClientNotHost(t *testing.T) {
	withTenantBases(t)
	resolver := &stubTenantStatusResolver{
		statusByClient: map[string]string{"acme-app": "suspended", "acme-console": "suspended"},
		console:        map[string]bool{"acme-console": true},
	}

	t.Run("suspended tenant's client cannot use the token endpoint from any host", func(t *testing.T) {
		r := formRequest("/api/v1/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {"acme-app"}})
		var called bool
		rec := serve(AuthEndpointTenantStatusMiddleware(resolver), r, func(http.ResponseWriter, *http.Request) { called = true })
		assert.False(t, called)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	// MTN-003: the suspended tenant's own console is closed too; root IT lifts
	// the suspension from the root tenant's console.
	t.Run("suspended tenant's console client is refused", func(t *testing.T) {
		r := formRequest("/api/v1/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {"acme-console"}})
		var called bool
		serve(AuthEndpointTenantStatusMiddleware(resolver), r, func(http.ResponseWriter, *http.Request) { called = true })
		assert.False(t, called)
	})
}

func TestAuthEndpointMaintenance_KeyedOnClientNotHost(t *testing.T) {
	withTenantBases(t)
	reader := &stubMaintenanceReader{cfgByTenant: map[int64]map[string]any{1: {"enabled": true}}}

	t.Run("login from the API host is blocked during maintenance", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=acme-app", nil)
		r.Host = apiHost
		var called bool
		rec := serve(AuthEndpointMaintenanceMiddleware(reader, gateResolver()), r, func(http.ResponseWriter, *http.Request) { called = true })
		assert.False(t, called)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	})

	t.Run("console client is never blocked", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=acme-console", nil)
		r.Host = apiHost
		var called bool
		serve(AuthEndpointMaintenanceMiddleware(reader, gateResolver()), r, func(http.ResponseWriter, *http.Request) { called = true })
		assert.True(t, called)
	})
}

// The hosted sign-in page is on the identity host, so an operator's sign-in names
// the tenant twice: by the console client and by that host (TEN-033).
func TestAuthEndpointMaintenance_OperatorSignInOnTheIdentityHost(t *testing.T) {
	withTenantBases(t)
	reader := &stubMaintenanceReader{cfgByTenant: map[int64]map[string]any{1: {"enabled": true}}}
	for query, want := range map[string]bool{
		"?client_id=acme-console": true,
		"?client_id=acme-app":     false,
		"":                        false,
		"?client_id=acme-console&client_id=acme-app": false,
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/refresh-token"+query, nil)
		r.Host = "acme.auth.example.com" // the identity surface
		require.True(t, ResolveRequestTenantTrusted(r).OK, "the host names the tenant")
		resolver := gateResolver()
		resolver.idBySlug = map[string]int64{"acme": 1}
		var called bool
		serve(AuthEndpointMaintenanceMiddleware(reader, resolver), r, func(http.ResponseWriter, *http.Request) { called = true })
		assert.Equal(t, want, called, query)
	}
}

type countingResolver struct {
	*stubSlugResolver
	calls int
}

func (c *countingResolver) ResolveTenantByClientID(ctx context.Context, id string) (GateTenant, bool, error) {
	c.calls++
	return c.stubSlugResolver.ResolveTenantByClientID(ctx, id)
}

// The three gates share one resolution per request.
func TestGateTenants_ResolvedOncePerRequest(t *testing.T) {
	withTenantBases(t)
	res := &countingResolver{stubSlugResolver: gateResolver()}
	chain := AuthEndpointIPRestrictionMiddleware(&stubIPReader{}, res)(
		AuthEndpointMaintenanceMiddleware(&stubMaintenanceReader{}, res)(
			AuthEndpointTenantStatusMiddleware(res)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))))
	r := httptest.NewRequest(http.MethodPost, "/api/v1/login?client_id=acme-app", nil)
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, r)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, res.calls)
}
