# TEN-004: The one-shot setup lock is just the system tenant's `status`, which the tenant APIs can change, so changing it reopens the unauthenticated setup endpoints

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both (REST impact in Standalone, bootstrap-token gRPC impact in Ecosystem) |
| Component | `internal/setup/service_setup.go` (`ensureSetupOpen`, `GetSetupStatus`, `CompleteSetup`, `RegisterControlService`), `internal/setup/handler_setup.go`, `internal/tenant/service_tenant.go` (`Update`, `SetStatusByUUID`), `internal/tenant/handler_tenant_grpc.go`, `internal/server/grpc_interceptors.go` |
| Standard | OWASP ASVS 5.0 V13.4 / V1.4 (secure bootstrap, irreversible one-time setup), invariant 2 in plan/auth/README.md |

## Summary
Setup counts as "complete and locked" only while the system tenant's `status == "active"`; there is no separate durable flag. Nothing in the tenant APIs stops that status from being changed: REST `PUT /tenants/{uuid}` and `PUT /tenants/{uuid}/status`, and gRPC `UpdateTenant`, all accept the system tenant. Only the console hides the controls. Once the status is anything other than `active`, the unauthenticated REST setup endpoints work again on a standalone instance (no time window applies there). On a controlled instance the bootstrap-token gRPC setup surface reopens for `SETUP_WINDOW_TTL` after the next restart.

## Evidence
`internal/setup/service_setup.go:774-786` — the lock:
```go
func (s *setupService) ensureSetupOpen() error {
	systemTenant, err := s.tenantRepo.FindSystem()
	...
	if systemTenant != nil && systemTenant.Status == "active" {
		return apperror.NewConflict("setup is complete and locked")
	}
	if err := s.ensureSetupWindowOpen(); err != nil {
```
`service_setup.go:812-814` — standalone instances skip the window entirely (`if !bootstrapControlPlaneEnabled() { return nil }`).

`internal/tenant/service_tenant.go:256-340` (`Update`) and `:342-387` (`SetStatusByUUID`) never check `tenant.IsSystem` (only `DeleteByUUID` does, at `:405`). `handler_tenant.go:515` and `:568` authorize the system tenant through `CanManageTenant` for any system-tenant member. gRPC `UpdateTenant` (`handler_tenant_grpc.go:244-269`) allows any system-tenant principal, including core's M2M control client, with no step-up (see TEN-007).

The immutability exists only in the UI: `web/console/src/pages/tenants/details/components/TenantHeader.tsx:85` (no status actions for `is_system`) and `form/TenantAddOrUpdateForm.tsx:273,333` (name and submit disabled).

What reopens (`internal/setup/routes.go:22-36`, all unauthenticated; `handler_setup.go:31-38` refuses them only when the control plane and the token are both configured):
- `POST /setup/register-control-service` → `RegisterControlService` (`service_setup.go:505-618`). It looks up an existing service by name (`:560`) and attaches a newly built policy with caller-chosen actions (`:554`, `:584-598`). `normalizeControlActions` (`service_setup_provision.go:979-997`) rejects only `*` and `*:*`, so `user:*` or any other family is accepted.
- `POST /setup/complete` → sets the system tenant back to `active` (`service_setup.go:745-746`).
- `POST /setup/create_profile` (harmless).

`internal/server/grpc_interceptors.go:426-438` documents a DB-backed "spent means spent" credential ledger, but the code at `:460-466` says there is deliberately none. The bootstrap token stays valid for as long as the status lock is open.

## Impact / failure scenario
Standalone: a system admin sets the system tenant to `inactive`/`suspended` (directly over REST, or by a scripted mistake). From then on anyone who can reach port 8080 can attach a new allow-policy with arbitrary action families (`user:*`, `security-setting:*`, …) to any existing system-tenant service principal. Every client bound to that service gets wider tokens, and nothing about it shows in the console's setup state. They can also flip the tenant back to `active` to hide the change.

Ecosystem: after a status change and a restart, the bootstrap credential (long-lived, held in core's environment) can again run `EnsureControlClient`/`EnsureRole`/`EnsureConsoleClient`.

Side effect: `GetSetupStatus` reports `is_setup_complete=false` again (`service_setup.go:138`), so the console treats a bootstrapped instance as un-set-up.

## Root cause
1. The one-time bootstrap lock is derived from a mutable business field, not a one-way record.
2. The "system tenant is immutable" invariant (plan/auth/README.md invariant 2) is enforced only for delete, and for status and rename only in the console UI.

## Recommended fix
- Record setup completion as its own one-way fact: a `setup_state` row or a `tenants.setup_completed_at` that nothing can clear. `ensureSetupOpen` and `GetSetupStatus` read only that.
- Refuse status and name changes on `IsSystem` tenants in `tenantService.Update` and `SetStatusByUUID` (service layer, so REST and gRPC are both covered). Allow only display name, description and metadata.
- Optionally invalidate the bootstrap credential after completion: store its hash with `spent_at` (as the doc comment claims), or require the env var to be removed.
- Fix the contradictory doc comment in `grpc_interceptors.go`.

## Acceptance criteria
- [ ] `PUT /tenants/{system}/status` and gRPC `UpdateTenant`/`SetTenantStatus` on the system tenant return 4xx and leave status unchanged.
- [ ] Even if the system tenant row is set non-active directly in the DB, all REST and gRPC setup mutations still return "setup is complete and locked".
- [ ] `GetSetupStatus.IsSetupComplete` stays true after completion whatever the tenant status.

## Tests to add
- `tenantService.Update`/`SetStatusByUUID`: system tenant + status change → validation error.
- `setupService.ensureSetupOpen`: completed setup + system tenant `suspended` → locked.
- Handler test: REST `register-control-service` after completion with a non-active system tenant → 409.

## Related
TEN-007 (gRPC UpdateTenant step-up bypass, one trigger path), TEN-003, TEN-020. IAM area: control-policy breadth (`normalizeControlActions` accepts `user:*`, which features.md says is withheld).

## Re-audit 2026-11-28
Still valid (`internal/tenant/service_tenant.go:256-386` has no `IsSystem` guard; `internal/setup/service_setup.go:774-781`). One more effect once the system tenant is not active on a standalone instance: the unauthenticated `POST /setup/create_profile` goes through `ensureSetupOpen`, finds the existing super-admin and returns their profile through the idempotent branch (`service_setup.go:631-651`), so anyone can read the super-admin's profile. The fix in this ticket (refuse status changes on the system tenant in the service layer, as `DeleteByUUID` already does at `:405`) closes this too and keeps status changes for regular tenants.

## Fix 2026-11-28
- `internal/tenant/service_tenant.go`: `Update` refuses a name or status change on the `IsSystem` tenant. `SetStatusByUUID` refuses the system tenant. Both are in the service layer, so REST and gRPC are covered. The system tenant's display name and description stay editable, and regular tenants are unchanged.
- `internal/setup/service_setup.go`: a new `setupLocked` makes setup count as locked once the system tenant has left `pending`, so `active`, `inactive` and `suspended` all lock it. `ensureSetupOpen` and `GetSetupStatus` both use it. This is what the `GetSetupStatus` comment already said. A later status change, even one made directly in the DB, can no longer reopen the unauthenticated setup endpoints. This also closes the `create_profile` super-admin profile read from the re-audit. No schema change.
- Preserved: Core's provisioning order (`GetSetupStatus` → `CreateTenant` (pending) → `RegisterControlService`/`EnsureControlClient`/`EnsureResourceAPI`/`EnsureRole`/`EnsureConsoleClient`/steward → `CreateAdmin` (→ active) → idempotent `CompleteSetup`) runs entirely while the tenant is `pending`. The REST wizard is unchanged.
- Also fixed: the setup test `mockUserRepo` was missing `IsTenantOwner`, so `internal/setup` tests did not compile at HEAD.
- Not done: the `grpc_interceptors.go` doc comment (in `internal/server`, outside this fixer's scope). No separate bootstrap-credential spend ledger.
- Tests: `TestSetupLock_StaysClosedWhenSystemTenantIsNotActive` and `TestTenantService_SystemTenantImmutable`. Both fail against HEAD's `service_setup.go`/`service_tenant.go` (overlay).
