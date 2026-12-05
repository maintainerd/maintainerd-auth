# MTN-012: gRPC tenant writes that REST step-up gates run without step-up: adding a member or owner (grants super-admin), removing a member, renaming a tenant, and the rate-limit and maintenance settings

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both (impact only where gRPC carries delegated user principals; control-plane instances) |
| Component | `internal/server/grpc_permissions.go` (`grpcStepUpMethods`), `internal/server/grpc_interceptors.go`, `internal/tenant/routes.go`, `internal/server/stepup_inventory_test.go` |
| Standard | OWASP ASVS V4.3.3 / V6.8 (step-up for sensitive operations), ARC-001 (one declared step-up policy) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
REST step-up gates every tenant and tenant-setting write, and `TestManagementMutationsRequireStepUp` enforces it (`internal/tenant/routes.go:52-98,122-135`). The gRPC step-up list covers only `SetTenantStatus`, `DeleteTenant`, `UpdateTenantMemberRole` and `UpdateAuditConfig`. These run with a plain delegated (`act`) credential at `acr=1`:
- `AddTenantMember`. With `role=owner` it grants tenant-wide `super-admin`, the strongest grant in the tenant.
- `RemoveTenantMember`. It deactivates the member's tenant account (TEN-019).
- `UpdateTenant`. A rename changes the tenant's DNS slug and its console and hosted-login hosts.
- `CreateTenant`.
- `UpdateRateLimitConfig` and `UpdateMaintenanceConfig`. Maintenance can lock the tenant out; the rate limit can disarm throttling.

No test compares the two transports.

## Evidence
`internal/server/grpc_permissions.go:136-150`:
```go
var grpcStepUpMethods = map[string]struct{}{
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantStatus"): {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"):    {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenantMemberRole"): {},
	...
	grpcMethod(authv1.TenantSettingService_ServiceDesc.ServiceName, "UpdateAuditConfig"): {},
```
- `AddTenantMember` and `RemoveTenantMember` are actor-required (`:194-198`), so they always act for a human, yet they have no step-up.
- REST: `internal/tenant/routes.go:52-53` (`POST /tenants`), `:62-63` (`PUT`), `:89-90` (`POST members`), `:97-98` (`DELETE member`), `:122-135` (settings), all `RequireStepUp`.
- The interceptor applies step-up to every token kind (`grpc_interceptors.go:303-305`), which is why control-plane M2M writes (`CreateTenant`, settings) were left out.

## Impact
A delegated gRPC credential for a root administrator, obtained with a stale or `acr=1` session, can assign an owner (hence `super-admin`) on any ownerless tenant, or remove members and lock their accounts. On REST the same session is refused. This is the same class as TEN-007 and IAM-019, on the remaining tenant RPCs.

## Root cause
The gRPC step-up list is a hand-kept subset. It cannot tell a human-delegated call (which must step up) from a bare service principal (governed by the PDP only), so methods the control plane also calls were left off entirely.

## Recommended fix
1. In the interceptor, apply step-up **when the call carries a delegated user** (`auth.User != nil` after `grpcAuthContext`) for every mutating tenant method:
   - `CreateTenant`, `UpdateTenant`, `SetTenantStatus`, `DeleteTenant`, `AddTenantMember`, `UpdateTenantMemberRole`, `RemoveTenantMember`.
   - All three `Update*Config`.

   Bare service principals keep today's PDP-only path, so the control plane is unaffected. Keep the unconditional entries that exist today.
2. Make the policy declarative: one list of "human-delegated writes need step-up", shared by the REST inventory test and the gRPC map. Add a test that every mutating RPC of `TenantService` and `TenantSettingService` is either in it or in an exemption list with a reason (mirror `stepUpExemptions`).
3. When MTN-004 lands, the cross-tenant authorizer's "human actor + mutation ⇒ step-up" rule makes this the same code path.

Preserves: the control plane's M2M provisioning (`CreateTenant`, setting writes), existing gRPC step-up entries, and REST behaviour.

## Acceptance criteria
- [ ] A delegated user credential at `acr=1` is refused (`PermissionDenied`, step-up required) on every mutating `TenantService` and `TenantSettingService` RPC.
- [ ] A bare control-plane service credential can still `CreateTenant` and update settings where its policy allows.
- [ ] A test fails when a new mutating tenant RPC is added without a step-up decision.

## Tests to add
- `grpc_interceptors_test.go`: delegated `acr=1` on `AddTenantMember` → denied; bare service on `CreateTenant` → allowed.
- An inventory test over `authv1.TenantService_ServiceDesc.Methods` and `TenantSettingService_ServiceDesc.Methods`.

## Related
TEN-007, TEN-008, IAM-019, ARC-001, MTN-004.

## Fix 2026-12-03
Commit `36d0fa05`. New `grpcDelegatedStepUpMethods` (`CreateTenant`, `UpdateTenant`, `AddTenantMember`, `RemoveTenantMember`, `UpdateRateLimitConfig`, `UpdateMaintenanceConfig`) and `grpcRequiresStepUp(method, delegated)`: these need a fresh step-up (acr=2 + recent auth_time) whenever the call carries a delegated user (act token). The unconditional entries (`SetTenantStatus`, `DeleteTenant`, `UpdateTenantMemberRole`, `UpdateAuditConfig`, …) are unchanged.
- Preserved: a bare service principal keeps the PDP-only path. Core (`../maintainerd`) calls none of these TenantService/TenantSettingService RPCs; it creates its tenant through `SetupService.CreateTenant` (bootstrap token path).
- Tests (fail without the fix): `TestGRPCStepUp_TenantWritesHaveAStepUpDecision` (inventory over `TenantService_ServiceDesc` and `TenantSettingService_ServiceDesc`: every non-Get/List RPC must need step-up for a delegated user; bare service stays PDP-only), `TestGRPCStepUp_DelegatedTenantWrites` (through the interceptor: delegated acr=1 refused for step-up on all six; fresh acr=2 passes the gate; bare service token can `CreateTenant`).
- Docs: `docs/features/grpc.md`. Left for MTN-004: one shared declarative list across REST and gRPC.
