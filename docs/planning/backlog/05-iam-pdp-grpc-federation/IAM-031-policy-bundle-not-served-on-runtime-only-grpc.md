# IAM-031: GetMyPolicyBundle is registered only when the control plane is on, so a runtime-only gRPC instance offers the PDP but not the bundle for local evaluation

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
- [ ] With `GRPC_ENABLED=true` and the control plane off, a service token gets its bundle over gRPC.

## Tests to add
- `internal/server/grpc_surface_split_test.go`: the bundle is served on a runtime-only instance.

## Related
ECO-041. Contract: `docs/integration/core.md` §6.
