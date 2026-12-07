# TST-029: No test pins the core contract as documented: each use case with its minimum grant, everything else denied, and the examples in core.md

| Field | Value |
|---|---|
| Status | ✅ Done |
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

## Fix 2026-12-07
- `internal/server/grpc_core_contract_test.go` holds the interceptor's maps to the contract as data (ADR-0006 §2 rows, each with its credential and the action every method needs):
  - `TestCoreContract_EachUseCaseNeedsItsListedGrant`: each control row is reachable with the minimum grant and unreachable without its own action; delegated rows need step-up or a named user; ECO-036 rows stay refused until that ticket moves them.
  - `TestCoreContract_EverythingElseIsDenied`: with the minimum grant the control token reaches exactly the contract. Two methods are reached that no row names, `ListTenantMembers` and `GetAuditConfig`, kept in `coreReachableBeyondContract`, which may only shrink (owner: IAM-028).
  - `TestCoreContract_GrantIsTheMinimum`, `TestCoreContract_CoreDocListsExactlyTheContract` (core.md §12 is the same table, parsed), `TestCoreContract_BootstrapOrderIsDocumented` (core.md §3 order, `CreateAdmin` last, equals `grpcBootstrapMethods`) and `TestCoreContract_DocsNameOnlyRealRPCs` (every `Service/Method` in core.md, ADR-0006 and `docs/features/*.md` exists in the proto).
- `tests/integration/grpc_core_contract_test.go` `TestCoreContract_UseCases` bootstraps a fresh instance in core.md §3's order, checks core holds the default control policy (core.md §5), mints the control token as `client_credentials` gives it (no `acr`), and runs every row: tenant create/read, settings, first-party app registration, machine policy, service client, workload federation, role wiring, read-back, PDP self/other, bundle, introspection. It checks the MRN scope (app provisioning in a customer tenant is refused), that a repeated natural key answers `AlreadyExists` and writes nothing, and calls every other served method with the control token: each answers `PermissionDenied` (`Unauthenticated` on `SetupService`) and no row is written.
- The suite found **ECO-043** (filed): `AddClientAPIs` and `AddClientAPIPermissions` pass the interceptor and then refuse the control token in their handlers. The test pins today's refusal and core.md §5/§12 mark the gap.
- core.md §5's `CreateClient` example now carries `grant_types` and `allowed_scopes`, which the server requires.
- The grant is IAM-028's default control policy, reused as is: the unit table takes `seeder.DefaultControlTenantActions` and `DefaultControlAppActions`, and the integration test asserts core's stored policy equals `seeder.DefaultControlPolicy` and core.md §12's grant.
- Open: step 4, the idempotent re-run with request ids, comes with ECO-037.

## Fix 2026-12-07 (step 4, with ECO-037 and ECO-038)
- Step 4 is `TestCoreContract_IdempotentProvisioning` (`tests/integration/grpc_core_provisioning_test.go`): the first-party registration runs twice with the same AIP-155 `request_id`s, returns the same objects and leaves every row count unchanged.
- ECO-038's `TenantService/InviteTenantOwner` (`tenant:owner:invite`) joins the contract as its own control-token row, in `coreContract` and core.md §12, and its integration test reuses `bootstrapCore`.
