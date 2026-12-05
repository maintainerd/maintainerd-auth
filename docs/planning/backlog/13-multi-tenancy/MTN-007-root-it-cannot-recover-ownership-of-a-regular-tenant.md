# MTN-007: Root IT cannot reassign the owner of a regular tenant, so a tenant whose owner lost access cannot be recovered (MTN-001 item 5)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Requirement |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_member.go` (`UpdateRole`), `handler_member.go`, `handler_tenant_grpc.go` (`UpdateTenantMemberRole`), `internal/event/constants.go`, console members page |
| Standard | MTN-001 item 5, Keycloak (master admin can reassign realm-admin roles), OWASP ASVS V4.3 (administrative recovery with step-up and audit) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
MTN-001 item 5: root IT holding the tenant-management permission may reassign ownership of a regular tenant, with step-up and audit, so a tenant whose owner lost access can be recovered. The code implements the earlier TEN-003 decision instead: only the **current owner** may transfer. Root IT may assign an owner only to an ownerless tenant. Nothing can demote or remove an owner directly. A tenant whose owner left, lost MFA, or was deactivated has no owner-level path at all: rename, deactivate, role changes and transfer.

## Evidence
`internal/tenant/service_member.go:421-429`:
```go
// TEN-003 (owner decision): only the CURRENT owner may transfer
// ownership ... A system-tenant administrator still assigns the first owner of
// an ownerless tenant (Create) but cannot take ownership from an existing owner.
if existingOwner == nil || existingOwner.UserID != actorUserID {
	return apperror.NewForbidden("only the tenant owner can transfer tenant ownership")
}
```
- Direct demotion and removal of the owner are blocked: `:409-411` ("transfer ownership instead") and `:548-550`.
- Adding a second owner is blocked: `:150-152` and the index `uq_tenant_members_one_owner`.
- The user delete guard blocks deleting an owner: `internal/user/service_user.go` ("cannot delete a user who is a tenant owner").

## Impact
The only recovery is direct DB surgery, which bypasses step-up, audit and the super-admin re-grant. For a customer whose sole owner left the company, the platform has no supported way to restore control.

## Root cause
TEN-003 was decided before MTN-001 added root-IT recovery.

## Recommended fix
In `UpdateRole`'s transfer branch, allow the transfer when **either**:
- the actor is the current owner (unchanged); **or**
- the actor passes R2 for `tenant:update` on the target tenant (MTN-004) **and** the request is an explicit recovery.

For a recovery:
- REST `PATCH …/members/{uuid}/role` with `role=owner` plus `"reason"` (required, stored in the audit row). gRPC `UpdateTenantMemberRole` gets a `reason` field.
- Step-up is already on both routes. Keep it, and require it for the root actor.
- The same transaction as today: demote the old owner to `member`, revoke their `super-admin`, promote the target, grant `super-admin`, and invalidate both users' access (DAT-009 hook). Plus a distinct `tenant.ownership_reassigned` event and an audit row in both the target and root tenants (MTN-013).
- Notify the previous owner by email, like an email-change notice.
- The target must be an active member of the tenant (unchanged).
- Never allowed on the root tenant (unchanged, `:436-438`).

Until MTN-004 lands, gate the recovery on the existing root check (`authorizeManager`'s `actorIsSystem`) so the feature is not blocked. Replace it when R2 lands.

Preserves: owner-initiated transfer, the one-owner invariant, root-tenant ownership being untransferable, and step-up on the route.

## Acceptance criteria
- [ ] Root IT with `tenant:update` (and a grant on the target, once MTN-004 lands) can reassign the owner of a regular tenant over REST and gRPC, with step-up and a reason.
- [ ] The old owner loses `super-admin` and the new owner gains it atomically. Both users' cached contexts are invalidated.
- [ ] Audit rows exist in both tenants, and the old owner is notified.
- [ ] A non-owner member of the tenant still cannot transfer. The root tenant's ownership still cannot be reassigned.

## Tests to add
- `service_member_test.go`: root recovery succeeds; member-initiated transfer fails; recovery on the root tenant fails; missing reason → 400.
- Handler test: recovery without step-up → 403 `step_up_required`.
- Real Postgres: after recovery, `uq_tenant_members_one_owner` holds and `user_roles` shows `super-admin` moved.

## Related
TEN-003, MTN-001 item 5, MTN-004, MTN-013, DAT-009.

## Fix 2026-12-03
`UpdateRole` (now `UpdateRole(ctx, tenantID, memberUUID, role, reason, actorUserID)`) allows an ownership transfer when the actor is the current owner (unchanged) **or** root IT granted this tenant by `AuthorizeCrossTenant` with `tenant:update` (`RootITOn`, which already demanded the PDP grant and a fresh step-up of a human). A root-IT reassignment needs a non-blank `reason` (400 otherwise). Same transaction as a transfer: the old owner becomes `member` and loses `super-admin`, the target (an active member of the tenant) becomes owner and gains it; both users' cached access is invalidated. It emits the new `tenant_member.ownership_reassigned` event (payload `{"reason": …}`) to the tenant and the root (MTN-013), and the REST audit row (both tenants) carries the request with the reason. After commit the previous owner gets a security notice (`NoticeOwnershipReassigned` through the new injected `SecurityNotifier`, wired in `internal/app` to `email.SendSecurityNotice`). REST body `{"role":"owner","reason":"…"}`; gRPC `UpdateTenantMemberRoleRequest.reason` (proto field 5). Ownerless tenants can now also get an owner this way. Still refused: a non-owner member transferring, and any change to the root tenant's owner (`refuseSystemTenantChange`).

**Tests (fail without the fix):** `TestTenantMemberService_UpdateRole_OwnerOnly/root_IT_reassigns_the_owner…` (super-admin moved, event and reason, notice to the old owner) and `/root_IT_needs_a_reason…` (both failed with the recovery disabled via `-overlay`); existing `a member cannot transfer ownership` and `system tenant ownership cannot be transferred` still pass; `TestRootITOwnerRecovery_NeedsStepUp` (stale step-up → 403, service not reached); `TestAllEventTypes` (43 types).

**DB:** none. Not done: a real-Postgres recovery test (`uq_tenant_members_one_owner` holds because the demote runs first in the same transaction, as for a transfer).
