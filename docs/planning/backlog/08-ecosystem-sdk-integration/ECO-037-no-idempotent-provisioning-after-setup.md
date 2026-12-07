# ECO-037: After setup locks, the control plane has no idempotent way to provision: `Ensure*` is setup-only, `Create*` answers AlreadyExists without the existing id, and there is no idempotency key

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/setup/service_setup_provision.go`, `internal/iam/service_api.go`, `proto/maintainerd/auth/v1/*.proto` |
| Standard | Google AIP-155 (request identification), AIP-133 (create); Stripe/IETF draft-ietf-httpapi-idempotency-key-header |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Core's reconcile loop must converge: run it twice, get the same objects. During setup it can, because `EnsureResourceAPI`, `EnsureControlClient`, `EnsureRole` and `EnsureConsoleClient` are get-or-create and report `already_existed`. After setup locks they are refused, and the regular surface only has `Create*`. A retry after a lost response then either creates a second object (clients and services have no unique natural key across retries) or gets `AlreadyExists` with no id, so core must list and guess. No RPC takes a request id or idempotency key.

## Evidence
- Every `Ensure*` passes `ensureSetupOpen` first: `internal/setup/service_setup_provision.go:72`, `:230`, `:375`. It refuses with "setup is complete and locked" once the system tenant is active (`internal/setup/service_setup.go:674-694`).
- `CreateAPI` answers a bare conflict: `internal/iam/service_api.go:209` ("api already exists"), `:239` (identifier taken). The error carries no id of the existing row.
- `CreateClientRequest` (`proto/maintainerd/auth/v1/client.proto`, `message CreateClientRequest`) has no request id field.
- A search for `Idempotency-Key` or an idempotency field across `internal/`, `proto/` and `docs/` finds none.
- The stale comment at `internal/tenant/handler_tenant_grpc.go:208` mentions a "ledger claim" that does not exist.

## Impact / failure scenario
Every first-party app added after install (storage, drive) goes through the non-idempotent path. A timeout on `CreateClient` followed by a retry leaves two machine clients for one service, one of them orphaned with a valid key binding.

## Root cause
Idempotent provisioning was built for the bootstrap window only. The regular surface follows plain CRUD.

## Recommended fix
Pick one (AIP-155 is the industry standard for gRPC):
- Add an optional `request_id` (UUID) to every `Create*` request on the control-plane services. Store `(principal, method, request_id) → response` for 24 h, in Redis or a table. A repeat returns the first response; a repeat with a different body is `InvalidArgument`.
- Also make `AlreadyExists` useful: put the existing object's UUID in `ErrorInfo.metadata["existing_id"]` when the caller may read it.
- Alternatively, open the `Ensure*` RPCs on the authenticated, PDP-gated surface after setup (same permissions as their `Create*` twins). This also gives ECO-006 a natural path.

## Acceptance criteria
- [ ] Repeating a `CreateClient` with the same `request_id` returns the same client and creates no second row.
- [ ] `AlreadyExists` from `CreateAPI` names the existing API's UUID to a caller with `api:read`.
- [ ] `docs/integration/core.md` §8 describes the final mechanism.

## Tests to add
- Handler tests per `Create*` with a repeated request id.
- TST-029 contract case: run the first-party app registration twice, and with a dropped response, and count rows.

## Related
ECO-006, ECO-036, TST-029. Contract: `docs/integration/core.md` §8.

## Fix 2026-12-07
- **Mechanism: AIP-155 `request_id`.** It is an optional, additive field on the eight `Create*` requests core calls: `TenantServiceCreateTenantRequest`, `CreateServiceRequest`, `CreateAPIRequest`, `CreatePermissionRequest`, `CreatePolicyRequest`, `CreateRoleRequest`, `CreateClientRequest` and `CreateWorkloadIdentityFederationRequest`. `buf breaking` against `main` passes.
- **Replay interceptor.** `internal/server/grpc_idempotency.go` adds `grpcIdempotencyUnaryInterceptor`, chained after auth so only an authorized call is remembered. The key is the verified principal (tenant, `svc`, `client_id`, `sub`), the method and the id, stored in Redis for 24 hours.
  - A repeat returns the stored first response and creates nothing.
  - A repeat with a different body (deterministic proto fingerprint) is `InvalidArgument`.
  - A repeat while the first call runs is `Aborted`.
  - A failed create is forgotten.
  - A request id that is not a UUID is `InvalidArgument`.
  - Without Redis, a request id is `FailedPrecondition`, never silently ignored.
- **No secrets are stored.** Every `*secret*` string field is cleared from the stored response, so a replayed `CreateClient` carries no `client_secret`.
- **`existing_id`.**
  - `apperror.ConflictError.ExistingID` becomes `ErrorInfo.metadata["existing_id"]`.
  - `apiService.Create` sets it for a same-name API, and for an identifier collision only inside the caller's tenant (no cross-tenant oracle).
  - The gRPC `CreateAPI` keeps it only when the caller may `api:read` that API's MRN, through the new `GRPCCallAuthorizer.ActionOn` / `middleware.GRPCMayPerform`, bounded by a delegating user.
- **Tests (unit):** `TestGRPCIdempotency` (replay, other body, other principal, failed create, in flight, no id, bad id, no store, store outage, unreadable record), `TestGRPCNewResponse`, `TestGRPCRedactSecrets`, `TestGRPCCallAuthorizer_ActionOn`, `TestToGRPCError_ExistingID`, `TestWithReadableExistingID`, and `TestAPIService_Create` (`ExistingID` set, unset across tenants).
- **Tests (integration):** `TestCoreContract_IdempotentProvisioning` runs the first-party registration (tenant, service, API, permission, role, client) twice with the same ids. It gets the same objects, an unchanged row count, and no secret on the replay. Another body is refused, and `existing_id` is returned for core.
- **Docs:** core.md §7–§9 (`Aborted` is retryable; a retry keeps its `request_id`), ADR-0006 §2, `grpc.md`.
