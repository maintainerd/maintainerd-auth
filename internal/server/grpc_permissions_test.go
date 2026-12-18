package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// TestGRPCServicePermissions_EveryAppRPCIsRegistered walks every RPC defined in
// the maintainerd.auth.v1 proto package and asserts it is present in
// grpcServicePermissions or grpcBootstrapMethods. Without this guard, adding a
// new RPC to a proto/handler without a matching registry entry would silently
// expose a fully unauthenticated endpoint — the opposite of the documented
// default-deny.
//
// There is deliberately no "unregistered service" allowlist any more. It used to
// exempt the twelve REST-only services whose RPCs the contract declared but no
// handler served; those service blocks are gone from the protos, so every RPC
// that reaches this loop is one the server actually answers and every one of
// them must be classified.
func TestGRPCServicePermissions_EveryAppRPCIsRegistered(t *testing.T) {
	const authPackage = "maintainerd.auth.v1"
	checked := 0

	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if fd.Package() != authPackage {
			return true
		}
		services := fd.Services()
		for i := 0; i < services.Len(); i++ {
			svc := services.Get(i)
			serviceName := string(svc.FullName())
			methods := svc.Methods()
			for j := 0; j < methods.Len(); j++ {
				method := grpcMethod(serviceName, string(methods.Get(j).Name()))
				checked++
				_, registered := grpcServicePermissions[method]
				_, bootstrap := grpcBootstrapMethods[method]
				if !registered && !bootstrap {
					t.Errorf("RPC %s has no grpcServicePermissions entry and is not a bootstrap method; the authz interceptor default-denies it. Add a permission string (\"\" for a service-account-only read) or a grpcBootstrapMethods entry — and if the RPC is not meant to be served at all, delete it from the proto rather than shipping an UNIMPLEMENTED promise.", method)
				}
			}
		}
		return true
	})

	// Guard against the discovery loop silently finding nothing (e.g. descriptors
	// not linked), which would make the whole test vacuously pass.
	assert.Greater(t, checked, 80, "expected to discover the full maintainerd.auth.v1 RPC surface")
}

// The admin/UX/comms surfaces are REST control-plane only. They must not come
// back as bare proto declarations: this test used to assert only that they had no
// entry in grpcServicePermissions, which was satisfied by a service that was
// declared, unregistered and answering UNIMPLEMENTED — exactly the state being
// fixed. Assert on the contract itself instead, so re-adding one of these
// services forces a handler (TestGRPCContractIsFullyServed) and a permission
// entry (TestGRPCServicePermissions_EveryAppRPCIsRegistered) in the same change.
func TestGRPCContract_RESTOnlyServicesAreNotDeclared(t *testing.T) {
	declared := make(map[string]struct{})
	for _, name := range grpcContractServiceNames(t) {
		declared[name] = struct{}{}
	}
	require.NotEmpty(t, declared, "the generated auth protos must be linked into this test binary")

	for _, name := range []string{
		"AuthEventService",
		"BrandingService",
		"EmailConfigService",
		"EmailTemplateService",
		"IPRestrictionRuleService",
		"IdentityProviderService",
		"InviteService",
		"RegistrationFlowService",
		"SMSConfigService",
		"SMSTemplateService",
		"SecuritySettingService",
		"WebhookEndpointService",
	} {
		t.Run(name, func(t *testing.T) {
			_, found := declared["maintainerd.auth.v1."+name]
			assert.False(t, found, "REST-only surface must not be declared in the gRPC contract unless a handler is registered for it")
		})
	}
}

func TestGRPCServicePermissions_UserProfilesArePolicyGated(t *testing.T) {
	for method, expected := range map[string]string{
		"ListUserProfiles":      "user:read",
		"GetUserProfile":        "user:read",
		"CreateUserProfile":     "user:update",
		"UpdateUserProfile":     "user:update",
		"SetDefaultUserProfile": "user:update",
		"DeleteUserProfile":     "user:delete",
	} {
		t.Run(method, func(t *testing.T) {
			permission, protected := grpcServicePermissions[grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, method)]

			assert.True(t, protected)
			assert.Equal(t, expected, permission)
		})
	}
}

func TestGRPCServicePermissions_VerificationReadsStayServiceAccountOnly(t *testing.T) {
	for name, method := range map[string]string{
		"authorize":         grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "Authorize"),
		"introspect":        grpcMethod(authv1.OAuthIntrospectionService_ServiceDesc.ServiceName, "Introspect"),
		"defaultTenant":     grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "GetDefaultTenant"),
		"getMyPolicyBundle": grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "GetMyPolicyBundle"),
		"runtimeBundle":     grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "GetMyPolicyBundle"),
	} {
		t.Run(name, func(t *testing.T) {
			permission, protected := grpcServicePermissions[method]

			assert.True(t, protected)
			assert.Empty(t, permission)
		})
	}
}

// IAM-019 and ECO-036: the IAM edits REST gates with RequireStepUp need step-up
// on gRPC whenever a delegated user is behind the call. A bare service token is
// governed by its policy instead (it can never carry acr=2), so core can change
// what it provisioned. Role destruction stays always-step-up and human-only.
func TestGRPCStepUp_AlignedWithRESTIAMEdits(t *testing.T) {
	for _, m := range []struct{ svc, method string }{
		{authv1.ServiceService_ServiceDesc.ServiceName, "UpdateService"},
		{authv1.ServiceService_ServiceDesc.ServiceName, "SetServiceStatus"},
		{authv1.ServiceService_ServiceDesc.ServiceName, "DeleteService"},
		{authv1.ServiceService_ServiceDesc.ServiceName, "RemoveServicePolicy"},
		{authv1.APIService_ServiceDesc.ServiceName, "UpdateAPI"},
		{authv1.APIService_ServiceDesc.ServiceName, "SetAPIStatus"},
		{authv1.APIService_ServiceDesc.ServiceName, "DeleteAPI"},
		{authv1.PermissionService_ServiceDesc.ServiceName, "UpdatePermission"},
		{authv1.PermissionService_ServiceDesc.ServiceName, "SetPermissionStatus"},
		{authv1.PermissionService_ServiceDesc.ServiceName, "DeletePermission"},
		{authv1.PolicyService_ServiceDesc.ServiceName, "UpdatePolicy"},
		{authv1.PolicyService_ServiceDesc.ServiceName, "SetPolicyStatus"},
		{authv1.PolicyService_ServiceDesc.ServiceName, "DeletePolicy"},
	} {
		method := grpcMethod(m.svc, m.method)
		assert.True(t, grpcRequiresStepUp(method, true), "%s: a delegated user must step up", m.method)
		assert.False(t, grpcRequiresStepUp(method, false), "%s: a bare service token is judged by its policy", m.method)
	}
	for _, name := range []string{"SetRoleStatus", "DeleteRole"} {
		method := grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, name)
		assert.True(t, grpcRequiresStepUp(method, false), name)
		_, human := grpcActorRequiredMethods[method]
		assert.True(t, human, "%s stays human-only", name)
	}
	// Core's provisioning calls (grep ../maintainerd internal/authctrl, setup).
	for _, m := range []struct{ svc, method string }{
		{authv1.ServiceService_ServiceDesc.ServiceName, "CreateService"},
		{authv1.ServiceService_ServiceDesc.ServiceName, "AssignServicePolicy"},
		{authv1.APIService_ServiceDesc.ServiceName, "CreateAPI"},
		{authv1.PermissionService_ServiceDesc.ServiceName, "CreatePermission"},
		{authv1.PolicyService_ServiceDesc.ServiceName, "CreatePolicy"},
		{authv1.ClientService_ServiceDesc.ServiceName, "CreateClient"},
		{authv1.RoleService_ServiceDesc.ServiceName, "CreateRole"},
		{authv1.RoleService_ServiceDesc.ServiceName, "UpdateRole"},
		{authv1.RoleService_ServiceDesc.ServiceName, "AddRolePermissions"},
		{authv1.RoleService_ServiceDesc.ServiceName, "RemoveRolePermission"},
	} {
		assert.False(t, grpcRequiresStepUp(grpcMethod(m.svc, m.method), true), m.method)
	}
}

// ECO-036: the owner decisions keep tenant destruction, membership and the
// audit config with a delegated operator who has stepped up. They must stay on
// the always list, so no policy grant alone can reach them.
func TestGRPCStepUp_TenantDestructionMembersAndAuditStayAlways(t *testing.T) {
	for _, m := range []string{
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole"),
		grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateAuditConfig"),
		grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "GetClientSecret"),
		grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "RotateClientSecret"),
	} {
		assert.True(t, grpcRequiresStepUp(m, false), m)
	}
	for _, m := range []string{
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "AddTenantMember"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "RemoveTenantMember"),
	} {
		_, human := grpcActorRequiredMethods[m]
		assert.True(t, human, "%s needs a delegated operator", m)
	}
}

// The two lists must not overlap: a method on both would read as
// delegated-only to a reviewer while the always list silently wins.
func TestGRPCStepUp_ListsAreDisjoint(t *testing.T) {
	for m := range grpcDelegatedStepUpMethods {
		_, both := grpcStepUpMethods[m]
		assert.False(t, both, m)
		_, served := grpcServicePermissions[m]
		assert.True(t, served, "%s is not a served method", m)
	}
}

// TEN-008: the audit config can switch off or purge the evidence trail, so its
// gRPC write needs step-up like SetTenantStatus; the operational settings do not.
func TestGRPCStepUp_AuditConfigWrite(t *testing.T) {
	_, gated := grpcStepUpMethods[grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateAuditConfig")]
	assert.True(t, gated)
	_, gated = grpcStepUpMethods[grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateRateLimitConfig")]
	assert.False(t, gated)
}

// TEN-003: member role changes carry the ownership transfer, step-up like REST.
func TestGRPCStepUp_TenantMemberRoleChange(t *testing.T) {
	_, gated := grpcStepUpMethods[grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole")]
	assert.True(t, gated)
}

// MTN-012: REST step-up gates every tenant and tenant-setting write. Every
// mutating RPC of the two services needs a step-up decision too: always, or
// whenever a delegated user is behind the call. A new write RPC fails here
// until it gets one.
func TestGRPCStepUp_TenantWritesHaveAStepUpDecision(t *testing.T) {
	for _, sd := range []grpc.ServiceDesc{authv1.TenantService_ServiceDesc, authv1.TenantSettingService_ServiceDesc} {
		for _, m := range sd.Methods {
			if strings.HasPrefix(m.MethodName, "Get") || strings.HasPrefix(m.MethodName, "List") {
				continue
			}
			method := grpcMethod(sd.ServiceName, m.MethodName)
			assert.True(t, grpcRequiresStepUp(method, true), "%s: a delegated user must step up, as on REST", method)
		}
	}
	// A bare service principal keeps the PDP-only path for provisioning.
	for _, name := range []string{"CreateTenant", "UpdateTenant", "AddTenantMember", "RemoveTenantMember"} {
		assert.False(t, grpcRequiresStepUp(grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, name), false), name)
	}
	for _, name := range []string{"UpdateRateLimitConfig", "UpdateMaintenanceConfig"} {
		assert.False(t, grpcRequiresStepUp(grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, name), false), name)
	}
}

// MTN-012 through the interceptor: a delegated acr=1 credential is refused on a
// tenant write; the same write with a bare service token reaches the PDP.
func TestGRPCStepUp_DelegatedTenantWrites(t *testing.T) {
	initServerTestJWTKeys(t)
	withSystemControlPlane(t)
	tenantUUID := uuid.New()
	token := func(delegatingUser string, acr string, authTime time.Time) context.Context {
		extra := map[string]any{"tenant_id": tenantUUID.String()}
		sub := "svc-core"
		if delegatingUser != "" {
			sub = delegatingUser
			extra[grpcActClaim] = map[string]any{"sub": "client-1"}
		}
		tok, err := jwt.GenerateAccessTokenWithOptions(sub, "read", "https://auth.example.com", "client-1", "client-1", "provider-1", &jwt.AccessTokenOptions{
			Service: "core", SubjectType: "service", ACR: acr, AuthTime: authTime, ExtraClaims: extra,
		})
		require.NoError(t, err)
		return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+tok))
	}
	app := &Application{AuthorizationService: mockGRPCAuthz{allowed: true}, TenantRefs: staticServerTenantRef{id: 1, id2uuid: tenantUUID}}
	stepUpDenied := func(err error) bool {
		return status.Code(err) == codes.PermissionDenied && strings.Contains(status.Convert(err).Message(), "step-up")
	}
	user := uuid.NewString()

	for _, m := range []string{
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "AddTenantMember"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "RemoveTenantMember"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenant"),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "CreateTenant"),
		grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateRateLimitConfig"),
		grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateMaintenanceConfig"),
	} {
		_, err := authenticateAndAuthorizeGRPC(token(user, jwt.ACRLevel1, time.Now()), app, newGRPCLimiter(10, time.Minute), m)
		assert.True(t, stepUpDenied(err), "%s: delegated acr=1 must be refused for step-up, got %v", m, err)

		_, err = authenticateAndAuthorizeGRPC(token(user, jwt.ACRLevel2, time.Now()), app, newGRPCLimiter(10, time.Minute), m)
		assert.False(t, stepUpDenied(err), "%s: a fresh step-up passes the gate, got %v", m, err)
	}

	_, err := authenticateAndAuthorizeGRPC(token("", jwt.ACRLevel1, time.Time{}), app, newGRPCLimiter(10, time.Minute),
		grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "CreateTenant"))
	assert.NoError(t, err, "a bare control-plane service token still provisions tenants")
}
