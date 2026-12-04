package authevent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAuthEventHandler_PassesTheCallersTenant (TST-013 cases 7 and 12): every
// auth-event handler queries the auth-context tenant, and a tenant_id in the
// query string (another tenant's id or UUID) is ignored. The tenant is
// deliberately not testTenantID so a fixture constant cannot pass.
func TestAuthEventHandler_PassesTheCallersTenant(t *testing.T) {
	const callerTenant int64 = 7331
	var got []int64
	fromFilter := func(f AuthEventRepositoryGetFilter) {
		require.NotNil(t, f.TenantID, "an unscoped filter would list every tenant")
		got = append(got, *f.TenantID)
	}
	svc := &mockAuthEventService{
		findPaginatedFn: func(_ context.Context, f AuthEventRepositoryGetFilter) (*PaginationResult[AuthEventServiceDataResult], error) {
			fromFilter(f)
			return &PaginationResult[AuthEventServiceDataResult]{}, nil
		},
		exportFn: func(_ context.Context, f AuthEventRepositoryGetFilter, _ string) (*AuthEventExport, error) {
			fromFilter(f)
			return &AuthEventExport{Format: "json", ContentType: "application/json", Filename: "e.json", Data: []byte("[]")}, nil
		},
		findByUUIDFn: func(_ context.Context, tid int64, _ uuid.UUID) (*AuthEventServiceDataResult, error) {
			got = append(got, tid)
			return &AuthEventServiceDataResult{}, nil
		},
		countByEventTypeFn: func(_ context.Context, _ string, tid int64) (int64, error) {
			got = append(got, tid)
			return 0, nil
		},
	}
	h := NewAuthEventHandler(svc)
	foreign := "?tenant_id=99&tenant_uuid=" + uuid.NewString() + "&event_type=login_success"
	asCaller := func(r *http.Request) *http.Request {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("auth_event_uuid", testResourceUUID.String())
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
		return middleware.WithAuthContext(r, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: callerTenant, TenantUUID: uuid.New()}})
	}
	calls := map[string]func(w http.ResponseWriter){
		"GetAll": func(w http.ResponseWriter) {
			h.GetAll(w, asCaller(httptest.NewRequest(http.MethodGet, "/auth-events"+foreign, nil)))
		},
		"Export": func(w http.ResponseWriter) {
			h.Export(w, asCaller(httptest.NewRequest(http.MethodGet, "/x"+foreign, nil)))
		},
		"Get": func(w http.ResponseWriter) {
			h.Get(w, asCaller(httptest.NewRequest(http.MethodGet, "/x"+foreign, nil)))
		},
		"CountByType": func(w http.ResponseWriter) {
			h.CountByType(w, asCaller(httptest.NewRequest(http.MethodGet, "/x"+foreign, nil)))
		},
	}
	for name, run := range calls {
		t.Run(name, func(t *testing.T) {
			got = nil
			w := httptest.NewRecorder()
			run(w)
			assert.Less(t, w.Code, 300, w.Body.String())
			assert.Equal(t, []int64{callerTenant}, got, "the service must receive the auth-context tenant, not the query's")
		})
	}
}
