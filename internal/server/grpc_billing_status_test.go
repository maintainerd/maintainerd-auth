package server

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
)

// IAM-033 through the interceptor, with the real default policy: core's bare
// token reaches the billing status change without step-up, and every other
// tenant status, edit and destruction stays out of reach.
func TestGRPCBillingStatusFollowsTheControlPolicy(t *testing.T) {
	initServerTestJWTKeys(t)
	withSystemControlPlane(t)
	tenantUUID := uuid.New()
	newApp := func(docs ...iam.PolicyDocument) *Application {
		return &Application{AuthorizationService: policyGRPCAuthz{docs: docs}, TenantRefs: staticServerTenantRef{id: 1, id2uuid: tenantUUID}}
	}
	def := newApp(defaultControlPolicy()...)
	call := func(app *Application, name, delegatingUser string) error {
		method := grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, name)
		_, err := authenticateAndAuthorizeGRPC(machineEditToken(t, tenantUUID, delegatingUser, jwt.ACRLevel1), app, newGRPCLimiter(10, time.Minute), method)
		return err
	}

	assert.NoError(t, call(def, "SetTenantBillingStatus", ""), "core suspends for billing with its bare token")

	assert.True(t, isStepUpDenial(call(def, "SetTenantStatus", "")), "any other status stays with a stepped-up human")
	assert.True(t, isStepUpDenial(call(def, "DeleteTenant", "")), "tenant destruction")
	for _, name := range []string{"UpdateTenant", "AddTenantMember", "RemoveTenantMember"} {
		err := call(def, name, "")
		assert.Equal(t, codes.PermissionDenied, status.Code(err), name)
		assert.False(t, isStepUpDenial(err), "%s: refused by the policy (no tenant:update), not by step-up", name)
	}

	readOnly := newApp(iam.PolicyDocument{Version: "v1", Statement: []iam.PolicyStatement{
		{Effect: "allow", Action: []string{"tenant:read"}, Resource: []string{"*"}},
	}})
	assert.Equal(t, codes.PermissionDenied, status.Code(call(readOnly, "SetTenantBillingStatus", "")), "a lesser grant")

	assert.True(t, isStepUpDenial(call(def, "SetTenantBillingStatus", uuid.NewString())), "a delegated user still steps up")
}

// The billing action, on the MRN the handler asks about: any customer tenant,
// and nothing else. It does not imply tenant:update or tenant:delete.
func TestDefaultControlPolicyScopesBillingToTenants(t *testing.T) {
	const acme = "mrn:auth:acme::tenant/0b7c6c5e-6a40-4f0e-9a51-5b2c2a1f8d10"
	for _, tc := range []struct {
		name, action, resource string
		allowed                bool
	}{
		{"suspend a customer tenant", "tenant:status:billing", acme, true},
		{"the RPC surface", "tenant:status:billing", "/maintainerd.auth.v1.TenantService/SetTenantBillingStatus", true},
		{"rename or set another status", "tenant:update", acme, false},
		{"delete the tenant", "tenant:delete", acme, false},
		{"another service's resource", "tenant:status:billing", "mrn:storage:acme::bucket/x", false},
		{"a legacy flat resource", "tenant:status:billing", "auth:tenant", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := iam.Evaluate(defaultControlPolicy(), iam.AuthzRequest{Action: tc.action, Resource: tc.resource})
			assert.Equal(t, tc.allowed, d.Allowed, d.Reason)
		})
	}

	// An owner's statements can scope billing to one tenant: another is denied.
	scoped := []iam.PolicyDocument{{Version: "v1", Statement: []iam.PolicyStatement{
		{Effect: "allow", Action: []string{"tenant:status:billing"}, Resource: []string{"mrn:auth:acme::tenant/*", seeder.ControlRPCSurface}},
	}}}
	assert.True(t, iam.Evaluate(scoped, iam.AuthzRequest{Action: "tenant:status:billing", Resource: acme}).Allowed)
	assert.False(t, iam.Evaluate(scoped, iam.AuthzRequest{Action: "tenant:status:billing", Resource: "mrn:auth:globex::tenant/1"}).Allowed, "another tenant")
	assert.False(t, iam.Evaluate(scoped, iam.AuthzRequest{Action: "tenant:update", Resource: acme}).Allowed, "billing does not imply tenant:update")
}
