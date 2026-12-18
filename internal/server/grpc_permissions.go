package server

import (
	"strings"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
)

// grpcServicePermissions maps each SERVED gRPC method to the permission the
// caller's service account must hold. A value of "" means the method is
// service-account-authenticated but not PDP-gated (verification-style reads). The
// interceptor default-denies any maintainerd.auth.v1 method absent from this map
// (except bootstrap methods, see grpcBootstrapMethods), so this map defines the
// entire authenticated gRPC surface.
//
// Scope (deliberately narrow):
//   - CORE provisioning: tenant, service, api, permission, policy, role, client.
//   - Peer services / BFF: user + profile reads, authorization (PDP), introspection.
//
// Tenant OPERATIONAL settings (rate limit, audit, maintenance) ARE exposed to
// core via TenantSettingService — core owns tenant lifecycle and these are
// management, not security, concerns. SECURITY settings (password, MFA, lockout,
// session, token, threat, IP rules) are REST/console-only, as are tenant
// admin/UX/comms operations (branding, templates, email/SMS config, webhooks,
// IdP, registration flows, invites, audit browsing) — they are no longer
// declared in the proto at all, so there is nothing here to gate for them.
var grpcServicePermissions = map[string]string{
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "GetDefaultTenant"): "",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "ListTenants"):      "tenant:read",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "GetTenant"):        "tenant:read",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "CreateTenant"):     "tenant:create",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenant"):     "tenant:update",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantStatus"):  "tenant:update",
	// Its own action so core can suspend for billing without tenant:update
	// (IAM-033); the handler accepts only suspended and active.
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantBillingStatus"): "tenant:status:billing",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"):           "tenant:delete",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "ListTenantMembers"):      "tenant:read",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "AddTenantMember"):        "tenant:update",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole"): "tenant:update",
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "RemoveTenantMember"):     "tenant:update",
	// The owner invite has its own action, so granting it to core gives no
	// tenant:update (ECO-038).
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "InviteTenantOwner"): "tenant:owner:invite",

	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "GetMyPolicyBundle"):   "",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "ListServices"):        "service:read",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "GetService"):          "service:read",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "CreateService"):       "service:create",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "UpdateService"):       "service:update",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "SetServiceStatus"):    "service:update",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "DeleteService"):       "service:delete",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "AssignServicePolicy"): "service:policy:assign",
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "RemoveServicePolicy"): "service:policy:remove",

	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "ListAPIs"):     "api:read",
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "GetAPI"):       "api:read",
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "CreateAPI"):    "api:create",
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "UpdateAPI"):    "api:update",
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "SetAPIStatus"): "api:update",
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "DeleteAPI"):    "api:delete",

	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "ListPermissions"):     "permission:read",
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "GetPermission"):       "permission:read",
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "CreatePermission"):    "permission:create",
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "UpdatePermission"):    "permission:update",
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "SetPermissionStatus"): "permission:update",
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "DeletePermission"):    "permission:delete",

	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "ListPolicies"):       "policy:read",
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "GetPolicy"):          "policy:read",
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "ListPolicyServices"): "policy:read",
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "CreatePolicy"):       "policy:create",
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "UpdatePolicy"):       "policy:update",
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "SetPolicyStatus"):    "policy:update",
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "DeletePolicy"):       "policy:delete",

	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "ListRoles"):            "role:read",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "GetRole"):              "role:read",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "CreateRole"):           "role:create",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "UpdateRole"):           "role:update",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "SetRoleStatus"):        "role:update",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "DeleteRole"):           "role:delete",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "ListRolePermissions"):  "role:read",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "AddRolePermissions"):   "role:permission:create",
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "RemoveRolePermission"): "role:permission:delete",

	grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "Authorize"): "",
	// The runtime home of the bundle (IAM-031): served without the control plane.
	grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "GetMyPolicyBundle"): "",

	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "ListClients"):               "client:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "GetClient"):                 "client:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "GetClientSecret"):           "client:secret:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "RotateClientSecret"):        "client:secret:rotate",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "GetClientConfig"):           "client:config:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "CreateClient"):              "client:create",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "UpdateClient"):              "client:update",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "SetClientStatus"):           "client:update",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "DeleteClient"):              "client:delete",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "ListClientURIs"):            "client:uri:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "CreateClientURI"):           "client:uri:create",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "UpdateClientURI"):           "client:uri:update",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "DeleteClientURI"):           "client:uri:delete",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "ListClientAPIs"):            "client:api:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "AddClientAPIs"):             "client:api:create",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "RemoveClientAPI"):           "client:api:delete",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "ListClientAPIPermissions"):  "client:api:permission:read",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "AddClientAPIPermissions"):   "client:api:permission:create",
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "RemoveClientAPIPermission"): "client:api:permission:delete",

	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ListUsers"):               "user:read",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "GetUser"):                 "user:read",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "CreateUser"):              "user:create",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "UpdateUser"):              "user:update",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "SetUserStatus"):           "user:update",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "VerifyUserEmail"):         "user:update",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "VerifyUserPhone"):         "user:update",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "CompleteUserAccount"):     "user:update",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "DeleteUser"):              "user:delete",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ForceUserPasswordChange"): "user:update",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ListUserRoles"):           "user:read",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ListUserIdentities"):      "user:read",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "AssignUserRoles"):         "user:create",
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "RemoveUserRole"):          "user:create",

	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "ListUserProfiles"):      "user:read",
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "GetUserProfile"):        "user:read",
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "CreateUserProfile"):     "user:update",
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "UpdateUserProfile"):     "user:update",
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "SetDefaultUserProfile"): "user:update",
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "DeleteUserProfile"):     "user:delete",

	grpcMethod(authv1.OAuthIntrospectionService_ServiceDesc.ServiceName, "Introspect"): "",

	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "GetRateLimitConfig"):      "tenant-setting:read",
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateRateLimitConfig"):   "tenant-setting:update",
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "GetAuditConfig"):          "tenant-setting:read",
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateAuditConfig"):       "tenant-setting:update",
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "GetMaintenanceConfig"):    "tenant-setting:read",
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateMaintenanceConfig"): "tenant-setting:update",
}

var grpcStepUpMethods = map[string]struct{}{
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantStatus"): {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"):    {},
	// Role changes include the ownership transfer (TEN-003), step-up like REST.
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole"): {},
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "GetClientSecret"):        {},
	grpcMethod(authv1.ClientService_ServiceDesc.ServiceName, "RotateClientSecret"):     {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "SetUserStatus"):            {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "DeleteUser"):               {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ForceUserPasswordChange"):  {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "AssignUserRoles"):          {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "RemoveUserRole"):           {},
	// The audit config can switch off or purge the evidence trail (TEN-008).
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateAuditConfig"): {},

	// Role destruction stays human-only (grpcActorRequiredMethods); a bare
	// service token is refused before it gets here.
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "SetRoleStatus"): {},
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "DeleteRole"):    {},
}

// grpcDelegatedStepUpMethods need step-up when the call carries a delegated
// user (an RFC 8693 act token), as their REST twins do (tenant/routes.go,
// MTN-012, IAM-019). A bare service principal keeps the PDP-only path: its
// client_credentials token never carries acr=2, because reauthentication is a
// property of a human session (NIST SP 800-63B §4.3), and a machine is governed
// by its policy and the per-target MRN check instead (ECO-036). Together with
// grpcStepUpMethods this covers every mutating TenantService and
// TenantSettingService RPC (TestGRPCStepUp_TenantWritesHaveAStepUpDecision).
var grpcDelegatedStepUpMethods = map[string]struct{}{
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "CreateTenant"): {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenant"): {},
	// With role=owner it grants tenant-wide super-admin.
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "AddTenantMember"):    {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "RemoveTenantMember"): {},
	// A delegated operator suspends with step-up, as on REST; core's bare
	// token is judged by its policy (IAM-033).
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantBillingStatus"): {},
	// The invitee becomes the owner (tenant-wide super-admin).
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "InviteTenantOwner"): {},
	// Maintenance can lock the tenant out; the rate limit can disarm throttling.
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateRateLimitConfig"):   {},
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateMaintenanceConfig"): {},

	// Edits of IAM objects, gated with RequireStepUp on REST (IAM-019). Core
	// changes, disables and, where its policy grants :delete, removes the
	// first-party apps it provisioned (ECO-036); its default policy denies every
	// :delete. AssignServicePolicy and the role wiring (UpdateRole,
	// AddRolePermissions, RemoveRolePermission) are on neither list.
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "UpdateService"):          {},
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "SetServiceStatus"):       {},
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "DeleteService"):          {},
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "RemoveServicePolicy"):    {},
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "UpdateAPI"):                  {},
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "SetAPIStatus"):               {},
	grpcMethod(authv1.APIService_ServiceDesc.ServiceName, "DeleteAPI"):                  {},
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "UpdatePermission"):    {},
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "SetPermissionStatus"): {},
	grpcMethod(authv1.PermissionService_ServiceDesc.ServiceName, "DeletePermission"):    {},
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "UpdatePolicy"):            {},
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "SetPolicyStatus"):         {},
	grpcMethod(authv1.PolicyService_ServiceDesc.ServiceName, "DeletePolicy"):            {},
}

// grpcMutating reports whether an RPC changes state: every method except the
// Get* and List* reads. The cross-tenant rule asks it to decide step-up.
func grpcMutating(method string) bool {
	name := method[strings.LastIndex(method, "/")+1:]
	return !strings.HasPrefix(name, "Get") && !strings.HasPrefix(name, "List")
}

// grpcRequiresStepUp reports whether this call must present a fresh step-up.
func grpcRequiresStepUp(method string, delegated bool) bool {
	if _, always := grpcStepUpMethods[method]; always {
		return true
	}
	_, ifDelegated := grpcDelegatedStepUpMethods[method]
	return ifDelegated && delegated
}

// grpcActorRequiredMethods are the RPCs whose handlers change state ON BEHALF OF
// a human: the acting user is both the audit attribution and the subject of the
// membership/escalation guards (iam ValidateTenantAccess, tenant authorizeManager).
// A bare service token cannot satisfy them, so the interceptor rejects the call
// up front with one message naming the missing act (delegation) claim, rather than
// letting each handler fail with its own wording after the work has started.
//
// The role WIRING methods (CreateRole, UpdateRole, AddRolePermissions,
// RemoveRolePermission) are deliberately NOT listed: every maintainerd service
// ships its own roles/permissions for its routes, and the orchestrator — a
// SERVICE principal with a client_credentials token that can never carry a
// user — provisions them as behind-the-scenes wiring. The iam handlers admit a
// bare service principal for exactly those four, pinned to the token's own
// tenant (grpc_helpers.go iamRoleMutationActor). Role DESTRUCTION stays
// human-only: SetRoleStatus and DeleteRole remain here, as do all the tenant
// methods.
//
// Keep in sync with the handlers that resolve an actor from the token:
// iam/grpc_helpers.go iamActorUserUUID / iamRoleMutationActor and
// tenant/handler_tenant_grpc.go grpcActorUserID.
var grpcActorRequiredMethods = map[string]struct{}{
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"):           {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "AddTenantMember"):        {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole"): {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "RemoveTenantMember"):     {},

	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "SetRoleStatus"): {},
	grpcMethod(authv1.RoleService_ServiceDesc.ServiceName, "DeleteRole"):    {},

	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "AssignUserRoles"): {},
}

// grpcBootstrapMethods are the SetupService RPCs used by CORE to provision a
// system auth instance (system tenant + admin + control service). They cannot use
// the normal JWT/PDP path because no accounts or service principals exist at first
// boot; instead the interceptor gates them with the pre-shared SETUP_BOOTSTRAP_TOKEN
// (see authorizeSetupBootstrap), and the setup service locks them once the system
// tenant is active (ensureSetupOpen).
var grpcBootstrapMethods = map[string]struct{}{
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "GetSetupStatus"):         {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "CreateTenant"):           {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "CreateAdmin"):            {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "RegisterControlService"): {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureControlClient"):    {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureResourceAPI"):      {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureRole"):             {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureConsoleClient"):    {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "CompleteSetup"):          {},
}

// grpcAdministrativeMethods are the WRITE methods that live on an otherwise
// runtime service, and are refused when the control plane is off.
//
// UserService and UserProfileService are mixed: a peer service legitimately
// needs GetUser/ListUserProfiles to run itself, but the same services also
// create, delete and re-role users. gRPC registers whole services, so these two
// cannot be withheld by not registering them the way a pure administrative
// service is — the method has to be refused instead.
//
// Without this, turning on gRPC to obtain an authorization PDP would also expose
// user creation, deletion and role assignment, which is exactly the "take the
// dangerous surface to get the safe one" trade the split exists to remove.
var grpcAdministrativeMethods = map[string]struct{}{
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "CreateUser"):                   {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "UpdateUser"):                   {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "DeleteUser"):                   {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "SetUserStatus"):                {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "VerifyUserEmail"):              {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "VerifyUserPhone"):              {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "CompleteUserAccount"):          {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "ForceUserPasswordChange"):      {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "AssignUserRoles"):              {},
	grpcMethod(authv1.UserService_ServiceDesc.ServiceName, "RemoveUserRole"):               {},
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "CreateUserProfile"):     {},
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "UpdateUserProfile"):     {},
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "SetDefaultUserProfile"): {},
	grpcMethod(authv1.UserProfileService_ServiceDesc.ServiceName, "DeleteUserProfile"):     {},
}

// grpcCoreProvisioningServices are the gRPC services that exist so CORE can
// provision the maintainerd ecosystem: tenant records and their operational
// settings, the IAM primitives (service/api/permission/policy/role) and clients.
//
// They are served ONLY by the instance declared as the ecosystem's system IAM
// (config.InstanceRoleSystem). Core can provision many auth instances — one
// system IAM plus any number of ordinary, disposable instances a developer runs
// for their own application — and every one of them used to expose this whole
// surface. On an ordinary instance that surface is an orchestrator API nobody
// there is supposed to hold: a tenant admin who can reach the port is talking to
// the same RPCs core uses to mint tenants and clients. Ordinary instances are
// administered through the console/REST surface instead.
//
// Classification is by SERVICE, not by method, so a newly added RPC on one of
// these services is system-only by default. Opting a method out is a deliberate
// entry in grpcPeerServiceMethods.
// Workload identity federation: the trust rules that let a provisioned workload
// authenticate with a platform-issued identity instead of a credential the
// orchestrator had to mint and inject. Each RPC carries its own permission —
// creating a federation is a standing authorization grant, so it is not lumped
// in with reads.
var grpcWorkloadIdentityPermissions = map[string]string{
	grpcMethod(authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName, "ListWorkloadIdentityFederations"):  "workload-identity-federation:read",
	grpcMethod(authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName, "GetWorkloadIdentityFederation"):    "workload-identity-federation:read",
	grpcMethod(authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName, "CreateWorkloadIdentityFederation"): "workload-identity-federation:create",
	grpcMethod(authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName, "UpdateWorkloadIdentityFederation"): "workload-identity-federation:update",
	grpcMethod(authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName, "DeleteWorkloadIdentityFederation"): "workload-identity-federation:delete",
}

var grpcCoreProvisioningServices = map[string]struct{}{
	authv1.TenantService_ServiceDesc.ServiceName:        {},
	authv1.TenantSettingService_ServiceDesc.ServiceName: {},
	authv1.ServiceService_ServiceDesc.ServiceName:       {},
	authv1.APIService_ServiceDesc.ServiceName:           {},
	authv1.PermissionService_ServiceDesc.ServiceName:    {},
	authv1.PolicyService_ServiceDesc.ServiceName:        {},
	authv1.RoleService_ServiceDesc.ServiceName:          {},
	authv1.ClientService_ServiceDesc.ServiceName:        {},
	// Registering a federation says "tokens from this issuer may act as this
	// client". On an ordinary instance that is an orchestrator capability nobody
	// there should hold.
	authv1.WorkloadIdentityFederationService_ServiceDesc.ServiceName: {},
}

// grpcPeerServiceMethods live on a core-provisioning service but are read-only
// calls a PEER SERVICE makes to run itself, not provisioning: a service fetching
// its own policy bundle, or resolving the instance's default tenant. Every auth
// instance has peer services, so restricting these to the system instance would
// break the ordinary instances rather than protect them.
//
// Both are already "" in grpcServicePermissions — service-account-authenticated,
// non-mutating. Do not add a mutating RPC here.
var grpcPeerServiceMethods = map[string]struct{}{
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "GetMyPolicyBundle"): {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "GetDefaultTenant"):   {},
}

// grpcSystemInstanceOnlyMethods are system-only RPCs that sit on a service which
// is otherwise available to every instance.
//
// RegisterControlService registers CORE ITSELF (and later maintainerd-docker,
// maintainerd-k8s, …) as a service principal of this IAM. That only ever means
// something on the ecosystem's system IAM; on an ordinary instance it would
// install an ecosystem control principal in a developer's throwaway IAM. The
// rest of SetupService stays open to any role because it is how core bootstraps
// EVERY instance it provisions, and it is separately gated by the per-instance
// single-use bootstrap credential and locked once the system tenant is active.
var grpcSystemInstanceOnlyMethods = map[string]struct{}{
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "RegisterControlService"): {},
	// The orchestrator-provisioning RPCs install the ecosystem's control principal
	// and its policy. On an ordinary, disposable instance that is an orchestrator
	// takeover surface in a developer's throwaway IAM, so they are confined to the
	// instance declared as the ecosystem's system IAM — the same reasoning as
	// RegisterControlService, which they complete.
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureControlClient"): {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureResourceAPI"):   {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureRole"):          {},
	grpcMethod(authv1.SetupService_ServiceDesc.ServiceName, "EnsureConsoleClient"): {},
}

// grpcRequiresSystemInstance reports whether method may only be served by the
// ecosystem's system auth instance.
func grpcRequiresSystemInstance(method string) bool {
	if _, peer := grpcPeerServiceMethods[method]; peer {
		return false
	}
	if _, systemOnly := grpcSystemInstanceOnlyMethods[method]; systemOnly {
		return true
	}
	_, coreProvisioning := grpcCoreProvisioningServices[grpcServiceOfMethod(method)]
	return coreProvisioning
}

// grpcServiceOfMethod extracts the service name from a "/pkg.Service/Method"
// path, returning "" for anything that is not one — an unparsable path must not
// accidentally match a service entry.
func grpcServiceOfMethod(method string) string {
	trimmed := strings.TrimPrefix(method, "/")
	if len(trimmed) == len(method) {
		return ""
	}
	slash := strings.LastIndex(trimmed, "/")
	if slash <= 0 {
		return ""
	}
	return trimmed[:slash]
}

func grpcMethod(service string, method string) string {
	return "/" + service + "/" + method
}

// The workload-identity permissions are merged into the enforced map rather than
// written inline, so the federation surface is declared in one place next to the
// reasoning for it and cannot be half-registered.
func init() {
	for method, permission := range grpcWorkloadIdentityPermissions {
		grpcServicePermissions[method] = permission
	}
}

// grpcPDPMethods are the decision-point calls: the ones a service makes on its
// own request path, and the ones PDP_RATE_LIMIT_PER_MINUTE may budget apart
// from orchestration, so a hot PDP path cannot starve a CreateTenant.
var grpcPDPMethods = map[string]struct{}{
	grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "Authorize"):         {},
	grpcMethod(authv1.AuthorizationService_ServiceDesc.ServiceName, "GetMyPolicyBundle"): {},
	grpcMethod(authv1.ServiceService_ServiceDesc.ServiceName, "GetMyPolicyBundle"):       {},
	grpcMethod(authv1.OAuthIntrospectionService_ServiceDesc.ServiceName, "Introspect"):   {},
}
