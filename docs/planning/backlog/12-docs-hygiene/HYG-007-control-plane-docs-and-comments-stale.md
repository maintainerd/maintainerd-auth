# HYG-007: The control-plane docs and comments contradict the code: setup lists a removed RPC and an order that locks itself, PDP docs and OpenAPI schemas are stale, and two comments describe code that does not exist

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Docs |
| Severity | Low |
| Confidence | Confirmed (docs and code read side by side) |
| Mode | Ecosystem |
| Component | `docs/features/setup-and-bootstrap.md`, `docs/features/grpc.md`, `docs/features/iam-authorization.md`, `docs/openapi.yaml`, `internal/server/grpc_interceptors.go`, `internal/tenant/handler_tenant_grpc.go` |
| Standard | — |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Core's developers will read these before `docs/integration/core.md`, and they disagree with the code:
- `setup-and-bootstrap.md` lists `CreateProfile` (removed) among 10 bootstrap RPCs, and puts `CreateAdmin` second. `CreateAdmin` activates the system tenant and locks setup, so the documented order fails at step 3. The right order is the one `TestSetupService_ContractOverGRPC` pins.
- `grpc.md`, `setup-and-bootstrap.md` and `iam-authorization.md` cite line numbers that have moved (for example `config.go:170/174`, now `:242/246`).
- `iam-authorization.md:45` says a service is identified by `sub` when `sub_type=service`; the code reads only `svc`. `:135` says mTLS-bound service identity is not implemented; gRPC certificate binding exists.
- `openapi.yaml` `AuthzRequest`/`Decision` schemas lack `principal_type`, `matched_statements` and `policy_version`, and mark `principal` required.
- The comment at `internal/server/grpc_interceptors.go:508-514` describes a `BootstrapCredentialService` holding state in the database; the code at `:539-545` says there is no ledger. `internal/tenant/handler_tenant_grpc.go:208` mentions a "ledger claim" that does not exist.

## Evidence
- `docs/features/setup-and-bootstrap.md:60-80`; `tests/integration/grpc_contract_test.go` (`TestSetupService_ContractOverGRPC`: `CreateAdmin` last).
- `docs/features/iam-authorization.md:45`, `:133`, `:135`; `internal/iam/handler_authorization.go:209-215`.
- `docs/openapi.yaml:1872-1935`, `:9558-9648`; `internal/iam/policy_evaluator.go:10-42`.
- `internal/server/grpc_interceptors.go:508-514`, `:539-545`; `internal/tenant/handler_tenant_grpc.go:208`.

## Impact / failure scenario
A core developer following the setup doc bricks the bootstrap halfway through and has to re-provision the instance.

## Root cause
Docs carry line citations and narratives that nothing checks.

## Recommended fix
- Point `setup-and-bootstrap.md` and `grpc.md` at `docs/integration/core.md` for the sequence and contract, and keep only the mechanism there. Drop line numbers in favour of function names.
- Correct `iam-authorization.md` and the OpenAPI schemas.
- Rewrite the two comments (comment-only change, no behaviour).

## Acceptance criteria
- [ ] No doc lists `CreateProfile` or puts `CreateAdmin` before `RegisterControlService`.
- [ ] The OpenAPI PDP schemas match `AuthzRequest` and `Decision`.

## Tests to add
- `docs.contract`-style check: a test that every RPC named in `docs/features/*.md` exists in the proto.

## Related
HYG-003, ECO-032. Contract: `docs/integration/core.md` §3.

## Fix 2026-12-07
- `docs/features/setup-and-bootstrap.md`: the gRPC section lists 9 bootstrap RPCs (no `CreateProfile`) and points at core.md §3 for the order, `CreateAdmin` last; the wrong 8-step order is gone. Line numbers are replaced by function and file names (the control-policy paragraph is left to IAM-028, which rewrites it).
- `docs/features/grpc.md`: same for the bootstrap list and every moved line citation; port numbers kept.
- `docs/features/iam-authorization.md`: the principal is the `svc` claim only; gRPC certificate binding (RFC 8705) is recorded as implemented; line citations dropped.
- `docs/openapi.yaml`: `AuthzRequest` gains `principal_type` and `tenant_id`, `principal` is optional, and `AuthzDecision` gains `matched_statements` and `policy_version`, matching `iam.AuthzRequest` and `iam.Decision`; the policy-bundle description reads `svc` only.
- Comments: `authorizeSetupBootstrap` no longer describes a `BootstrapCredentialService`, and `TenantGRPCHandler.CreateTenant` no longer mentions a ledger claim. No behaviour change.
- Test: `TestCoreContract_DocsNameOnlyRealRPCs` (TST-029) fails when a feature doc, core.md or ADR-0006 names an RPC the proto does not declare; `TestCoreContract_BootstrapOrderIsDocumented` pins the documented order.
