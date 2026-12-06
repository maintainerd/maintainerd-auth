# IAM-033: Core cannot suspend or reactivate a tenant for billing; every `SetTenantStatus` needs a human operator with step-up

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
