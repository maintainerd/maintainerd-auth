# IAM-031: GetMyPolicyBundle is registered only when the control plane is on, so a runtime-only gRPC instance offers the PDP but not the bundle for local evaluation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/grpc.go`, `internal/server/grpc_permissions.go` |
| Standard | — |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
`GetMyPolicyBundle` is a peer-service read and is exempt from the system-instance rule. But it lives on `ServiceService`, which is an administrative service registered only with `CONTROL_PLANE_ENABLED`. On a standalone multi-service deployment (`GRPC_ENABLED=true`) the RPC answers `Unimplemented`, and services must fall back to REST on the internal port.

## Evidence
- `ServiceService` is in `grpcAdministrativeServices` (`internal/server/grpc.go:197-208`), filtered out when the control plane is off (`grpc.go:170-189`).
- `GetMyPolicyBundle` is listed as a peer method (`internal/server/grpc_permissions.go:340-343`), which only bypasses the instance-role check.

## Impact / failure scenario
Local policy evaluation over gRPC works only on the platform IAM, not on standalone multi-service deployments.

## Root cause
Registration is per service while the peer exemption is per method.

## Recommended fix
Move `GetMyPolicyBundle` to a runtime service (for example `AuthorizationService.GetMyPolicyBundle`), keep the old RPC on `ServiceService` for one release, and mark it deprecated in the proto.

## Acceptance criteria
- [x] With `GRPC_ENABLED=true` and the control plane off, a service token gets its bundle over gRPC.

## Tests to add
- `internal/server/grpc_surface_split_test.go`: the bundle is served on a runtime-only instance.

## Related
ECO-041. Contract: `docs/integration/core.md` §6.

## Fix 2026-12-18

- **New runtime RPC.** `AuthorizationService.GetMyPolicyBundle` (`proto/maintainerd/auth/v1/authorization.proto`), with its own `AuthorizationServiceGetMyPolicyBundleRequest` / `...Response` (buf STANDARD lint needs unique request types; the fields match the old ones and reuse `ServicePolicyBundle`). `AuthorizationService` is a runtime service, so the bundle is served wherever `Authorize` is, the runtime-only instance included. Additive: `buf breaking` passes; stubs regenerated into `api/gen`.
- **Deprecated twin.** `ServiceService.GetMyPolicyBundle` carries `option deprecated = true`, stays control-plane only, and is removed in the release after v0.2.0 (`CHANGELOG.md`, Deprecated). Both handlers answer from one function, `myPolicyBundle` (`internal/iam/handler_service_grpc.go`): the service and tenant come from the token only, a delegated (`act`) token is refused, a missing PDP fails closed.
- **Grant and limit.** Unchanged in kind: any service token, no permission (`""` in `grpcServicePermissions`), not a peer exemption because `AuthorizationService` is not a provisioning service. It is in `grpcPDPMethods`, so it is charged to the same decision budget as `Authorize` and the REST twin (IAM-030).
- **Contract.** `AuthorizationService/GetMyPolicyBundle` joins the "Any service token" row of `grpc_core_contract_test.go` and `core.md` §12; the deprecated twin stays in the row, marked. `core.md` §6 and §9, ADR-0006's use-case table, `docs/features/grpc.md` and `environment-variables.md` updated.
- **Tests.** `TestGRPCSurfaceSplit_RuntimeOnlyServesThePolicyBundle` (real server, control plane off: own bundle, `not_modified`, another tenant's same-named service gets its own tenant's bundle; denied: no token, user token, unknown tenant; the deprecated twin and `DeleteService` are `Unimplemented`), `TestAuthorizationGRPCHandler_GetMyPolicyBundle` (stale and matching etag; denied: no token, user, delegated; nil PDP and service errors fail closed), `TestGRPCRateLimit_PDPBudget/the_runtime_bundle_RPC_shares_the_decision_budget` (at and over the limit), and the real-instance `TestCoreContract_UseCases` (both RPCs, same etag, `not_modified`).

