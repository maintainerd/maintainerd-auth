# UIX-256: Every tab change on the Tenant settings page adds two history entries, so Back needs two presses

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TNS-33) |
| Mode | Both |
| Component | `web/console/src/pages/tenant-settings/TenantSettingsPage.tsx` (`onValueChange` → `setSearchParams`; the tab trigger's focus and click both reach `onValueChange`) |
| Standard | One step forward is one step back |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
Clicking Audit and then Maintenance and pressing Back leaves the URL on `?tab=maintenance`; a second Back reaches `?tab=audit`. Each tab change pushes the same URL twice.

## Evidence
- Case C-TNS-33: General → Audit → Maintenance, then one `page.goBack()`: still on `tab=maintenance`; the second press reaches `tab=audit`.

## Impact / failure scenario
Back feels broken on the page that holds the tenant's security controls.

## Recommended fix
Call `setSearchParams` only when the value differs from the current tab (or pass `{ replace: true }` for a repeat of the same value).

## Acceptance criteria
- [ ] One Back returns to the previous tab.
- [ ] Case C-TNS-33 passes without `knownBug`.

## Tests to add
- Console: a `TenantSettingsPage` test that a tab click adds one history entry. Remove the `knownBug('UIX-256', …)` line from C-TNS-33 in `web/e2e/tests/console/tenant-settings/panels.spec.ts`.

## Fix
`TenantSettingsPage` ignores a tab that is already open, so the trigger's focus and click no longer push the same URL twice. One Back returns to the previous tab. Vitest: `TenantSettingsPage.test.tsx` (one history entry per change); the marker is removed from C-TNS-33.
