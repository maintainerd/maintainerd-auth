# IDP-002: User and UserProfile gRPC handlers act on whatever `tenant_id` the request names — a service principal of tenant A can read and modify tenant B's users

> 🔁 **Duplicate of [IAM-001](../05-iam-pdp-grpc-federation/IAM-001-grpc-user-profile-wif-handlers-trust-request-tenant.md)** (lead review 2026-10-15). Fix and track on IAM-001; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [IAM-001](../05-iam-pdp-grpc-federation/IAM-001-grpc-user-profile-wif-handlers-trust-request-tenant.md) |
| Type | Security |
| Severity | Critical |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem (gRPC surface) |
| Component | `internal/user/handler_user_grpc.go`, `internal/user/handler_profile_grpc.go`, `internal/user/service_profile.go`; context `internal/server/grpc_interceptors.go`, `internal/server/grpc_permissions.go` |
| Standard | OWASP API1:2023 (BOLA) / ASVS V4.2.1 (tenant isolation); maintainerd's own gRPC tenant-boundary rule (`iam/grpc_helpers.go` `assertCallerMayActOnTenant`) |

## Summary
The gRPC interceptor authenticates the service token and evaluates the permission (`user:read`, `user:update`, …) against the **token's** tenant, then the user/profile handlers resolve the **request's** `tenant_id` and use it as the scope — nothing compares the two. IAM, tenant and client gRPC handlers enforce "a token may only act on its own tenant unless it is the system control plane"; the user and profile handlers do not. Any peer service holding `user:read` in its own tenant can list every tenant's users (emails, phones, external subjects, roles), and the profile RPCs ignore the tenant entirely. With the control plane enabled, `user:update` also allows cross-tenant `VerifyUserEmail`, `VerifyUserPhone`, `CompleteUserAccount`, `ForceUserPasswordChange`, `RemoveUserRole` and profile create/update/delete.

## Evidence
Request tenant is resolved and trusted:
`internal/user/handler_user_grpc.go:31-41, 336-346`
```go
func (h *UserGRPCHandler) ListUsers(ctx context.Context, req *authv1.ListUsersRequest) (*authv1.ListUsersResponse, error) {
	tenant, err := h.resolveTenant(ctx, req.GetTenantId())
	...
		TenantID:  tenant.TenantID,
...
func (h *UserGRPCHandler) resolveTenant(ctx context.Context, tenantUUID string) (*TenantServiceDataResult, error) {
	parsed, err := grpcUUID(tenantUUID, "Tenant UUID")
	...
	result, err := h.tenantResolver.GetByUUID(ctx, parsed)
```
Profile RPCs discard the tenant and call tenant-less services:
`internal/user/handler_profile_grpc.go:24-27, 43`
```go
if _, err := h.resolveTenant(ctx, req.GetTenantId()); err != nil {
	return nil, err
}
...
result, err := h.profileService.GetAll(ctx, userUUID, filter.FirstName, filter.LastName, filter.Email, …)
```
The interceptor uses `claims.TenantID` only for the PDP decision (`internal/server/grpc_interceptors.go:283-295`). Read RPCs (`ListUsers`, `GetUser`, `ListUserIdentities`, `ListUserRoles`, `ListUserProfiles`, `GetUserProfile`) are runtime methods (`grpc_permissions.go:104-124`), not in the administrative list (`:205-225`), so they are served whenever gRPC is enabled.
Contrast — the boundary implemented elsewhere: `internal/iam/grpc_helpers.go:95-113` (`assertCallerMayActOnTenant`: "this token may only act on its own tenant"), `internal/client/handler_client_grpc.go:589-600`, `internal/tenant/handler_tenant_grpc.go`.
Only `CreateUser`/`UpdateUser`/`SetUserStatus`/`DeleteUser`/`AssignUserRoles` are incidentally protected because they require an `on_behalf_of` actor whose `ValidateTenantAccess` fails cross-tenant.

## Impact / failure scenario
A tenant's backend service (or a compromised one) with a legitimately granted `user:read` policy enumerates all users of all tenants, including PII and federated subjects; with `user:update` it can mark arbitrary emails/phones verified in other tenants (feeding recovery-flow takeovers), force password changes, strip roles and edit profiles across tenants.

## Root cause
The tenant-boundary helper lives in `internal/iam` and was replicated into client/tenant handlers but never applied to `internal/user`'s gRPC handlers; profile services were written for the REST self-service path, where the user is implicit.

## Recommended fix
1. In both handlers, after `resolveTenant`, call a shared `assertCallerMayActOnTenant(ctx, tenant.TenantID)` (move it to a platform/shared package so `iam`, `client`, `tenant` and `user` use one implementation).
2. Make profile services take a `tenantID` and verify `profile.user.tenant_id == tenantID` (as the REST admin handlers do via `assertAdminTenantAccess`).
3. Add a contract test that enumerates every gRPC method carrying `tenant_id` and asserts a foreign-tenant token is refused (the repo already pins permission coverage in `grpc_control_policy_coverage_test.go`; extend it).

## Acceptance criteria
- [ ] A non-system service token for tenant A receives `PermissionDenied` for every User/UserProfile RPC naming tenant B.
- [ ] Profile RPCs refuse profiles of users outside the named tenant.
- [ ] The system control-plane principal retains cross-tenant access.

## Tests to add
- `handler_user_grpc_test.go` / `handler_profile_grpc_test.go`: claims tenant A, request tenant B → `PermissionDenied` (one sub-test per RPC).
- Profile service test: user of tenant B with tenant A scope → NotFound.

## Related
- 🔁 Duplicate of IAM-001 (area 05) — same root cause (User/UserProfile gRPC handlers trust the request tenant); IAM-001 also covers the WIF gRPC handlers. Fix once there.
- Area 05 (IAM/PDP/gRPC/WIF) — interceptor and control-policy coverage; the helper to share.
- IDP-005 (privilege hierarchy for user:update operations).

## Fix 2026-11-28
Fixed under [IAM-001](../05-iam-pdp-grpc-federation/IAM-001-grpc-user-profile-wif-handlers-trust-request-tenant.md#fix-2026-11-28). The User/UserProfile gRPC resolvers now enforce the tenant boundary, and profile RPCs refuse users outside the named tenant. gRPC `VerifyUserEmail`/`VerifyUserPhone` now also require a user actor (IDP-005).
