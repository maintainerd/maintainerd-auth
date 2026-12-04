package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// MTN-004: the /admin/tenants/{tenant_uuid} subtree is scoped to the named
// tenant only through the cross-tenant rule.
func TestCrossTenantRoute(t *testing.T) {
	known := uuid.New()
	resolve := func(_ context.Context, id uuid.UUID) (int64, error) {
		if id == known {
			return ctA, nil
		}
		return 0, nil
	}
	run := func(ctx context.Context, method, tenantParam string) (int, *tenancy.Scope) {
		var seen *tenancy.Scope
		h := CrossTenantRoute(resolve)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			seen = tenancy.FromContext(r.Context())
		}))
		rc := chi.NewRouteContext()
		rc.URLParams.Add("tenant_uuid", tenantParam)
		r := httptest.NewRequest(method, "/", nil).WithContext(context.WithValue(ctx, chi.RouteCtxKey, rc))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, seen
	}
	svc := &JWTClaims{Service: "core"}
	allow := recordingCrossTenantPolicy{root: ctRoot}

	code, _ := run(caller(ctRoot, nil, svc, allow, false), http.MethodGet, "bad")
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = run(caller(ctRoot, nil, svc, allow, false), http.MethodGet, uuid.NewString())
	assert.Equal(t, http.StatusNotFound, code)
	code, _ = run(caller(ctB, nil, svc, allow, false), http.MethodGet, known.String())
	assert.Equal(t, http.StatusNotFound, code, "a regular tenant learns nothing: the answer a missing tenant gets")
	code, _ = run(caller(ctRoot, admin("tenant:read"), &JWTClaims{}, allow, true), http.MethodPost, known.String())
	assert.Equal(t, http.StatusForbidden, code, "a change needs tenant:update")

	code, scope := run(caller(ctRoot, nil, svc, allow, false), http.MethodGet, known.String())
	assert.Equal(t, http.StatusOK, code)
	if assert.NotNil(t, scope) {
		assert.Equal(t, ctA, scope.TenantID)
		assert.Equal(t, ctRoot, scope.ActorTenant)
		assert.True(t, scope.CrossTenant)
	}
}
