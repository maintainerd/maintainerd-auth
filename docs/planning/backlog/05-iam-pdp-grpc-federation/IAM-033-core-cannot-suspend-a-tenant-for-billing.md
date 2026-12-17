# IAM-033: Core cannot suspend or reactivate a tenant for billing; every `SetTenantStatus` needs a human operator with step-up

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Feature · Security |
| Severity | Medium |
| Confidence | Confirmed (owner decision 2026-12-06) |
| Mode | Ecosystem |
| Component | `internal/tenant` (status change), `internal/server/grpc_permissions.go`, `internal/setup/seeder/013_control_actions.go`, `proto/maintainerd/auth/v1/tenant.proto` |
| Standard | NIST SP 800-53 AC-6 (least privilege); AWS account suspension model |
| Found | ADR-0006 owner decisions 2026-12-06 |

## Summary
The owner decided that core may suspend and reactivate a customer tenant on its own, for billing, the way AWS suspends an account. Today `SetTenantStatus` sits on the always-step-up list, so only a human operator with a delegated token and step-up can do it. Deleting a tenant stays human-only with step-up.

## Fix
- Add a narrow action for billing status changes (for example `tenant:status:billing`), allowed to set only `suspended` and `active`, never `deleted` or any other status.
- Grant it to core's control policy, scoped per ADR-0006 and IAM-028 (MRN-scoped, not `Resource: ["*"]`). Land IAM-028 first.
- Keep the change audited: the audit row names the machine caller and a `reason` (for example `billing`) carried on the request.
- Keep `DeleteTenant` and every other status on the delegated-operator-with-step-up list.
- Tests: core's control client can suspend and reactivate; it cannot delete or set any other status; a lesser grant is denied; the audit row carries the caller and the reason. Add the rows to the TST-029 contract matrix.

## Related
ADR-0006 (owner decisions), `docs/integration/core.md`, IAM-028, ECO-036, TST-029.

## Fix 2026-12-07
- **New RPC, own action.** `TenantService/SetTenantBillingStatus{tenant_id, status, reason}` (`proto/maintainerd/auth/v1/tenant.proto`) needs `tenant:status:billing` (`internal/server/grpc_permissions.go`). It is on `grpcDelegatedStepUpMethods`: core's bare control token is judged by its policy; a delegated human still needs a fresh `acr=2`, as on REST (paired with `PUT /tenants/{uuid}/status` in `stepup_parity_test.go`). `SetTenantStatus` keeps `tenant:update` and stays on the always-step-up list; `DeleteTenant`, the member RPCs and `UpdateAuditConfig` are unchanged.
- **Narrow by construction.** Handler (`internal/tenant/handler_tenant_grpc.go`) and service (`SetBillingStatusByUUID`, `internal/tenant/service_tenant.go`) both validate `TenantSetBillingStatusRequestDTO`: `status` is `suspended` or `active` only; `reason` is required, 1-256 characters, no control characters. The service also requires the tenant's current status to be `active` or `suspended`, so billing never activates a `pending` tenant before its owner does (MTN-018) nor revives an `inactive` one (`Conflict`). The root tenant is refused (`refuseSystemTenantChange`). The same management gates run as for `SetTenantStatus`: the cross-tenant PDP check names `tenant:status:billing` on the target's MRN, and a non-root actor cannot set or lift a suspension (TEN-003).
- **Audited.** The row's action is `tenant.set_billing_status` (the general change keeps `tenant.set_status`). `auditlog.Change` gained `Reason` (`reason` in `changes`), next to the gRPC `caller` the recorder already writes for a principal with no user.
- **Grant.** `tenant:status:billing` joins `seeder.DefaultControlTenantActions` (resource `mrn:auth:*::tenant/*` plus the RPC surface). It is seeded in `004_permission.go` and is system-only (`systemOnlyPermissions`), so an ordinary tenant's admin can never hold it.
- **Tests (allowed and denied).** `internal/tenant/billing_status_test.go`: core suspends and reactivates; refused: `deleted`, `inactive`, `pending`, empty status, no reason, a 257-character reason, a reason with a newline, a malformed id, a tenant the cross-tenant policy does not cover, a regular tenant's owner; service errors map to `NotFound` / `Internal`; the audit row has the action, no user actor, the reason and the caller; the service refuses a pending or inactive tenant, every other status, an empty reason and the root tenant, and writes no row for a refusal. `internal/server/grpc_billing_status_test.go`: through the interceptor with the real default policy, the bare token passes `SetTenantBillingStatus`; `SetTenantStatus` and `DeleteTenant` are refused for step-up, `UpdateTenant`, `AddTenantMember` and `RemoveTenantMember` by the policy; a `tenant:read`-only grant is refused; a delegated acr=1 call is refused for step-up. The MRN evaluation allows any customer tenant and refuses `tenant:update`, `tenant:delete`, another service's MRN and a flat resource; an owner statement scoped to one tenant refuses another. `internal/auditlog/recorder_test.go`: a reason alone is recorded.
- **Contract matrix (TST-029).** New `coreControl` row "suspend or reactivate a tenant for billing (IAM-033)" in `internal/server/grpc_core_contract_test.go`; the delegated row now reads "any other tenant status, delete a tenant; members; the audit config". `docs/integration/core.md` §5 and §12 (control-token row and the minimum grant), ADR-0006 §2, `docs/features/grpc.md` and `multi-tenancy.md` updated. `tests/integration/grpc_core_contract_test.go` runs it end to end: a pending tenant is refused, suspend writes one row in the tenant's log with the reason and the caller, `deleted` and a missing reason are refused, `SetTenantStatus` and `DeleteTenant` stay `PermissionDenied`, the root tenant is refused, reactivation works. `tenant_root_immutability_test.go` gained the case its guard asks for.
- **Not changed.** An instance bootstrapped before this keeps its stored control policy (by design, IAM-028), so it gets the billing action only when an operator adds it. No REST route was added: a human suspends with `PUT /tenants/{uuid}/status`.
