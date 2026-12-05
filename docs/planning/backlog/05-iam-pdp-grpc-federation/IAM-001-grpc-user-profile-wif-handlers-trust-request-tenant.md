# IAM-001: gRPC UserService, UserProfileService and WorkloadIdentityFederationService act on whatever tenant the request names, so callers can reach other tenants

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Critical |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/handler_user_grpc.go`, `internal/user/handler_profile_grpc.go`, `internal/user/service_profile.go`, `internal/federation/handler_workload_identity_federation_grpc.go`, `internal/server/grpc_interceptors.go` |
| Standard | OWASP API1:2023 (BOLA); OWASP ASVS 4.0.3 V4.2.1; plan/16-security-baseline.md "Tenant isolation in every query" |

## Summary
The gRPC interceptor runs the PDP against the **caller's own** tenant, then hands off to the handler. The IAM, client and tenant gRPC handlers then check that the tenant named in the request is the caller's own tenant (or that the caller is in the system tenant). The user, user-profile and workload-identity-federation handlers never make that check. As a result, a service principal in tenant B that holds `user:read` in tenant B can read tenant A's users, roles and identities. It can read any user's profiles with no tenant check at all. On the control plane it can also create federations bound to tenant A's clients.

## Evidence
Interceptor: the decision uses the token's tenant, and the target tenant is never compared. `internal/server/grpc_interceptors.go:290-295`
```go
decision := application.AuthorizationService.Authorize(ctx, iam.AuthzRequest{
    Principal: claims.Service,
    Action:    permission,
    Resource:  method,
    TenantID:  claims.TenantID,
})
```
The IAM handlers do the boundary check (`internal/iam/grpc_helpers.go:79-115`, `assertCallerMayActOnTenant`). The client handler does it too (`internal/client/handler_client_grpc.go:580-617`). The user handler does not. `internal/user/handler_user_grpc.go:336-346`
```go
func (h *UserGRPCHandler) resolveTenant(ctx context.Context, tenantUUID string) (*TenantServiceDataResult, error) {
    parsed, err := grpcUUID(tenantUUID, "Tenant UUID")
    ...
    result, err := h.tenantResolver.GetByUUID(ctx, parsed)
    ...
    return result, nil
}
```
`ListUsers` (`:31-58`), `GetUser` (`:61-78`), `ListUserRoles` (`:222`) and `ListUserIdentities` (`:250`) scope the query by the tenant from the request.

The profile handler resolves the tenant and **discards** it. The service then looks up the user by UUID only. `internal/user/handler_profile_grpc.go:25,42`
```go
if _, err := h.resolveTenant(ctx, req.GetTenantId()); err != nil {
...
result, err := h.profileService.GetAll(ctx, userUUID, filter.FirstName, ...)
```
`internal/user/service_profile.go:380,445`: `s.userRepo.FindByUUID(userUUID)`, with no tenant predicate.

The federation handler has the same shape. `internal/federation/handler_workload_identity_federation_grpc.go:168-178` resolves the request UUID with no caller comparison. Its doc comment (`:28-31`) claims "a caller cannot name a federation outside its own tenant", which is false.

These are runtime methods. `UserService` and `UserProfileService` are not in `grpcAdministrativeServices` or `grpcCoreProvisioningServices` (`internal/server/grpc.go:168-179`, `grpc_permissions.go:257-270`). They are therefore served on every instance with `GRPC_ENABLED=true`, where mTLS is optional (`config.go:171`).

How the attack works:
1. A tenant-B admin uses the REST console to create a service, a policy that allows `user:read` on `/maintainerd.auth.v1.UserService/*`, and an m2m client bound to that service.
2. They mint a client_credentials token. Its `svc` and `tenant_id` both point to B.
3. They call `ListUsers{tenant_id: <A's UUID>}`. Tenant UUIDs are not secret: every access token tenant A issues carries `tenant_id`.
4. The PDP allows the call based on B's policy. The handler then lists A's users.

## Impact / failure scenario
Any tenant reads every other tenant's user directory: usernames, emails, phones, roles and linked identities. Profiles of any user on the instance can be read by UUID. On a system instance with the control plane enabled, the same gap lets the caller create, update or delete profiles of any user. It also lets the caller register a workload-identity federation whose issuer it controls against another tenant's client. That mints keyless tokens for that client.

## Root cause
The tenant-boundary check exists as handler-local helpers that were copied into some gRPC packages (iam, client, tenant) and not others. Nothing at the interceptor level ties the request's tenant to the token's tenant.

## Recommended fix
- Make one shared helper in `internal/platform/middleware` (next to `GRPCActorOrService`), for example `GRPCAssertTenantAccess(ctx, targetTenantID, systemResolver)`. Call it from every `resolveTenant` in user, profile, federation, iam, client and tenant. Delete the copies.
- Profile service: take `tenantID` and add `user_identities.tenant_id = ?` (or the user→tenant join) to `GetAll`, `GetByUUID` and every write.
- Longer term: let the interceptor reject any request whose `tenant_id` field differs from the token tenant unless the caller is in the system tenant. Do this with a proto option or a request interface (`GetTenantId()`), so a new handler cannot forget the check.

## Acceptance criteria
- [ ] Every gRPC handler that accepts a `tenant_id` rejects a non-system caller whose token tenant differs, returning `PermissionDenied`.
- [ ] Profile reads and writes are scoped to the target tenant at the query layer.
- [ ] The doc comment in the federation gRPC handler matches the behaviour.

## Tests to add
- Table test across every gRPC method that has a `tenant_id` field: a tenant-B token targeting tenant A gets `PermissionDenied`, and a system-tenant token gets OK. Generate the method list from `grpcServicePermissions` so new methods are covered automatically.
- `UserProfileGRPCHandler`: a profile of a user in another tenant returns NotFound.
- The federation gRPC handler has no tests today. Add create/list/update/delete tests that cover the cross-tenant case.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-002](../06-idp-users-privacy/IDP-002-user-and-profile-grpc-cross-tenant-access.md)
IAM-013 (the gRPC PDP cannot scope by tenant/resource). Area 06 (users/IdP) for the profile service layer. Area 04 (tenancy) for the shared tenant guard.

## Fix 2026-11-28
- **Tenant boundary** — `internal/server/grpc.go`: new `assertGRPCCallerMayActOnTenant` (same rule as `iam.assertCallerMayActOnTenant`: the token's own tenant, or any tenant if the token belongs to the system tenant; otherwise `PermissionDenied`). `userTenantResolver` (UserService + UserProfileService) and `federationTenantResolver` (WorkloadIdentityFederationService) call it after resolving the tenant, so every RPC on those three services is covered at the one place they get their tenant from. The recommended shared helper in `internal/platform/middleware` was not used because that package was being edited by another fix at the same time; the iam/client copies were left as they are.
- **Profiles** — `UserProfileGRPCHandler` now takes the `UserService` and, through `tenantUserUUID`, refuses a user outside the resolved tenant (`UserService.GetByUUID(user, tenant)` → NotFound) before any profile call. Same check as the REST admin path (`ProfileHandler.assertAdminTenantAccess`); the profile service still checks the profile belongs to the user. Done at the handler rather than by adding `tenantID` to every `ProfileService` method, which would have changed 12 REST/gRPC call sites for the same result.
- Federation handler doc comment now describes where the boundary is enforced.
- Preserved: system-tenant (control-plane) tokens keep cross-tenant access; same-tenant calls are unchanged.
- Tests: `TestGRPCTenantBoundary_ForeignTenantRefusedOnEveryMethod` (iterates the generated service descriptors of all three services, so new RPCs are covered; also fails if an RPC has no `tenant_id`), `TestGRPCTenantBoundary_Resolvers`, `TestUserProfileGRPCHandler_RefusesUserOutsideTenant`. All fail without the fix.
- Not covered: `clientTenantResolver` has no `GetSystem`, so the client gRPC handler's own check refuses system-tenant cross-tenant calls (fails closed). This existed before and was left alone.
