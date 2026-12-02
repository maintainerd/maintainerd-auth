package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

type suspendedClientResolver struct{}

func (suspendedClientResolver) ResolveTenantBySlug(context.Context, string) (middleware.GateTenant, bool, error) {
	return middleware.GateTenant{}, false, nil
}

func (suspendedClientResolver) ResolveTenantByClientID(_ context.Context, id string) (middleware.GateTenant, bool, error) {
	if id != "acme-app" {
		return middleware.GateTenant{}, false, nil
	}
	return middleware.GateTenant{ID: 7, Status: "suspended"}, true, nil
}

// TEN-001: a suspended tenant's client is refused on every credential and
// token-minting endpoint of the public router, from a host that names no
// tenant. /oauth/token, /par, /device_authorization and /ciba used to carry no
// tenant gate at all, and the login group's gates were keyed on the host only.
func TestPublicRouterGatesSuspendedTenantClientFromAnyHost(t *testing.T) {
	application := &Application{TenantGateResolver: suspendedClientResolver{}}
	router := buildPublicRouter(initHandlers(application), application)

	cases := []struct {
		method, path, contentType, body string
	}{
		{http.MethodPost, "/api/v1/login?client_id=acme-app", "application/json", `{}`},
		{http.MethodPost, "/api/v1/register?client_id=acme-app", "application/json", `{}`},
		{http.MethodPost, "/api/v1/recovery/backup-code", "application/json", `{"client_id":"acme-app"}`},
		{http.MethodPost, "/api/v1/oauth/token", "application/x-www-form-urlencoded", "grant_type=refresh_token&client_id=acme-app"},
		{http.MethodPost, "/api/v1/oauth/token", "application/x-www-form-urlencoded", "grant_type=client_credentials&client_id=acme-app"},
		{http.MethodPost, "/api/v1/oauth/par", "application/x-www-form-urlencoded", "client_id=acme-app"},
		{http.MethodPost, "/api/v1/oauth/device_authorization", "application/x-www-form-urlencoded", "client_id=acme-app"},
		{http.MethodPost, "/api/v1/oauth/ciba", "application/x-www-form-urlencoded", "client_id=acme-app"},
		{http.MethodGet, "/api/v1/oauth/authorize?client_id=acme-app", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path+" "+tc.body, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Host = "api.example.net"
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "tenant_unavailable") {
				t.Fatalf("got %d %s, want 403 tenant_unavailable", rec.Code, rec.Body.String())
			}
		})
	}
}
