# TST-029: No test pins the core contract as documented: each use case with its minimum grant, everything else denied, and the examples in core.md

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Test gap |
| Severity | Medium |
| Confidence | Confirmed (existing tests read) |
| Mode | Ecosystem |
| Component | `internal/server/grpc_control_policy_coverage_test.go`, `tests/integration/grpc_contract_test.go`, `docs/integration/core.md` |
| Standard | ADR-0006 §2 |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Existing tests prove that the default control policy covers every provisioning method and grants nothing outside the enforced surface, and that bootstrap works over gRPC. Nothing proves the contract core will code against: that each use case in ADR-0006 §2 works with only its listed actions and MRN resources, that every other method is denied to that credential, and that the request shapes in `docs/integration/core.md` are accepted. A change to a handler's MRN or permission can break core with every test green.

## Evidence
- `TestControlPolicyCoversEveryCoreProvisioningMethod`, `TestControlPolicyGrantsNothingBeyondTheEnforcedSurface`, `TestRESTIsUnreachableToMachineCallers` (`internal/server/grpc_control_policy_coverage_test.go:28`, `:63`, `:132`) check the action set only, with `Resource: ["*"]`.
- `TestSetupService_ContractOverGRPC` (`tests/integration/grpc_contract_test.go`) stops at bootstrap.

## Impact / failure scenario
The contract drifts from its documentation the first time someone edits a handler.

## Root cause
The contract was not written down until ADR-0006.

## Recommended fix
An integration test, `TestCoreContract_UseCases`, on the TST-021 harness (real Postgres, gRPC over bufconn or TLS):
1. Bootstrap as in core.md §3 with the least-privilege policy from core.md §5.
2. Run each use case row in order: create tenant, register a first-party app (service, API with identifier, permissions, policy, assignment), provision a service client, wire a role, PDP self and other-principal checks, introspection.
3. For every other served method, call it with the control token and assert `PermissionDenied`, `FailedPrecondition` or a step-up refusal.
4. Re-run steps 2-3 to prove idempotent convergence (with ECO-037).

## Acceptance criteria
- [ ] The test fails if any row of ADR-0006 §2 stops working or any non-contract method becomes reachable.

## Tests to add
- As above, plus a doc check that every RPC named in `docs/integration/core.md` exists in the proto.

## Related
TST-021, IAM-013, IAM-028, ECO-036, ECO-037.
