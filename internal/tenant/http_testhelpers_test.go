package tenant

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/require"
)

// Typed test errors — HandleServiceError maps these to the correct HTTP status.
var (
	errNotFound   = apperror.NewNotFoundWithReason("not found")
	errValidation = apperror.NewValidation("validation error")
)

const tenantID int64 = 1

var (
	testTenantUUID   = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testUserUUID     = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	testResourceUUID = uuid.MustParse("00000000-0000-0000-0000-000000000099")
)

// handlerTenants is the tenant service of the handler under test (set by
// newTenantHandler). The test cross-tenant policy asks it which tenant is root,
// as the production adapter does, so a test's GetSystem stub keeps deciding
// whether the caller is root IT.
var handlerTenants TenantService

type handlerTestPolicy struct{}

func (handlerTestPolicy) RootTenantID(ctx context.Context) (int64, error) {
	if handlerTenants == nil {
		return 0, nil
	}
	t, err := handlerTenants.GetSystem(ctx)
	if err != nil || t == nil {
		return 0, err
	}
	return t.TenantID, nil
}

func (handlerTestPolicy) AllowOnTenant(context.Context, middleware.CrossTenantPrincipal, string, int64) error {
	return nil
}

// asRequest builds what the REST middleware builds: the principal (and so the
// request scope), a fresh step-up token, and the cross-tenant policy.
func asRequest(r *http.Request, auth *authctx.AuthContext) *http.Request {
	r = middleware.WithJWTClaims(r, &middleware.JWTClaims{ACR: jwt.ACRLevel2, AuthTime: time.Now().Unix()})
	r = middleware.WithAuthContext(r, auth)
	mutating := r.Method != http.MethodGet
	return r.WithContext(middleware.WithCrossTenantPolicy(r.Context(), handlerTestPolicy{}, mutating))
}

func testTenant() *authctx.AuthTenant {
	return &authctx.AuthTenant{TenantID: tenantID, TenantUUID: testTenantUUID}
}

// testUser holds every tenant-management permission, as the route guards
// guarantee before a handler runs.
func testUser() *authctx.AuthUser {
	var perms []authctx.AuthPermission
	for _, p := range []string{"tenant:read", "tenant:update", "tenant:delete", "tenant:create"} {
		perms = append(perms, authctx.AuthPermission{Name: p})
	}
	return &authctx.AuthUser{UserID: 7, UserUUID: testUserUUID, Roles: []authctx.AuthRole{{Name: "admin", Permissions: perms}}}
}

// withTenant injects an authenticated tenant into the request context.
func withTenant(r *http.Request) *http.Request {
	return asRequest(r, &authctx.AuthContext{Tenant: testTenant()})
}

// withUser injects an authenticated user of the test tenant.
func withUser(r *http.Request) *http.Request {
	return asRequest(r, &authctx.AuthContext{User: testUser(), Tenant: testTenant()})
}

// withTenantAndUser injects both an authenticated tenant and user.
func withTenantAndUser(r *http.Request) *http.Request {
	return asRequest(r, &authctx.AuthContext{Tenant: testTenant(), User: testUser()})
}

// withChiParam injects a chi URL parameter into the request context.
func withChiParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		rctx = chi.NewRouteContext()
	}
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// badJSONReq creates an HTTP request with an intentionally malformed JSON body.
func badJSONReq(t *testing.T, method, target string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader("{bad json"))
	r.Header.Set("Content-Type", "application/json")
	return r
}

// jsonReq creates an HTTP request with a JSON-encoded body.
func jsonReq(t *testing.T, method, url string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	r := httptest.NewRequest(method, url, &buf)
	r.Header.Set("Content-Type", "application/json")
	return r
}
