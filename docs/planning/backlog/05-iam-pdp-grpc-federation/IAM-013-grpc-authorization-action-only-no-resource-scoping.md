# IAM-013: gRPC management authorization checks only the action, so a grant cannot be limited to a tenant, role or permission set

| Field | Value |
|---|---|
| Status | 🟨 Partial (auth side done; core half deferred until core is built, see ADR-0006) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem (also standalone with GRPC_ENABLED) |
| Component | `internal/server/grpc_interceptors.go`, `internal/server/grpc_permissions.go`, `internal/iam/grpc_helpers.go`, `internal/iam/service_role.go` |
| Standard | plan/09 "Decisions locked here" 2/9; plan/16 "authz.Check(principal, action, resource) against an MRN"; NIST SP 800-53 AC-6 |

## Summary
Every permission-gated gRPC call is decided with `Resource: <RPC method path>`. The target tenant, role, permission or client is never part of the question. A policy can say "service S may call AddRolePermissions", but cannot say "only in tenant acme", "only on roles S owns" or "only S's own permissions". Combined with the system-tenant cross-tenant override, any system-tenant machine principal that is granted an action holds it **in every tenant**. Service actors are also exempt from the escalation containment rule when wiring roles, so "S may wire roles" means "S may attach any permission in the tenant (including `tenant:delete`) to any non-system role".

## Evidence
The resource is the method name. `internal/server/grpc_interceptors.go:290-295`
```go
decision := application.AuthorizationService.Authorize(ctx, iam.AuthzRequest{
    Principal: claims.Service, Action: permission, Resource: method, TenantID: claims.TenantID,
})
```
The system tenant is unconditionally cross-tenant. `internal/iam/grpc_helpers.go:102-114`
```go
if claims.TenantID == targetTenantID { return nil }
callerIsSystem, err := callerTenantIsSystem(ctx, tenantService, claims.TenantID)
...
if !callerIsSystem { return status.Error(codes.PermissionDenied, ...) }
```
Service actors skip containment by design. `internal/iam/service_role.go:791-793, 819-823`
```go
case actor.ServiceName != "":
    // Role wiring by the orchestrator — nothing user-scoped to validate.
...
if actorUser != nil { if err := s.assertNoPrivilegeEscalation(...) }
```
MRN resources and evaluation exist (`policy_evaluator.go:137-156`), but the interceptor never builds an MRN.

## Impact / failure scenario
In the ecosystem every maintainerd service is a system-tenant principal. Granting storage `user:read` (to resolve object owners) lets storage list users in every tenant. Granting a provisioning helper `role:permission:create` lets it hand any tenant permission to any role. Least privilege for machine principals, the owner's core expectation, cannot be expressed. The control policy uses `Resource: ["*"]` because nothing narrower is possible.

## Root cause
The gRPC gate was implemented before MRNs and reused the method path as an opaque resource. Tenant scoping was then bolted onto handlers as an all-or-nothing system override.

## Recommended fix
- Build an MRN per request in the interceptor or handler: `mrn:auth:<target-tenant-slug>::<resource-type>/<id>` (for example `role/<uuid>`, `client/<uuid>`). Authorize `(svc, action, mrn)`. Drop the blanket system-tenant override in favour of policies that name tenants explicitly (`mrn:auth:*::…` stays possible for core).
- For role wiring by services, constrain the attachable permissions to those whose API belongs to the calling service (AWS service-linked pattern), or require that the permissions be covered by the caller's own policy (permission boundary).
- Re-express the control policy with MRN resources (plan/auth README already flags this as possible hardening).

## Acceptance criteria
- [ ] A policy with resource `mrn:auth:acme::*` lets a service act on tenant acme only.
- [ ] A service actor cannot attach a permission belonging to another service's API unless its policy allows that permission's MRN.
- [ ] The existing control-plane coverage test (`grpc_control_policy_coverage_test.go`) passes with an MRN-scoped control policy.

## Tests to add
- Interceptor tests: same action, two target tenants, a policy scoped to one → allow and deny.
- `role_service_actor_test.go`: service actor attaching a foreign-service permission → forbidden.

## Related
IAM-001, IAM-002, IAM-008, IAM-015 (MRN tenant slug mutability).

## Fix 2026-11-28 (not done)
Not implemented. Building per-request MRNs (`mrn:auth:<tenant>::role/<uuid>`) in the interceptor and dropping the blanket system-tenant override changes what Core's control policy (`Resource:["*"]`) must say, and the role-wiring restriction would break the orchestrator's design (it wires roles for every service's permissions). Needs an owner decision on the MRN resource vocabulary for auth's own objects.

## Fix 2026-11-28
Not implemented: the industry-standard answer (resource-scoped authorization: every gRPC decision asked on an MRN naming the TARGET tenant/object, no blanket system-tenant override) changes what Core's control policy must say and touches every cross-tenant handler, so doing it safely needs a coordinated Core change. IAM-008's `policy:decision:query` already uses the MRN vocabulary below. Precise plan:
1. Vocabulary: `mrn:auth:<tenant-slug>::<type>/<uuid>` with types `tenant`, `role`, `permission`, `policy`, `service`, `api`, `client`, `user`; `mrn:auth:<tenant-slug>::*` for "anything in the tenant". Tenant slug comes from the tenant service (cache), never from the request.
2. Interceptor (`internal/server/grpc_interceptors.go`): keep the coarse check, but ask on `mrn:auth:<caller-tenant>::rpc/<Service>/<Method>` instead of the flat method path. The control policy's `Resource:["*"]` keeps matching (the evaluator treats `*` as universal), so Core is unaffected.
3. Handlers: replace the blanket override in `iam/grpc_helpers.go` (`callerTenantIsSystem` branch), `tenant/handler_tenant_grpc.go` (`grpcAuthorizeTenantManagement` system branch) and the client/user equivalents with one shared helper `authorizeTarget(ctx, action, targetTenantID, objectMRN)` that asks the PDP `(svc, action, mrn:auth:<target>::<type>/<uuid>)`. Same-tenant calls keep working as today; a system principal reaches another tenant only if its policy names it (`mrn:auth:acme::*`) or uses `*`.
4. Role wiring by service actors (`iam/service_role.go`): when a service attaches permissions to a role, require each permission's API to belong to the calling service, or the caller's policy to allow the permission's MRN `mrn:auth:<tenant>::permission/<name>` (permission boundary). Core's orchestrator keeps working through its `*` policy.
5. Re-express the setup control policy with MRN resources once Core is confirmed to work under it; keep `*` until then.
6. Tests: interceptor test with one action and two target tenants (policy scoped to one → allow/deny); `role_service_actor_test.go` foreign-service permission → forbidden; `grpc_control_policy_coverage_test.go` passing with an MRN-scoped control policy.

## Fix 2026-11-28 (follow-up)
Commit 6cead445. The auth-side part; Core untouched.
- The gRPC interceptor installs a call authorizer (`server.grpcCallAuthorizer`, carried as `middleware.GRPCCallAuthorizer`) after the coarse action check. It asks the PDP `(svc, <this call's action>, <concrete target MRN>)`.
- Tenant targets: the one gRPC tenant boundary `middleware.GRPCAssertCallerMayActOnTenant` (iam, client, user, profile and WIF handlers) no longer lets a system-tenant principal into another tenant on membership alone: its policy must allow the action on `mrn:auth:<tenant-name>::tenant/<tenant-uuid>`. The tenant handler's own system branches (`grpcAuthorizeTenantManagement`, `GetTenant`) apply the same check. No authorizer in the context fails closed.
- Role wiring by a service actor (`AddRolePermissions`): each permission needs the action allowed on `mrn:auth:<tenant>::permission/<name>` (permission boundary). Users keep the IAM-002 containment rule.
- Not done, on purpose: the coarse check still asks on the flat method path (moving it to `mrn:auth:<tenant>::rpc/...` would silently stop matching existing policies written with method-path resources); `ListTenants` for a system principal still lists every tenant (no per-row check).
- Core change needed (for Core, not done here): Core's control policy uses `Resource: ["*"]`, so it keeps working unchanged. For least privilege Core should issue per-service policies scoped to the tenants and permissions each service manages, for example `{"effect":"allow","action":["role:permission:create"],"resource":["mrn:auth:acme::*"]}` for tenant reach and `mrn:auth:acme::permission/storage:*` for which permissions a service may wire, then narrow the control policy from `*` to the MRN set it needs.
- Tests: `TestGRPCAssertCallerMayActOnTenant` (system tenant allowed only where the policy allows; no authorizer fails closed), `TestResolveIAMTenant_EnforcesTheTenantBoundary/the_system_tenant_may_NOT_act_where_its_policy_does_not_allow`, `TestRoleService_RolePermissions_ServiceActor/refuses_a_permission_its_policy_does_not_reach`, `TestGRPCCallAuthorizer_AsksAboutTheTarget` (server). Existing gRPC handler fixtures now install an allow-all authorizer, as the interceptor does. The deny cases fail on the old code (the system branch returned nil; service actors had no boundary).
- No DB change. Packages: platform/middleware, iam, tenant, client, server, app, tests/arch pass.

## Update 2026-12-06 (ADR-0006)
- **Core half deferred** until core is built. The contract core will code against is [`docs/integration/core.md`](../../../integration/core.md) §5, which gives the minimum action and MRN resource per use case and a least-privilege control policy to replace `Resource: ["*"]`.
- **Auth-side follow-ups split out:** IAM-028 (`RegisterControlService` cannot express MRN resources, and the default policy is `*` over `tenant:*`) and ECO-036 (always-step-up blocks a service principal from editing what it created; removing it is safe only after IAM-028).
- Decision recorded in [ADR-0006](../../../adr/0006-standalone-and-ecosystem-modes.md) §2.
