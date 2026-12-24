# UIX-265: After a status change the tenant details header keeps the old status badge and the old menu

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-58) |
| Mode | Both |
| Component | `web/console/src/hooks/useTenants.ts:97-107` (`useUpdateTenantStatus` invalidates only `tenantKeys.lists()`), `web/console/src/pages/tenants/details/components/TenantHeader.tsx` |
| Standard | A page shows the state the server holds after the person changed it |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
Suspend (or Deactivate, Activate) from the details header succeeds and the toast says so, but the header still shows the previous badge and offers the previous transitions until the page is reloaded. The status mutation invalidates the list queries and not the tenant's detail query.

## Evidence
- Case C-TEN-58: Suspend Tenant on an active tenant. The toast reads "Tenant status updated to Suspended", the API says `suspended`, the badge still reads Active and the ⋮ menu offers Deactivate and Suspend.
- Choosing the offered "Deactivate Tenant" next sends `{status: "inactive"}` for a tenant that is suspended: a suspended tenant is moved to inactive by a stale menu.

## Impact / failure scenario
An operator acts on a stale menu: they can deactivate a tenant they just suspended, or be offered Suspend again, believing the page.

## Recommended fix
Invalidate `tenantKeys.detail(tenantId)` in `useUpdateTenantStatus` (and in `useUpdateTenant`).

## Acceptance criteria
- [ ] After a status change the header badge and menu match the new status without a reload.
- [ ] Case C-TEN-58 passes without `knownBug`.

## Tests to add
- Console: a hook test that the detail query is invalidated. Remove the `knownBug('UIX-265', …)` line from C-TEN-58 in `web/e2e/tests/console/tenants/status.spec.ts`.

## Fix
`useUpdateTenantStatus` and `useUpdateTenant` also invalidate `tenantKeys.detail(tenantId)`, so the header badge and menu follow the change. Vitest: `useTenants.test.tsx`; the marker is removed from C-TEN-58.
