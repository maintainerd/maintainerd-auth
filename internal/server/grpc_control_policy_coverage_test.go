package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// controlTestRoot is the root tenant slug the default policy is built for.
const controlTestRoot = "maintainerd"

// controlWithheld lists every core-provisioning permission the default control
// policy deliberately does not grant (IAM-028), with the reason. A permission on
// the surface must be either granted or listed here, so a new RPC cannot
// silently land on either side.
var controlWithheld = map[string]string{
	"tenant:update":                       "suspension, members and renames are a delegated human's (ADR-0006 §2)",
	"tenant:delete":                       "tenant destruction is human-only",
	"service:update":                      "ECO-036: edits of what core provisioned",
	"service:delete":                      "destruction",
	"service:policy:remove":               "ECO-036",
	"api:update":                          "ECO-036",
	"api:delete":                          "destruction",
	"permission:update":                   "ECO-036",
	"permission:delete":                   "destruction",
	"policy:update":                       "ECO-036",
	"policy:delete":                       "destruction",
	"role:delete":                         "destruction",
	"role:permission:delete":              "destruction",
	"client:update":                       "ECO-036",
	"client:delete":                       "destruction",
	"client:secret:read":                  "core's clients use private_key_jwt; secrets stay with a human",
	"client:secret:rotate":                "as client:secret:read",
	"client:config:read":                  "core wrote the config and keeps its copy",
	"client:uri:read":                     "redirect URIs belong to browser clients, which core does not provision",
	"client:uri:create":                   "as client:uri:read",
	"client:uri:update":                   "as client:uri:read",
	"client:uri:delete":                   "destruction",
	"client:api:delete":                   "destruction",
	"client:api:permission:delete":        "destruction",
	"workload-identity-federation:update": "ECO-036",
	"workload-identity-federation:delete": "destruction",
}

func defaultControlPolicy() []iam.PolicyDocument {
	return []iam.PolicyDocument{seeder.DefaultControlPolicy(controlTestRoot)}
}

// The interceptor's first PDP check names the RPC method as the resource
// (grpc_interceptors.go). Against the real evaluator, the default policy must
// allow exactly the permissions it grants and deny every withheld one, on the
// methods the interceptor will ask about.
func TestControlPolicyCoversEveryCoreProvisioningMethod(t *testing.T) {
	required := requiredCoreProvisioningMethods()
	require.NotEmpty(t, required, "the core-provisioning surface cannot be empty")

	policy := defaultControlPolicy()
	seen := make(map[string]struct{})
	for method, permission := range required {
		seen[permission] = struct{}{}
		allowed := iam.Evaluate(policy, iam.AuthzRequest{Action: permission, Resource: method}).Allowed
		if _, withheld := controlWithheld[permission]; withheld {
			assert.False(t, allowed, "%s (%s) is withheld from core but the default policy allows it", method, permission)
		} else {
			assert.True(t, allowed, "%s (%s) is neither granted to core nor listed in controlWithheld", method, permission)
		}
	}
	for permission := range controlWithheld {
		_, onSurface := seen[permission]
		assert.True(t, onSurface, "controlWithheld lists %q, which no core-provisioning method enforces; delete the entry", permission)
	}
}

// IAM-028 acceptance: the default policy denies tenant and client destruction
// and secret reads, whatever the resource, and an explicit deny beats an allow
// another policy attached to the same principal adds.
func TestDefaultControlPolicyDeniesDestructionAndSecrets(t *testing.T) {
	widened := append(defaultControlPolicy(), iam.PolicyDocument{Version: "v1", Statement: []iam.PolicyStatement{
		{Effect: "allow", Action: []string{"*"}, Resource: []string{"*"}},
	}})
	tenantMRN := "mrn:auth:acme::tenant/0b7c6c5e-6a40-4f0e-9a51-5b2c2a1f8d10"
	rootClient := "mrn:auth:" + controlTestRoot + "::client/core-control"
	for _, tc := range []struct{ method, permission, resource string }{
		{grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"), "tenant:delete", tenantMRN},
		{grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "DeleteClient"), "client:delete", rootClient},
		{grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "GetClientSecret"), "client:secret:read", rootClient},
		{grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "RotateClientSecret"), "client:secret:rotate", rootClient},
		{grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "DeleteAPI"), "api:delete", "mrn:auth:" + controlTestRoot + "::api/x"},
		{grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "DeletePolicy"), "policy:delete", "mrn:auth:" + controlTestRoot + "::policy/x"},
	} {
		t.Run(tc.permission, func(t *testing.T) {
			require.Equal(t, tc.permission, grpcServicePermissions[tc.method], "the test names the wrong permission for %s", tc.method)
			for _, resource := range []string{tc.method, tc.resource, "*"} {
				assert.False(t, iam.Evaluate(defaultControlPolicy(), iam.AuthzRequest{Action: tc.permission, Resource: resource}).Allowed, resource)
				d := iam.Evaluate(widened, iam.AuthzRequest{Action: tc.permission, Resource: resource})
				assert.False(t, d.Allowed, "a second policy must not add %s back on %s", tc.permission, resource)
				assert.Equal(t, []string{"no-destruction"}, d.MatchedStatements)
			}
		})
	}
}

// The MRN half (IAM-013's per-target check): tenant actions reach every
// tenant, app provisioning reaches the root tenant only, and an action the
// policy does not grant is denied on every target.
func TestDefaultControlPolicyIsScopedByMRN(t *testing.T) {
	const otherTenant = "mrn:auth:acme::tenant/0b7c6c5e-6a40-4f0e-9a51-5b2c2a1f8d10"
	rootTenant := "mrn:auth:" + controlTestRoot + "::tenant/7d1f0c43-1c55-4f0e-8a51-5b2c2a1f8d10"
	for _, tc := range []struct {
		name, action, resource string
		allowed                bool
	}{
		{"create a customer tenant", "tenant:create", otherTenant, true},
		{"read another tenant", "tenant:read", otherTenant, true},
		{"tune another tenant's rate limit", "tenant-setting:update", otherTenant, true},
		{"read the root tenant", "tenant:read", rootTenant, true},
		{"register a root-tenant service", "service:create", "mrn:auth:" + controlTestRoot + "::service/storage", true},
		{"provision a root-tenant client", "client:create", "mrn:auth:" + controlTestRoot + "::client/x", true},
		{"wire a root-tenant permission", "role:permission:create", "mrn:auth:" + controlTestRoot + "::permission/storage:object:read", true},

		{"provision a client in another tenant", "client:create", otherTenant, false},
		{"register a service in another tenant", "service:create", "mrn:auth:acme::service/storage", false},
		{"wire another tenant's permission", "role:permission:create", "mrn:auth:acme::permission/tenant:delete", false},
		{"suspend a tenant (lesser grant: read only)", "tenant:update", otherTenant, false},
		{"read users", "user:read", "mrn:auth:" + controlTestRoot + "::user/x", false},
		{"read the audit trail", "audit:read", rootTenant, false},
		{"another service's resource", "service:create", "mrn:storage:" + controlTestRoot + "::bucket/x", false},
		{"a legacy flat resource", "client:create", "auth:client", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := iam.Evaluate(defaultControlPolicy(), iam.AuthzRequest{Action: tc.action, Resource: tc.resource})
			assert.Equal(t, tc.allowed, d.Allowed, d.Reason)
		})
	}
}

// The other direction: every action the policy allows must correspond to a
// permission something actually enforces. An allow that matches nothing is a
// standing pre-authorisation for whatever is later created under that name.
//
// Checking only the gRPC surface is correct BECAUSE gRPC is the only surface a
// machine caller can reach — TestRESTIsUnreachableToMachineCallers below pins
// that. But the correct conclusion from "this family is REST-only" is NOT "the
// orchestrator does not need it"; it is "the orchestrator CANNOT have it, so if
// it needs it, that family needs a gRPC service".
func TestControlPolicyGrantsNothingBeyondTheEnforcedSurface(t *testing.T) {
	for _, stmt := range seeder.DefaultControlPolicy(controlTestRoot).Statement {
		if stmt.Effect != "allow" {
			continue
		}
		for _, action := range stmt.Action {
			t.Run(action, func(t *testing.T) {
				for _, permission := range grpcServicePermissions {
					if permission == action {
						return
					}
				}
				t.Errorf("%q is not a permission any gRPC method enforces; an allow that matches nothing is a standing pre-authorisation for whatever is later created under that name", action)
			})
		}
	}
}

// requiredCoreProvisioningMethods maps every permission-gated method on a
// core-provisioning service to its permission, excluding the peer-service
// reads that every instance serves.
func requiredCoreProvisioningMethods() map[string]string {
	out := make(map[string]string)
	for method, permission := range grpcServicePermissions {
		if permission == "" {
			continue
		}
		if _, isPeer := grpcPeerServiceMethods[method]; isPeer {
			continue
		}
		if _, isProvisioning := grpcCoreProvisioningServices[grpcServiceNameFromMethod(method)]; !isProvisioning {
			continue
		}
		out[method] = permission
	}
	return out
}

// grpcServiceNameFromMethod turns "/pkg.Service/Method" into "pkg.Service".
func grpcServiceNameFromMethod(method string) string {
	trimmed := strings.TrimPrefix(method, "/")
	idx := strings.LastIndex(trimmed, "/")
	if idx < 0 {
		return trimmed
	}
	return trimmed[:idx]
}

// The permission middleware on the REST management surface requires a resolved
// USER principal. An orchestrator is a machine and has none, so REST is closed
// to it entirely — a permission granted for a REST-only family can never be
// exercised by a machine caller, no matter what the policy says.
//
// This is pinned as a test because it is the fact that makes the coverage check
// above sufficient, and because it is not obvious from either map: the policy
// looks like it grants the capability, and the route looks like it accepts the
// permission.
func TestRESTIsUnreachableToMachineCallers(t *testing.T) {
	handler := middleware.PermissionMiddleware([]string{"workload-identity-federation:read"})(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }),
	)

	// A service principal: verified claims, a tenant, and deliberately no user.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workload-identity-federations", nil)
	req = req.WithContext(middleware.WithAuthContextValue(req.Context(), &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: 1},
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code,
		"if this ever passes, machine callers can reach REST and the gRPC-only coverage check above is no longer sufficient")
}
