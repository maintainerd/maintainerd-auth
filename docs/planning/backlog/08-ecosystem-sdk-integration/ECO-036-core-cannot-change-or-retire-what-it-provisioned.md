# ECO-036: Core cannot change, disable or delete anything it provisioned: every IAM edit RPC demands a step-up that a machine token can never carry

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/server/grpc_permissions.go`, `internal/server/grpc_interceptors.go` |
| Standard | NIST SP 800-63B §4.3 (reauthentication is a property of a human session); AWS IAM (machine principals are governed by policy, not MFA) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
The gRPC step-up list applies to every caller, human or machine. A `client_credentials` token never carries `acr=2`, so core's control client is refused every edit of an object it created: `UpdateAPI`, `UpdatePermission`, `UpdatePolicy`, `UpdateService`, every `Set*Status`, every `Delete*` and `RemoveServicePolicy`. Core can create a first-party app's API, permissions and policy, but it can never fix a typo, rotate a policy, disable a retired app or clean one up. ECO-006's drift repair is therefore impossible, and the core contract (ADR-0006 §2) has a "change or retire" use case with no working call.

## Evidence
- The always-step-up list includes the IAM edits: `internal/server/grpc_permissions.go:157-171` (`UpdateService`, `SetServiceStatus`, `DeleteService`, `RemoveServicePolicy`, `UpdateAPI`, `SetAPIStatus`, `DeleteAPI`, `UpdatePermission`, `SetPermissionStatus`, `DeletePermission`, `UpdatePolicy`, `SetPolicyStatus`, `DeletePolicy`, `SetRoleStatus`, `DeleteRole`).
- `grpcRequiresStepUp` returns true for them whatever the caller (`grpc_permissions.go:200-207`), and the interceptor refuses without `acr=2` (`internal/server/grpc_interceptors.go:312-314`).
- The comment at `grpc_permissions.go:151-156` already exempts `AssignServicePolicy` and the role-wiring calls "because a client_credentials token never carries acr=2". The same reasoning was not applied to edits of objects the orchestrator owns.

## Impact / failure scenario
Core registers `maintainerd-storage` with a wrong permission name. It cannot rename or delete it, and every reconcile reports drift forever. A retired first-party app keeps an active API and policy until a human signs in to the console with MFA.

## Root cause
Step-up was added to the gRPC surface to match REST (IAM-019), where every caller is a human session. Machine callers were exempted case by case for creation and wiring only.

## Recommended fix
- Apply step-up to a gRPC call only when it carries a delegated user (`act`), as `grpcDelegatedStepUpMethods` already does (`grpc_permissions.go:182-191`). A bare service principal is governed by its policy and the IAM-013 per-object MRN check.
- Keep these destructive actions out of `DefaultControlActions` by default (IAM-028), so core holds `*:delete` only when the owner grants it explicitly.
- Optional hardening (AWS service-linked pattern): let a service principal edit only objects whose `created_by_service` is itself. This needs a column, so decide before v0.2.0 freezes migrations.

## Acceptance criteria
- [x] A control token whose policy allows `api:update` on the API's MRN can call `UpdateAPI` without step-up.
- [x] The same call with a delegated user token still needs `acr=2`.
- [x] A control token without the action, or with the action on another tenant's MRN, is refused.

## Tests to add
- `internal/server/grpc_interceptors_test.go`: a table over every method in `grpcStepUpMethods`, for a bare service token and for a delegated token.
- TST-029 contract case: core reconciles a changed API identifier description and deletes a retired permission.

## Related
ECO-006 (drift repair), IAM-013, IAM-019, IAM-028, TST-029. Contract: `docs/integration/core.md` §5.

## Fix 2026-12-07
- **Step-up follows the human, not the transport.** The IAM-object edits (`UpdateService`, `SetServiceStatus`, `DeleteService`, `RemoveServicePolicy`, `UpdateAPI`, `SetAPIStatus`, `DeleteAPI`, `UpdatePermission`, `SetPermissionStatus`, `DeletePermission`, `UpdatePolicy`, `SetPolicyStatus`, `DeletePolicy`) moved from `grpcStepUpMethods` to `grpcDelegatedStepUpMethods` (`internal/server/grpc_permissions.go`). A delegated (RFC 8693 `act`) token still needs a fresh `acr=2`; a bare control token is judged by its policy and the per-target MRN check.
- **Still always step-up, and human-only where they were:** `DeleteTenant`, `SetTenantStatus` (IAM-033 adds the billing action), `UpdateTenantMemberRole`, `UpdateAuditConfig`, the client-secret calls, the user calls, and `SetRoleStatus` / `DeleteRole` (also in `grpcActorRequiredMethods`). `AddTenantMember` / `RemoveTenantMember` keep the delegated step-up and the actor requirement. Core disables a role through `UpdateRole`'s `status`, which it already could.
- **Default control policy** (`seeder.DefaultControlPolicy`, statement `first-party-apps`, `mrn:auth:<root-slug>::*`): adds `service:update`, `api:update`, `permission:update`, `policy:update`, `client:update`, `workload-identity-federation:update`. The services refuse edits of `is_system` records (core's control policy, control client and the instance's own services, APIs, permissions and policies), and the gRPC `UpdateService` cannot set `is_system`. `service:policy:remove` stays withheld (the machine path may detach from a system service, IAM-002); core rotates a policy with `policy:update` or `SetPolicyStatus`. `*:delete` stays denied; an owner who wants core to clean up sends its own `statements`.
- **Tests.** `internal/server/grpc_machine_edit_test.go`: `TestGRPCStepUp_EveryMethodForBareAndDelegatedTokens` (every method on both lists, bare and delegated, through `authenticateAndAuthorizeGRPC`); `TestGRPCMachineEditsFollowTheControlPolicy` (real evaluator over the default policy: `UpdateAPI`, `SetAPIStatus`, `UpdatePolicy`, `SetServiceStatus` pass with a bare acr=1 token; `DeleteAPI`, `DeletePermission`, `DeletePolicy`, `DeleteService`, `RemoveServicePolicy` are refused by the policy; an `api:read`-only grant is refused `UpdateAPI`; an explicit `api:delete` grant passes `DeleteAPI`; a delegated acr=1 `UpdateAPI` and a bare `DeleteTenant` are refused for step-up). `grpc_permissions_test.go`: `TestGRPCStepUp_AlignedWithRESTIAMEdits` (rewritten for both token kinds), `TestGRPCStepUp_TenantDestructionMembersAndAuditStayAlways`, `TestGRPCStepUp_ListsAreDisjoint`. `grpc_control_policy_coverage_test.go`: `controlWithheld` loses the six granted `:update` actions; `TestDefaultControlPolicyLetsCoreEditWhatItProvisioned` (allowed edits on the root tenant; denied on another tenant's MRN, every delete, `RemoveServicePolicy`, `UpdateTenant`).
- **Docs.** `docs/integration/core.md` §5 (policy JSON, use-case rows), ADR-0006 §2.
- **Not done.** The optional `created_by_service` ownership column was not added: `is_system` already keeps the instance's own objects and core's policy out of reach. Core can still edit non-system root-tenant objects that a human created. If that is unacceptable, the column must be added before v0.2.0 freezes migrations. `SetClientStatus` still needs a human actor (client handler). The TST-029 contract matrix test does not exist yet, so no rows and no "reconcile a changed API" contract case were added. Delegated tenant edits are unchanged: a policy cannot tell a delegated call from a bare one, so `tenant:update` stays out of the default.
