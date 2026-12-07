# ECO-038: Core can create a customer tenant over gRPC but cannot give it an owner: the owner invite is REST-only and AddTenantMember needs a delegated human

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Missing feature |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `proto/maintainerd/auth/v1/tenant.proto`, `internal/tenant/handler_tenant_grpc.go`, `internal/server/grpc_permissions.go` |
| Standard | — |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Creating a tenant for a customer is core's first job (ADR-0006 §2). MTN-006 made owners accounts of their own tenant, invited by email through `POST /tenants/{uuid}/members/invites`. That route is REST-only on the console API, which core may not use. The gRPC `AddTenantMember` needs a delegated human (`act`) and step-up. So a tenant core creates stays ownerless until a platform operator signs in and invites the owner by hand.

## Evidence
- `TenantService` has no invite RPC (`proto/maintainerd/auth/v1/tenant.proto`, service `TenantService`).
- `AddTenantMember` is actor-required (`internal/server/grpc_permissions.go:229-233`) and delegated-step-up (`:186`).
- MTN-006 "Fix 2026-12-03" lists "no gRPC invite RPC (REST only)" as open.

## Impact / failure scenario
Self-service sign-up on the platform cannot finish without an operator. If the owner is a platform user, core has no machine path to make them the owner.

## Root cause
The invite flow was built for the console; the control plane was not part of that change.

## Recommended fix
Add `TenantService.InviteTenantOwner{tenant_id, email}` (or `InviteTenantMember{tenant_id, email, role}`), gated by `tenant:update` on the tenant's MRN. It allows `owner` only for an ownerless tenant, as the REST rule does. It reuses `TenantMemberService.InviteMember`. It needs no delegated actor: the invitee proves control of the mailbox, which is the human step. Record the control service as the inviter in the audit log.

## Acceptance criteria
- [ ] Core creates a tenant and invites its owner with one control token. The invitee accepts and becomes the owner with `super-admin`.
- [ ] A second owner invite for a tenant that has an owner is refused.

## Tests to add
- `internal/tenant/handler_tenant_grpc_test.go` for the new RPC; the integration contract test in TST-029.

## Related
MTN-006, MTN-007, ECO-036. Open owner question 2 in `docs/integration/core.md`.

## Fix 2026-12-07
- **New RPC.** `TenantService.InviteTenantOwner{tenant_id, email} → {invite_id}` is additive in `tenant.proto`.
- **Its own action.** It is gated by the narrow action `tenant:owner:invite`, so core needs no `tenant:update`:
  - mapped in `grpcServicePermissions`;
  - granted in the default control policy (`DefaultControlTenantActions`, on `mrn:auth:*::tenant/*`);
  - seeded as a root-only permission (`systemOnlyPermissions`);
  - step-up when a delegated user is behind the call (`grpcDelegatedStepUpMethods`, REST pair `POST /tenants/{uuid}/members/invites`).
- **Two call paths.** The handler resolves the tenant through the one tenant gate, which applies the cross-tenant rule to the target MRN:
  - a delegated operator keeps `InviteMember`;
  - a bare service principal goes through the new `TenantMemberService.InviteOwnerAsRoot`, which requires root IT on the tenant. It refuses the root tenant and a tenant that already has an owner (`requireOwnerless`, now shared with `inviteMember`), and sends the invite with no inviting user (`invited_by_user_id` NULL).
- **Audit.** The audit interceptor now treats `Invite*` as mutating, so the service's audit row names the calling service.
- **Tests (unit):** `TestTenantMemberService_InviteOwnerAsRoot`, `TestTenantGRPCHandler_InviteTenantOwner`, `TestTenantStepUpParity` (new pair), `TestGRPCAuditTarget`.
- **Tests (integration):**
  - `TestCoreContract_InviteTenantOwner`: with one control token core creates a tenant and invites its owner. The invite row is checked, the email is captured, and the audit row names `core`. A tenant with an owner, the root tenant and a grant without the action are refused.
  - `TestRootTenant_EveryMutationPathRefusesIt` gains its case.
- **Not run end to end.** The invitee's acceptance is the existing MTN-006 path (`JoinByInvite` grants owner and `super-admin`), already tested.
- **Docs:** core.md §5 and the §5 policy, ADR-0006 §2, `grpc.md`.
