# ECO-038: Core can create a customer tenant over gRPC but cannot give it an owner: the owner invite is REST-only and AddTenantMember needs a delegated human

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
