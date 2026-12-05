# TEN-017: In controlled mode, auth's own tenant management stays fully enabled (REST, gRPC user principals, console), so core and auth can hold diverging tenant records

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/tenant/routes.go`, `internal/tenant/handler_tenant.go`, `internal/tenant/handler_tenant_grpc.go`, `internal/server/router.go`, `web/console/src/pages/tenants/**` |
| Standard | plan/05-bootstrap.md §2 "Tenant ownership", plan/15-rules-and-decisions.md "Tenants", plan/auth/README.md (open checkbox) |

## Summary
The plan is explicit: in controlled mode, core owns tenant lifecycle exclusively, and auth's tenant-management UI must be disabled ("Do NOT leave tenant management enabled in both places"). Auth has no mode-awareness for tenants. The REST tenant routes are mounted unconditionally. System-tenant admins can create, rename, suspend and delete tenants and manage members from auth's console. Regular-tenant admins can rename and re-status their own tenant (TEN-003). Nothing tells the console it is running controlled. auth's own feature reference lists this as an open item, so it is a known gap, not a regression. It is ticketed here because it decides who may write tenant records, and fixing TEN-003, TEN-004 and TEN-007 should follow the same mode rule.

## Evidence
`internal/server/router.go:76` — `tenant.TenantRoute(api, h.tenant, …)` is mounted with no mode condition. `grep ControlPlaneEnabled internal/tenant/` → no matches: neither the tenant package nor the console reads the mode.

`internal/tenant/handler_tenant.go:447-498` (`Create`) and `:607-662` (`Delete`) — gated only on system-tenant membership.

plan/05-bootstrap.md:180, :196:
> "| Tenant management UI in **auth's console** | enabled | **disabled** |"
> "**Do NOT leave tenant management enabled in both places.**"

plan/auth/README.md:235 — `- [ ] **Tenant management disabled in controlled mode** … Today tenant management is unconditionally available in every mode`.

## Impact / failure scenario
In an ecosystem install, an auth-console admin creates tenant `beta` that core never hears about, or renames, suspends or deletes a tenant core still tracks. Core's tenant inventory, secret's projection and auth drift. The plan describes this three-way drift as the reason the rule exists. Tenant lifecycle is also reachable through more paths than the one channel core is supposed to own (see TEN-003/TEN-007).

## Root cause
The controlled/standalone split is implemented only for the setup surface (`refuseWhenOrchestrated`), not for tenant lifecycle.

## Recommended fix
- Introduce one explicit runtime mode, for example a `controlled` flag recorded durably when `RegisterControlService` runs, or derived from `CONTROL_PLANE_ENABLED && SETUP_BOOTSTRAP_TOKEN`. Expose it on `GET /setup/status`.
- In controlled mode:
  - REST tenant create/update(name,status)/status/delete return 403 `tenant_managed_by_controller`.
  - gRPC tenant lifecycle RPCs are accepted only from the registered controller service principal.
  - The console hides tenant create/edit/delete and status actions.
- Tenant members, settings and display fields follow plan's boundary (members stay human, auth-console).
- Resolve and document the open "who deletes/suspends a controlled tenant" question (plan "Known gap") as part of this change.

## Acceptance criteria
- [ ] With the instance in controlled mode, `POST /api/v1/tenants`, `PUT /tenants/{id}` (name/status), `PUT /tenants/{id}/status` and `DELETE /tenants/{id}` return 403 with a stable error code.
- [ ] Standalone behaviour is unchanged.
- [ ] Console shows tenant lifecycle as read-only in controlled mode.

## Tests to add
- Handler tests for each tenant lifecycle route in both modes.
- Console test: tenants page renders without lifecycle actions when `/setup/status` reports controlled mode.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [ECO-020](../08-ecosystem-sdk-integration/ECO-020-controlled-mode-tenant-ownership-not-enforced.md)
TEN-003, TEN-004, TEN-007. Ecosystem/core-integration area: core's tenant projection into auth (core does not call `UpdateTenant`/`SetTenantStatus` today).

## Fix 2026-11-28 (sweep)
- Not changed: the tenant lifecycle gates are in `internal/tenant`, another fixer's area this sweep.

## Fix 2026-11-28 (sweep 4)
- Controlled mode = `CONTROL_PLANE_ENABLED` (core drives the instance over the control plane). In that mode the REST tenant handlers refuse with 403 `tenant_managed_by_controller`: `Create`, `Delete`, and `Update`/`SetStatus` when they would change `name` or `status`. Display name and description stay editable; members and settings are unchanged. Standalone behaviour is unchanged.
- `GET /setup/status` reports `controlled`. The console (`useControlledMode`, react-query, cached) hides "New Tenant" in `TenantListing` and the status and delete actions in `TenantActions`.
- Tests: `TestTenantHandler_ControlledModeRefusesLifecycle` (create, delete, rename refused; display-name-only allowed) — fails on the old code. Console: `TenantActions.test.tsx` "offers no status or delete actions on a controlled instance (TEN-017)" — unverified (npm not run). Unverified TS: `web/console/src/hooks/useSetup.ts`, `services/api/setup/types.ts`, `pages/tenants/components/TenantListing.tsx`, `TenantActions.tsx`.
- Left open: gRPC tenant lifecycle from user principals (the control plane itself is mTLS for core); the tenant detail page header and edit form still show their own controls (the backend refuses); the plan's "who suspends a controlled tenant" question is unchanged (core).

## Fix 2026-12-04
Console part closed. `TenantHeader` (tenant detail page) hides the status/delete menu when `useControlledMode()` (from `GET /setup/status` `controlled`) is true; Edit stays (display name and description remain editable). `TenantAddOrUpdateForm` locks the tenant name (rename refused) and disables the Create submit on a controlled instance, with a header warning that the control plane owns tenant lifecycle. Backend parts were done in sweep 4. Still open outside the console (not frontend): gRPC tenant lifecycle from user principals and the plan's "who suspends a controlled tenant" question.

**Tests:** `TenantHeader.test.tsx` (menu shown standalone, hidden controlled), `TenantAddOrUpdateForm.test.tsx` "does not let a tenant be created and says who owns tenants". `npx vitest run --pool=forks --poolOptions.forks.singleFork src/pages/tenants` (20 passed); `tsc -b --noEmit` clean.

**DB:** none
