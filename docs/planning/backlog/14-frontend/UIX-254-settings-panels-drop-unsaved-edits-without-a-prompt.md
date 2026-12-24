# UIX-254: The settings panels drop an unsaved edit on a reload or a tab switch without asking

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TNS-30) |
| Mode | Both |
| Component | `web/console/src/pages/tenant-settings/components/SettingsPanels.tsx` (no `useUnsavedChangesGuard`), `TenantSettingsPage.tsx` (tabs) |
| Standard | Every console form guards unsaved edits (inventory, Console conventions) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
Every add and edit page uses `useUnsavedChangesGuard(isDirty)`; the three settings panels do not. Editing a value and then reloading, or switching tab, discards the edit with no prompt.

## Evidence
- Case C-TNS-30: change Requests per Window, reload → no `beforeunload` dialog and the old value is back.
- Case C-TNS-31: a reload and a tab switch write nothing (the data is not corrupted, only lost).

## Impact / failure scenario
An admin loses a half-made change to security-relevant limits.

## Recommended fix
Wire `useUnsavedChangesGuard(isDirty)` into the three panels (and guard the tab switch with the same dialog).

## Acceptance criteria
- [ ] A dirty panel prompts before reload and before a tab switch.
- [ ] Case C-TNS-30 passes without `knownBug`.

## Tests to add
- Console: `SettingsPanels.test.tsx` dirty-state test. Remove the `knownBug('UIX-254', …)` line from C-TNS-30 in `web/e2e/tests/console/tenant-settings/panels.spec.ts`.

## Fix
Each settings panel reports its unsaved edit (`onDirtyChange`, and `useUnsavedChangesGuard` for the browser's own prompt on reload); `TenantSettingsPage` asks "Discard changes?" before a tab switch drops it. A saved panel resets to clean. Vitest: `TenantSettingsPage.test.tsx` and `SettingsPanels.test.tsx`; the marker is removed from C-TNS-30.
