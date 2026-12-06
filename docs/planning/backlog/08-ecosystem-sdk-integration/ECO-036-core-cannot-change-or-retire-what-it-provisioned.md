# ECO-036: Core cannot change, disable or delete anything it provisioned: every IAM edit RPC demands a step-up that a machine token can never carry

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
- [ ] A control token whose policy allows `api:update` on the API's MRN can call `UpdateAPI` without step-up.
- [ ] The same call with a delegated user token still needs `acr=2`.
- [ ] A control token without the action, or with the action on another tenant's MRN, is refused.

## Tests to add
- `internal/server/grpc_interceptors_test.go`: a table over every method in `grpcStepUpMethods`, for a bare service token and for a delegated token.
- TST-029 contract case: core reconciles a changed API identifier description and deletes a retired permission.

## Related
ECO-006 (drift repair), IAM-013, IAM-019, IAM-028, TST-029. Contract: `docs/integration/core.md` §5.
