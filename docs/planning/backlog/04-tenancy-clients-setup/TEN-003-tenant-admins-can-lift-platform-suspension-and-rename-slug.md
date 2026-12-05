# TEN-003: A tenant's own admins can lift a platform suspension and rename the tenant's DNS slug

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both (worse in Ecosystem: core is supposed to own tenant lifecycle) |
| Component | `internal/tenant/handler_tenant.go` (`Update`, `SetStatus`), `internal/tenant/service_member.go` (`CanManageTenant`), `internal/tenant/service_tenant.go`, `internal/setup/seeder/004_permission.go` |
| Standard | OWASP ASVS 5.0 V8.2 (function-level authorization), CWE-285 |

## Summary
Tenant status (`active`/`inactive`/`suspended`/`pending`) and the tenant name (its public DNS subdomain) are platform-level lifecycle fields. Creating and deleting a tenant is correctly limited to system-tenant members. Updating status and name is not: any member of the target tenant who holds `tenant:update` may do it, and every regular tenant's super-admin is seeded with `tenant:update`. A tenant the platform operator suspended can therefore reactivate itself, and can pick any free subdomain, which bypasses the operator's control over tenant names.

## Evidence
`internal/tenant/routes.go:62-66` — both routes require only `tenant:update` plus step-up:
```go
r.With(middleware.PermissionMiddleware([]string{"tenant:update"}), middleware.RequireStepUp).
	Put("/{tenant_uuid}", tenantHandler.Update)
r.With(middleware.PermissionMiddleware([]string{"tenant:update"}), middleware.RequireStepUp).
	Put("/{tenant_uuid}/status", tenantHandler.SetStatus)
```
`internal/tenant/handler_tenant.go:568-588` — `SetStatus` authorizes with `CanManageTenant` and then writes any of the four statuses.

`internal/tenant/service_member.go:612-622` — `CanManageTenant` returns true for any member of the target tenant (not only the system tenant):
```go
member, err := s.tenantMemberRepo.FindByTenantAndUser(target.TenantID, userID)
...
if member != nil {
	return true, nil
}
```
`internal/setup/seeder/004_permission.go:16-24` — only `tenant:create`, `tenant:delete` and `security:rotate-keys` are system-only, so `tenant:update` (line 205) is seeded into every tenant and granted to its super-admin (`009_role_permission.go:82-99`).

`internal/tenant/service_tenant.go:256-340` (`Update`) and `:342-387` (`SetStatusByUUID`) do not check who changed the status, or whether the previous status was set by the platform.

Chain: the operator suspends tenant X → X's owner (an X member with super-admin, step-up via their own MFA) still holds a session (see TEN-001/TEN-010) → `PUT /api/v1/tenants/{X}/status {"status":"active"}` → X is active again. The same owner can `PUT /tenants/{X}` with a new `name` and claim any unreserved subdomain.

## Impact / failure scenario
- Suspension for abuse, non-payment or compromise can be undone by the suspended tenant itself. The operator's main lever is advisory.
- Tenants choose their own public subdomains after creation, so a tenant could squat brand-like slugs and phish users of other tenants. Creation is system-only precisely to keep this under operator control.
- In controlled mode core is the only owner of tenant lifecycle (plan/05-bootstrap.md §2). Here a tenant's own admin changes lifecycle fields in auth, behind core's back.
- Renaming also breaks the tenant's own console (TEN-005).

## Root cause
"May manage this tenant" (members, settings) and "may change this tenant's lifecycle" (status, slug) are authorized by the same predicate (`CanManageTenant`) and the same permission (`tenant:update`).

## Recommended fix
- Split lifecycle fields out of `tenant:update`: status changes and renames require a system-tenant actor (as Create/Delete already do via `GetSystem` comparison), or a new system-only permission such as `tenant:lifecycle` added to `systemOnlyPermissions`.
- Let `PUT /tenants/{uuid}` change only `display_name`/`description` for target-tenant members. Reject `name`/`status` changes unless the actor is in the system tenant.
- Apply the same rule in gRPC `UpdateTenant`/`SetTenantStatus` (`grpcAuthorizeTenantManagement`).
- Optionally record a `suspended_by` marker so only the platform can lift a platform suspension.

## Acceptance criteria
- [ ] A regular-tenant owner gets 403 on `PUT /tenants/{own}/status` and on a `PUT /tenants/{own}` that changes `name` or `status`.
- [ ] A system-tenant admin can still change both.
- [ ] Display name/description edits by tenant members still succeed.

## Tests to add
- Handler tests: target-tenant member (non-system) attempting status change → 403; rename → 403; description change → 200.
- gRPC tests mirroring the above for a non-system user principal.

## Related
TEN-001, TEN-005 (rename breaks seeded clients), TEN-007 (gRPC UpdateTenant has no step-up), TEN-017 (controlled-mode tenant management not disabled).

## Re-audit 2026-11-28
Still valid (`internal/tenant/service_member.go:598-645`, `internal/tenant/handler_tenant.go:501-604`). One more angle, Likely: `CanManageTenant` and `authorizeManager` (`service_member.go:539-562`) never read the `tenant_members.role` (owner/admin/member, `internal/shared/constants.go:37-39`). So a row with role `member` passes the same as `owner`, and the only real gate is the IAM permission `tenant:update`. Open question for the owner: what is the `member` tenant role meant to allow? If it should not manage the tenant, check the role here as well. Users are copied per tenant (`internal/user/service_user.go:2467-2477`), so a cross-tenant variant (permission held in tenant B, plain membership in tenant A) looks unlikely. That was not fully traced.

## Fix 2026-11-28
Owner decision implemented in commit b7884dc8 ("owner and member are different; only the owner can transfer ownership"). The existing transfer flow (`tenantMemberService.UpdateRole` with `role=owner`, REST `PATCH /tenants/{uuid}/members/{uuid}/role`, gRPC `UpdateTenantMemberRole`) was fixed rather than duplicated.
- `tenant_members.role` is enforced. New `TenantMemberService.IsTenantOwner` and the shared rule `authorizeTenantLifecycleChange` (`internal/tenant/service_member.go`), used by REST `Update`/`SetStatus` and gRPC `UpdateTenant`/`SetTenantStatus`: changing `name` (the DNS slug) or `status` needs the tenant owner. Plain members holding `tenant:update` still edit `display_name`/`description`. `suspended` and `pending` are platform states: only a system-tenant actor sets them or lifts a suspension (the original finding of this ticket).
- Member role changes (`UpdateRole`) need the owner; system-tenant administrators keep them. `authorizeManager` now returns the actor's membership row so the role can be checked.
- Ownership transfer: current owner only (re-read inside the transaction), target must be an existing **active** member of the same tenant, atomic swap (old owner becomes `member`, super-admin moves with it), `tenant.ownership_transferred` emitted in the transaction plus the REST management audit row. Step-up: REST already gated; gRPC `UpdateTenantMemberRole` added to `grpcStepUpMethods`.
- Preserved: system-tenant actors keep rename, status and role changes on every tenant and still assign the first owner of an ownerless tenant (`POST …/members`); tenant delete stays system-only (stricter than owner-only, `tenant:delete` is a system-only permission); the system tenant's own name/status lock and non-transferable ownership are unchanged; member removal rules unchanged.
- Behaviour change to note: the system-tenant "break-glass" transfer (a system admin taking ownership from an existing owner) is removed, per "only the owner can transfer it". If an owner loses access, a platform operator now has no in-product way to reassign ownership. Say if a break-glass path should come back.
- Tests: `TestTenantMemberService_UpdateRole_OwnerOnly` (member re-role → 403, member transfer → 403, owner re-role OK, system admin cannot take ownership, inactive target refused), `TestTenantMemberService_IsTenantOwner`, `TestTenantHandler_OwnerOnlyLifecycle` (member rename/status → 403, description edit → 200, owner rename/deactivate OK, owner suspend / lift suspension → 403, system actor suspend → 200), a member/owner block in `TestTenantGRPCHandler_TenantRPCs`, `TestGRPCStepUp_TenantMemberRoleChange`. Proved failing with the guards disabled via `-overlay`.
- Docs: `docs/features/multi-tenancy.md`.
