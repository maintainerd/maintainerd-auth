# UIX-264: The Tenants status filter has no Pending option, although every new tenant is pending

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-103; inventory lead 7) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/components/TenantListing.tsx:12` (`STATUS_OPTIONS = ["active", "inactive", "suspended"]`) |
| Standard | A filter offers every value the list can contain |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
A tenant is created pending and stays pending until its first owner is assigned, but the status filter offers only active, inactive and suspended. A pending tenant cannot be listed on its own.

## Evidence
- Case C-TEN-103 opens Filters on `/tenants`: no `pending` checkbox.

## Impact / failure scenario
An operator looking for the tenants that still wait for an owner has to scan the whole list.

## Recommended fix
Add `pending` to `STATUS_OPTIONS` (and its label to the catalog).

## Acceptance criteria
- [ ] The Status filter lists Pending and narrows the list to pending tenants.
- [ ] Case C-TEN-103 passes without `knownBug`.

## Tests to add
- Console: `TenantListing` test for the four options. Remove the `knownBug('UIX-264', …)` line from C-TEN-103 in `web/e2e/tests/console/tenants/access.spec.ts`.

## Fix
`pending` is added to the Tenants status filter. Vitest: `TenantListing.test.tsx`; the marker is removed from C-TEN-103.
