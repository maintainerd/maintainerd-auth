# TEN-023: Setup `CreateProfile` can never succeed: it needs the admin to exist, but creating the admin already locks setup

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/setup/service_setup.go` (`CreateAdmin`, `CreateProfile`, `ensureSetupOpen`), `internal/setup/routes.go`, `internal/setup/service_setup_test.go` |
| Standard | — |

## Summary
`CreateProfile` exists "for an unattended bootstrap that wants to seed the profile before anyone signs in". It first calls `ensureSetupOpen`, which refuses once the system tenant is `active`, and then requires a super-admin to exist. The only way to create the super-admin is `CreateAdmin`, and that call sets the system tenant to `active` inside its own transaction. So the endpoint returns "admin must be created before the profile" before the admin exists, and "setup is complete and locked" after. It is unreachable on both REST and gRPC. The unit test passes only because it mocks a state that cannot occur (admin present, tenant still `pending`).

## Evidence
`internal/setup/service_setup.go:470-474` — `CreateAdmin` activates the tenant:
```go
// Mark the system tenant as active — admin + owner now exist.
defaultTenant.Status = "active"
if _, err := txTenantRepo.CreateOrUpdate(defaultTenant); err != nil {
```
`service_setup.go:635-645` — `CreateProfile` order of checks (`ensureSetupOpen`, then `FindSuperAdmin`).
`service_setup.go:779-781` — `ensureSetupOpen` refuses when the system tenant status is `active`.
`internal/setup/service_setup_test.go:31-52` — success case uses `findSystemFn: pending` together with an existing admin.
`internal/setup/routes.go:34-36` — the stale comment "required before /setup/complete, which gates on IsProfileSetup" (`CompleteSetup` no longer gates on it, `service_setup.go:723-732`).

## Impact / failure scenario
Orchestrators (or scripts) that call `CreateProfile` after `CreateAdmin` always get a conflict. The documented unattended-bootstrap capability does not exist. Low impact: the identity app collects the profile on first sign-in.

## Root cause
The lock moved into `CreateAdmin` (so core's additional roles can be granted before the lock), but `CreateProfile` was not updated.

## Recommended fix
Either accept an optional profile in `CreateAdmin` (same transaction, same reason the additional roles moved there), or remove `CreateProfile` from REST, gRPC and `grpcBootstrapMethods`. Fix the stale route comment.

## Acceptance criteria
- [ ] Either a bootstrap can set the admin profile in one call that succeeds, or the endpoint no longer exists.
- [ ] No test asserts success from an impossible pre-state.

## Tests to add
- Sequence test: `CreateTenant` → `CreateAdmin` → `CreateProfile` against a realistic repo stub that flips status in `CreateAdmin`.

## Related
TEN-004 (setup lock semantics).

## Fix 2026-11-28 (sweep)
- Chose the ticket's second option: `CreateProfile` is removed (REST `POST /setup/create_profile`, gRPC `SetupService.CreateProfile` and its messages in `setup.proto`, the `grpcBootstrapMethods` entry, `CreateProfileRequestDTO`/`Validate`, the OpenAPI entry, and the console's unused `createProfile` client + `CREATE_PROFILE` path). It could never succeed: `CreateAdmin` activates the system tenant, which locks setup. The profile is collected by the identity app at first sign-in, as before; `GetSetupStatus.is_profile_setup` is unchanged. Industry parity: Keycloak's bootstrap admin also has no profile step.
- Only `setup.pb.go` / `setup_grpc.pb.go` were regenerated (`buf generate`; header now protoc-gen-go v1.36.12 / protoc-gen-go-grpc v1.6.2, the local plugins). Core and the SDK never called the RPC.
- Tests: `TestSetupRoute/does_not_register_create_profile`; the CreateProfile service/handler/validation tests were deleted with the code. `TestEveryRegisteredRouteIsDocumented` keeps the spec in step.
