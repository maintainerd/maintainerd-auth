package server

import (
	"net/http"
	"reflect"
	"sort"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// stepUpExemptions are the mutating management routes that deliberately take
// no step-up (ARC-001). Everything else that changes state on the internal
// (management) listener must chain middleware.RequireStepUp. A new route fails
// this test until it is gated or listed here with its reason.
var stepUpExemptions = map[string]string{
	"DELETE /api/v1/me/devices/{device_uuid}":               "self-service: forgetting one's own trusted device only reduces trust",
	"POST /api/v1/authorize":                                "PDP decision for services, changes nothing",
	"POST /api/v1/oauth/introspect":                         "token introspection for resource servers, changes nothing",
	"POST /api/v1/oauth/register":                           "RFC 7591 dynamic registration, authorized by its initial access token",
	"POST /api/v1/mfa/step-up/challenge":                    "is the step-up itself",
	"POST /api/v1/mfa/step-up/send-email-otp":               "is the step-up itself",
	"POST /api/v1/mfa/step-up/send-sms":                     "is the step-up itself",
	"POST /api/v1/mfa/step-up/verify":                       "is the step-up itself",
	"POST /api/v1/mfa/webauthn/auth/begin":                  "is the step-up itself (passkey factor)",
	"POST /api/v1/mfa/webauthn/auth/finish":                 "is the step-up itself (passkey factor)",
	"POST /api/v1/setup/complete":                           "first-run setup, gated by the bootstrap token before any account exists",
	"POST /api/v1/setup/create_admin":                       "first-run setup, as above",
	"POST /api/v1/setup/create_tenant":                      "first-run setup, as above",
	"POST /api/v1/setup/register-control-service":           "first-run setup, as above",
	"POST /api/v1/admin/tenants/{tenant_uuid}/apis/":        "the same-tenant create is exempt (grants nothing until wired); cross-tenant, CrossTenantRoute's AuthorizeCrossTenant demands a fresh step-up of a human on every change (MTN-004)",
	"POST /api/v1/admin/tenants/{tenant_uuid}/permissions/": "the same-tenant create is exempt (grants nothing until wired); cross-tenant, CrossTenantRoute's AuthorizeCrossTenant demands a fresh step-up of a human on every change (MTN-004)",
	"POST /api/v1/admin/tenants/{tenant_uuid}/policies/":    "the same-tenant create is exempt (grants nothing until wired); cross-tenant, CrossTenantRoute's AuthorizeCrossTenant demands a fresh step-up of a human on every change (MTN-004)",
	"POST /api/v1/admin/tenants/{tenant_uuid}/roles/":       "the same-tenant create is exempt (grants nothing until wired); cross-tenant, CrossTenantRoute's AuthorizeCrossTenant demands a fresh step-up of a human on every change (MTN-004)",
	"POST /api/v1/admin/tenants/{tenant_uuid}/services/":    "the same-tenant create is exempt (grants nothing until wired); cross-tenant, CrossTenantRoute's AuthorizeCrossTenant demands a fresh step-up of a human on every change (MTN-004)",
	"POST /api/v1/apis/":                                    "a new IAM row grants nothing until wired to a role or service; those edges are gated (iam/routes.go)",
	"POST /api/v1/permissions/":                             "as above",
	"POST /api/v1/policies/":                                "as above",
	"POST /api/v1/roles/":                                   "as above",
	"POST /api/v1/services/":                                "as above",
}

func isStepUp(mw func(http.Handler) http.Handler) bool {
	return reflect.ValueOf(mw).Pointer() == reflect.ValueOf(middleware.RequireStepUp).Pointer()
}

func TestManagementMutationsRequireStepUp(t *testing.T) {
	application := &Application{}
	mux, ok := buildInternalRouter(initHandlers(application), application).(*chi.Mux)
	if !ok {
		t.Fatal("router type was not *chi.Mux")
	}
	var missing []string
	seen := map[string]bool{}
	err := chi.Walk(mux, func(method, route string, h http.Handler, mws ...func(http.Handler) http.Handler) error {
		switch method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return nil
		}
		all := append([]func(http.Handler) http.Handler{}, mws...)
		if ch, ok := h.(*chi.ChainHandler); ok {
			all = append(all, ch.Middlewares...)
		}
		for _, mw := range all {
			if isStepUp(mw) {
				return nil
			}
		}
		seen[method+" "+route] = true
		if _, ok := stepUpExemptions[method+" "+route]; !ok {
			missing = append(missing, method+" "+route)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("mutating management route without RequireStepUp and not exempt: %s", m)
	}
	// The list may only shrink: an exemption whose route is gated or gone is stale.
	for route := range stepUpExemptions {
		if !seen[route] {
			t.Errorf("stale step-up exemption (route gated or removed): %s", route)
		}
	}
}
