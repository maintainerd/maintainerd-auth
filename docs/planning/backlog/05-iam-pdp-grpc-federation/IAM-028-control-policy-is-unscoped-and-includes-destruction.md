# IAM-028: Core's control policy is written with `Resource: ["*"]` over every `tenant:*` action, and RegisterControlService cannot express a narrower resource

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/setup/service_setup_provision.go`, `internal/setup/seeder/013_control_actions.go`, `proto/maintainerd/auth/v1/setup.proto` |
| Standard | NIST SP 800-53 AC-6 (least privilege); AWS IAM resource-scoped statements |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
IAM-013 made the PDP ask about the concrete target MRN, but the policy core gets still allows every action on `*`. The default action set includes `tenant:*` (so `tenant:delete`), `client:*` (so `client:secret:read` and `client:delete`) and `policy:*`. `RegisterControlService` takes action names only (`allowed_actions`), so core cannot ask for a resource-scoped grant even if it wants one. The owner's rule is "core controls a small portion, never full access" (ADR-0006).

## Evidence
- The control policy statement is built with `Resource: []string{"*"}` (`internal/setup/service_setup_provision.go:957`).
- `DefaultControlActions` = `tenant:*`, `tenant-setting:*`, `service:*`, `api:*`, `permission:*`, `policy:*`, `role:*`, `client:*`, `workload-identity-federation:*` (`internal/setup/seeder/013_control_actions.go:34-50`).
- `RegisterControlServiceRequest` has `allowed_actions` and `policy_name` only (`proto/maintainerd/auth/v1/setup.proto:92-123`).
- IAM-013 "Fix 2026-11-28 (follow-up)" left "narrow the control policy from `*` to the MRN set it needs" for later.

## Impact / failure scenario
One leaked control token can delete tenants (with a delegated human for `DeleteTenant`, but `DeleteAPI`, `DeleteClient` and `DeletePolicy` need only step-up today, see ECO-036) and read client secrets where step-up is satisfied. When ECO-036 removes step-up for machine callers, the `*` grant becomes a full IAM takeover unless this ticket lands first.

## Root cause
The control policy predates MRN resources.

## Recommended fix
- Add `repeated PolicyStatement statements` to `RegisterControlServiceRequest`, validated like any policy (MRN resources, no conditions). When present it replaces `allowed_actions`.
- Change the default to the use-case set in ADR-0006 §2: creation and read actions on `mrn:auth:*::tenant/*` and `mrn:auth:<root-slug>::*`, `tenant-setting:*` on tenants, and an explicit deny for `*:delete` and `client:secret:*`. Keep `allowed_actions` working for compatibility.
- **Land before ECO-036**, which removes the step-up that today limits a machine caller.

## Acceptance criteria
- [ ] A fresh bootstrap without `allowed_actions` yields an MRN-scoped policy with the deny statement.
- [ ] `TestControlPolicyCoversEveryCoreProvisioningMethod` still passes, and a new test asserts the default policy denies `DeleteTenant`, `DeleteClient` and `GetClientSecret`.

## Tests to add
- `internal/server/grpc_control_policy_coverage_test.go` and the TST-029 contract matrix.

## Related
IAM-013, ECO-036, TST-029. Contract: `docs/integration/core.md` §3, §5.
