package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
)

// tenantStepUpParity is the one declarative list of tenant writes, pairing each
// mutating TenantService and TenantSettingService RPC with its REST route
// (MTN-004, MTN-012). A human must present a fresh step-up on both transports;
// a bare service principal stays PDP-only on gRPC. A new mutating RPC fails
// TestTenantStepUpParity until it is paired here.
var tenantStepUpParity = map[string]string{
	"CreateTenant":    "POST /api/v1/tenants/",
	"UpdateTenant":    "PUT /api/v1/tenants/{tenant_uuid}",
	"SetTenantStatus": "PUT /api/v1/tenants/{tenant_uuid}/status",
	// A human suspends on REST through the status route (IAM-033).
	"SetTenantBillingStatus":  "PUT /api/v1/tenants/{tenant_uuid}/status",
	"DeleteTenant":            "DELETE /api/v1/tenants/{tenant_uuid}",
	"AddTenantMember":         "POST /api/v1/tenants/{tenant_uuid}/members/",
	"InviteTenantOwner":       "POST /api/v1/tenants/{tenant_uuid}/members/invites",
	"UpdateTenantMemberRole":  "PATCH /api/v1/tenants/{tenant_uuid}/members/{tenant_member_uuid}/role",
	"RemoveTenantMember":      "DELETE /api/v1/tenants/{tenant_uuid}/members/{tenant_member_uuid}",
	"UpdateRateLimitConfig":   "PUT /api/v1/tenant-settings/rate-limit",
	"UpdateAuditConfig":       "PUT /api/v1/tenant-settings/audit",
	"UpdateMaintenanceConfig": "PUT /api/v1/tenant-settings/maintenance",
}

func TestTenantStepUpParity(t *testing.T) {
	application := &Application{}
	mux, ok := buildInternalRouter(initHandlers(application), application).(*chi.Mux)
	if !ok {
		t.Fatal("router type was not *chi.Mux")
	}
	restStepUp := map[string]bool{}
	err := chi.Walk(mux, func(method, route string, h http.Handler, mws ...func(http.Handler) http.Handler) error {
		all := append([]func(http.Handler) http.Handler{}, mws...)
		if ch, ok := h.(*chi.ChainHandler); ok {
			all = append(all, ch.Middlewares...)
		}
		for _, mw := range all {
			if isStepUp(mw) {
				restStepUp[method+" "+route] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, desc := range []grpc.ServiceDesc{authv1.TenantService_ServiceDesc, authv1.TenantSettingService_ServiceDesc} {
		for _, m := range desc.Methods {
			method := grpcMethod(desc.ServiceName, m.MethodName)
			if !grpcMutating(method) {
				continue
			}
			route, paired := tenantStepUpParity[m.MethodName]
			if !paired {
				t.Errorf("%s changes state but has no REST pair in tenantStepUpParity", method)
				continue
			}
			if !grpcRequiresStepUp(method, true) {
				t.Errorf("%s: a delegated user is not asked for step-up, but REST %s is", method, route)
			}
			if !restStepUp[route] {
				t.Errorf("REST %s (pair of %s) does not require step-up", route, method)
			}
		}
	}
	for name := range tenantStepUpParity {
		if strings.HasPrefix(name, "Get") || strings.HasPrefix(name, "List") {
			t.Errorf("%s is a read; it does not belong in tenantStepUpParity", name)
		}
	}
}
