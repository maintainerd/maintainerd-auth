# UIX-270: The settings number fields put 1 back as soon as the field is emptied, so typing a new number after clearing gives 15

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TNS-18) |
| Mode | Both |
| Component | `web/console/src/pages/tenant-settings/components/SettingsPanels.tsx` (`parseInt(e.target.value) || 1` for Requests per Window, Window Duration and Retention) |
| Standard | An input shows what was typed |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
Each number field stores `parseInt(value) || 1`, so an emptied field (or 0) is written back as 1 at once and the box shows `1` again. Clearing the field with Backspace and typing 5 produces 15; the "required" and "at least 1" messages can never be reached for an empty or zero value.

## Evidence
- Case C-TNS-18: select all, Backspace → the field shows `1`, not an empty field; then typing `5` leaves `15`.

## Impact / failure scenario
An admin who wants 5 requests per window has to know to type over the 1.

## Recommended fix
Keep the raw string in the form state, let the schema validate it (required, integer, min 1 and the server's maximum), and parse on submit.

## Acceptance criteria
- [ ] An emptied number field stays empty and shows the required message on Save Changes.
- [ ] Case C-TNS-18 passes without `knownBug`.

## Tests to add
- Console: `SettingsPanels.test.tsx` for clear-then-type. Remove the `knownBug('UIX-270', …)` line from C-TNS-18 in `web/e2e/tests/console/tenant-settings/panels.spec.ts`.

## Fix
The number fields keep what was typed (`numberFieldProps`, an emptied box is `undefined`) and the schemas answer "Enter a number" on Save Changes. Vitest: `SettingsPanels.test.tsx` (clear then type) and `settingsSchemas.test.ts`; the marker is removed from C-TNS-18.
