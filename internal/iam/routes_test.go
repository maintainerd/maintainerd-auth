package iam

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIAMRoutesRegister(t *testing.T) {
	tests := []struct {
		name     string
		register func(chi.Router)
		routes   []struct {
			method string
			path   string
		}
	}{
		{
			name: "apis",
			register: func(r chi.Router) {
				APIRoute(r, NewAPIHandler(&mockAPIService{}), nil, nil)
			},
			routes: []struct {
				method string
				path   string
			}{
				{http.MethodGet, "/apis/"},
				{http.MethodGet, "/apis/{api_uuid}"},
				{http.MethodPost, "/apis/"},
				{http.MethodPut, "/apis/{api_uuid}"},
				{http.MethodPut, "/apis/{api_uuid}/status"},
				{http.MethodDelete, "/apis/{api_uuid}"},
			},
		},
		{
			name: "permissions",
			register: func(r chi.Router) {
				PermissionRoute(r, NewPermissionHandler(&mockPermissionService{}), nil, nil)
			},
			routes: []struct {
				method string
				path   string
			}{
				{http.MethodGet, "/permissions/"},
				{http.MethodGet, "/permissions/{permission_uuid}"},
				{http.MethodPost, "/permissions/"},
				{http.MethodPut, "/permissions/{permission_uuid}"},
				{http.MethodPut, "/permissions/{permission_uuid}/status"},
				{http.MethodDelete, "/permissions/{permission_uuid}"},
			},
		},
		{
			name: "policies",
			register: func(r chi.Router) {
				PolicyRoute(r, NewPolicyHandler(&mockPolicyService{}), NewPolicyHistoryHandler(&mockPolicyService{}), NewRoleHandler(&mockRoleService{}), nil, nil)
			},
			routes: []struct {
				method string
				path   string
			}{
				{http.MethodGet, "/policies/"},
				{http.MethodGet, "/policies/{policy_uuid}"},
				{http.MethodGet, "/policies/{policy_uuid}/services"},
				{http.MethodPost, "/policies/"},
				{http.MethodPut, "/policies/{policy_uuid}"},
				{http.MethodPut, "/policies/{policy_uuid}/status"},
				{http.MethodDelete, "/policies/{policy_uuid}"},
			},
		},
		{
			name: "roles",
			register: func(r chi.Router) {
				RoleRoute(r, NewRoleHandler(&mockRoleService{}), nil, nil)
			},
			routes: []struct {
				method string
				path   string
			}{
				{http.MethodGet, "/roles/"},
				{http.MethodGet, "/roles/{role_uuid}"},
				{http.MethodPost, "/roles/"},
				{http.MethodPut, "/roles/{role_uuid}"},
				{http.MethodPut, "/roles/{role_uuid}/status"},
				{http.MethodDelete, "/roles/{role_uuid}"},
				{http.MethodGet, "/roles/{role_uuid}/permissions"},
				{http.MethodPost, "/roles/{role_uuid}/permissions"},
				{http.MethodDelete, "/roles/{role_uuid}/permissions/{permission_uuid}"},
			},
		},
		{
			name: "services",
			register: func(r chi.Router) {
				ServiceRoute(r, NewServiceHandler(&mockServiceService{}), nil, nil)
			},
			routes: []struct {
				method string
				path   string
			}{
				{http.MethodGet, "/services/"},
				{http.MethodGet, "/services/{service_uuid}"},
				{http.MethodPost, "/services/"},
				{http.MethodPut, "/services/{service_uuid}"},
				{http.MethodPut, "/services/{service_uuid}/status"},
				{http.MethodDelete, "/services/{service_uuid}"},
				{http.MethodPost, "/services/{service_uuid}/policies/{policy_uuid}"},
				{http.MethodDelete, "/services/{service_uuid}/policies/{policy_uuid}"},
			},
		},
		{
			name: "authorize",
			register: func(r chi.Router) {
				PDPRoute(r, NewAuthorizationHandler(&mockAuthorizationService{}), nil, middleware.OptionalMiddleware())
			},
			routes: []struct {
				method string
				path   string
			}{
				{http.MethodPost, "/authorize"},
				{http.MethodGet, "/services/me/policy-bundle"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			tc.register(r)

			for _, route := range tc.routes {
				t.Run(route.method+" "+route.path, func(t *testing.T) {
					match := chi.NewRouteContext()
					ok := r.Match(match, route.method, route.path)
					assert.True(t, ok)
				})
			}
		})
	}
}

// IAM-030: both decision-point routes carry the per-principal limit, and it
// runs after authentication, so a request without a valid token is refused
// before it can spend (or create) any principal's budget.
func TestPDPRoute_RateLimitAfterAuthentication(t *testing.T) {
	reached := 0
	limit := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			reached++
			w.WriteHeader(http.StatusTooManyRequests)
		})
	}
	r := chi.NewRouter()
	PDPRoute(r, NewAuthorizationHandler(&mockAuthorizationService{}), nil, limit)

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/authorize", nil),
		httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil),
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, req.URL.Path)
	}
	assert.Zero(t, reached, "an unauthenticated request never reaches the limiter")

	// With a token admitted, the limiter answers for both routes.
	walked := 0
	require.NoError(t, chi.Walk(r, func(_ string, _ string, _ http.Handler, mws ...func(http.Handler) http.Handler) error {
		walked++
		assert.Len(t, mws, 4, "JWT, audience, tenant status, then the limit")
		w := httptest.NewRecorder()
		mws[3](http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusTooManyRequests, w.Code)
		return nil
	}))
	assert.Equal(t, 2, walked)
}
