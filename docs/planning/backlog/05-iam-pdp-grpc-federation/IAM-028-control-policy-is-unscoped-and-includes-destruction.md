# IAM-028: Core's control policy is written with `Resource: ["*"]` over every `tenant:*` action, and RegisterControlService cannot express a narrower resource

| Field | Value |
|---|---|
| Status | ✅ Done |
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
- [x] A fresh bootstrap without `allowed_actions` yields an MRN-scoped policy with the deny statement.
- [x] `TestControlPolicyCoversEveryCoreProvisioningMethod` still passes, and a new test asserts the default policy denies `DeleteTenant`, `DeleteClient` and `GetClientSecret`.

## Tests to add
- `internal/server/grpc_control_policy_coverage_test.go` and the TST-029 contract matrix.

## Related
IAM-013, ECO-036, TST-029. Contract: `docs/integration/core.md` §3, §5.

## Fix 2026-12-07
- **Default policy.** `seeder.DefaultControlPolicy(rootSlug)` (`internal/setup/seeder/013_control_actions.go`) replaces `DefaultControlActions`. Three statements: `tenants` allows `tenant:create`, `tenant:read`, `tenant-setting:read`, `tenant-setting:update` on `mrn:auth:*::tenant/*`; `first-party-apps` allows the create and read actions core's use cases name (plus `role:update`, `role:permission:create` and `workload-identity-federation:create/read`) on `mrn:auth:<root-slug>::*`; `no-destruction` denies `*:delete` and `client:secret:*` on `*`. `tenant:update` and every other `:update` are no longer granted (ECO-036 adds the edits of what core provisioned).
- **The RPC surface.** The interceptor's first PDP check names the gRPC method as the resource (`grpc_interceptors.go`), and MRN patterns never match it, so every allow statement also names `/maintainerd.auth.v1.*` (`seeder.ControlRPCSurface`). The MRN entries scope the target where the handler asks (cross-tenant `AllowOnTenant`, role wiring).
- **`RegisterControlService.statements`** (`proto/maintainerd/auth/v1/setup.proto`, field 7, `ControlPolicyStatement`). Validated like any policy document (`PolicyStatement.Validate`, `PolicyDocument.Validate`); every allow must have `mrn:auth:` resources and no universal action; at least one allow; denies may name `*`. Auth appends the RPC surface to each allow. Sending it with `allowed_actions` is `InvalidArgument`. `allowed_actions` keeps its old meaning (actions on `*`) for compatibility. `controlPolicyDocument` / `controlStatementsDocument` in `internal/setup/service_setup_provision.go`.
- **Tests.** `internal/server/grpc_control_policy_coverage_test.go`: `TestControlPolicyCoversEveryCoreProvisioningMethod` now evaluates the real default policy against every core-provisioning method and requires each permission to be granted or listed in `controlWithheld` with a reason; `TestDefaultControlPolicyDeniesDestructionAndSecrets` (DeleteTenant, DeleteClient, GetClientSecret, RotateClientSecret, DeleteAPI, DeletePolicy denied on the method, the MRN and `*`, even with a second allow-all policy attached); `TestDefaultControlPolicyIsScopedByMRN` (allowed: tenant create/read/settings on another tenant, root-tenant provisioning; denied: provisioning in another tenant, wiring another tenant's permission, `tenant:update`, `user:read`, `audit:read`, another service's MRN, a flat resource). `internal/setup/service_setup_control_policy_test.go`: `TestDefaultControlPolicyIsScoped`, `TestControlPolicyDocument` (10 refused shapes). `service_setup_test.go`: the stored document equals the default; unscoped statements write nothing. `handler_setup_grpc_test.go`: statements reach the service. `tests/integration/grpc_contract_test.go`: the bootstrapped policy equals `DefaultControlPolicy("maintainerd")`.
- **Docs.** `docs/integration/core.md` §3 and §5, ADR-0006 §2, `docs/features/setup-and-bootstrap.md`.
- **Behaviour change for delegated calls.** A delegated (RFC 8693) token is judged on core's policy first, so under the default policy `SetTenantStatus`, `UpdateTenant`, the member RPCs and `DeleteTenant` are now denied even with a delegated operator and step-up. Suspension returns with IAM-033 and the delegated tenant edits with ECO-036; until then a deployment that needs them sends `statements` that grant `tenant:update` (and, if it accepts it, `tenant:delete`) on `mrn:auth:*::tenant/*`.
- **Not changed.** An already-registered control policy is returned unchanged by design, so an instance bootstrapped before this keeps its `*` policy until an operator edits it. The TST-029 contract matrix test does not exist yet, so no rows were added.
