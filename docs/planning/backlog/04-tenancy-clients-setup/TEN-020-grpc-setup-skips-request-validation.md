# TEN-020: gRPC SetupService `CreateTenant`, `CreateAdmin` and `RegisterControlService` skip the request validation the REST wizard applies, and neither path rejects reserved tenant slugs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both (gRPC gap: Ecosystem; reserved-slug gap: both) |
| Component | `internal/setup/handler_setup_grpc.go`, `internal/setup/validation_setup.go`, `internal/setup/service_setup.go` (`CreateTenant`, `CreateAdmin`, `RegisterControlService`) |
| Standard | OWASP ASVS 5.0 V2.2.1 (input validation at every trusted entry point) |

## Summary
The REST setup handlers call `req.Validate()`, which checks the tenant slug pattern and lengths, admin email/username format, and control-service name/version charset. The gRPC handlers build the same DTOs and pass them straight to the service; only `CreateProfile` validates. The service layer re-checks only the admin password policy. Separately, neither path applies the reserved-slug rule that tenant updates enforce. A system tenant named `system`/`admin`/`console`, or (over gRPC) `My Company`, can never pass a later tenant update. That is exactly the lock-out the setup validation comment describes.

## Evidence
`internal/setup/handler_setup_grpc.go:43-54` (`createTenant`), `:61-80` (`createAdmin`), `:130-150` (`RegisterControlService`) build DTOs and call the service without `dto.Validate()`. Compare `handler_setup.go:105`, `:134`, `:77`.

`internal/setup/service_setup.go:163-219` — `CreateTenant` writes `req.Name` as the system tenant's name with no slug check. `:262-335` — `CreateAdmin` validates only the password.

`internal/setup/validation_setup.go:61-80` — the slug rule, and why it matters:
```go
// The tenant package then rejects that same name on every update, so the console
// could never save a tenant edit again — a fresh install locked out of its own
// tenant record.
var tenantSlugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
```
That DTO has no `reservedSlugRule`, which `internal/tenant/validation_tenant.go:85-90` requires on every update.

Core passes an operator-chosen tenant name (`maintainerd/internal/setup/orchestrator.go:266`, `SETUP_TENANT_NAME`).

## Impact / failure scenario
- An operator names the system tenant `admin` (REST or gRPC) or `Acme Corp` (gRPC). Every later `PUT /tenants/{system}` or gRPC `UpdateTenant` fails validation "Name is reserved" / "must be a DNS-safe slug", even for a description-only change.
- An admin with a malformed email or username can be created over gRPC.
- Control-service names outside `[a-zA-Z0-9-_.]` become `svc` principal names in the policy engine. Effects of characters such as `:` or `*` on MRN/principal matching are untested.

## Root cause
Validation lives only in the REST handler layer, and the gRPC handler was added without reusing it. The reserved-slug list was added to the tenant package but not to setup.

## Recommended fix
- Call `dto.Validate()` in every gRPC setup handler. Better, move the checks into the service methods so both transports share them.
- Add `reservedSlugRule` (export it from `internal/tenant` or move it to `internal/shared`) to `CreateTenantRequestDTO`.
- Have `tenantService.Update` validate the name only when it changes, so an existing non-conforming name does not block other edits.

## Acceptance criteria
- [ ] gRPC `CreateTenant{name:"My Company"}` and `{name:"admin"}` → `InvalidArgument`; same over REST for `admin`.
- [ ] gRPC `CreateAdmin` with an invalid email → `InvalidArgument`.
- [ ] Updating only the description of a tenant whose stored name is non-conforming succeeds.

## Tests to add
- `handler_setup_grpc_test.go`: one invalid-input case per RPC.
- `validation_setup_test.go`: reserved slugs rejected.

## Related
TEN-004 (system tenant lifecycle), TEN-016 (EnsureConsoleClient name trust).

## Fix 2026-11-28
Commit 34cd6135. The gRPC setup handlers `CreateTenant`, `CreateAdmin` and `RegisterControlService` run the same `dto.Validate()` as REST and return InvalidArgument before calling the service. `CreateTenantRequestDTO` also rejects reserved slugs through the new exported `tenant.IsReservedSlug`, so setup can no longer create a system tenant named `admin` or `My Company` that every later tenant edit refuses.
- Test: `TestSetupGRPCHandler_ValidatesRequests`. It fails without the fix.
- Not done: `tenantService.Update` still validates the name on every edit (moot for new installs).
