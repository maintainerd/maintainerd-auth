package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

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
		// IDP-011: federation token minting is a credential endpoint too.
		{http.MethodPost, "/api/v1/federation/token", "application/json", `{"provider_identifier":"p","external_token":"t","client_id":"acme-app"}`},
		{http.MethodGet, "/api/v1/federation/saml/initiate?client_id=acme-app", "", ""},
		{http.MethodPost, "/api/v1/federation/saml/exchange", "application/json", `{"code":"c","client_id":"acme-app","code_verifier":"v"}`},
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

// AUN-003: every unauthenticated credential route carries the strict per-IP
// limiter, not only the 100/min global one.
func TestPublicRouterCredentialRoutesCarryTheStrictIPLimit(t *testing.T) {
	paths := []string{
		"/api/v1/login", "/api/v1/register", "/api/v1/forgot-password", "/api/v1/reset-password",
		"/api/v1/email-verification/send", "/api/v1/email-verification/verify",
		"/api/v1/magic-link/send", "/api/v1/magic-link/verify",
		"/api/v1/sms-login/send", "/api/v1/sms-login/verify",
		"/api/v1/federation/token", "/api/v1/federation/saml/acs/p", "/api/v1/federation/saml/exchange",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			application := &Application{
				TenantGateResolver: suspendedClientResolver{},
				RedisClient:        redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}),
			}
			router := buildPublicRouter(initHandlers(application), application)
			code := 0
			for i := 0; i < 11; i++ {
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				code = rec.Code
			}
			if code != http.StatusTooManyRequests {
				t.Fatalf("11th request got %d, want 429", code)
			}
		})
	}
}
