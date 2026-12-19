# UIX-227: The "Select API" combobox button in the add-permission dialogs has no accessible name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-ROL-74; axe `button-name`, critical) |
| Mode | Both |
| Component | `web/console/src/pages/roles/details/components/AddRolePermissionsDialog.tsx:143-155`, `web/console/src/pages/clients/details/components/AddClientApiDialog.tsx:157-172` |
| Standard | WCAG 2.1 SC 4.1.2 Name, Role, Value; the console's own field standard (labelled controls) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
The API picker is a `<Button role="combobox">` inside a Popover. The visible "Select API *" text is a sibling `<Label>` that is not tied to the button, and a combobox takes no name from its content, so the control is announced as an unnamed combobox. axe reports `button-name` (critical) on it in both dialogs.

## Evidence
- Case C-ROL-74: `getByRole('combobox', { name: /Select API/ })` does not exist in "Add Permissions to Role".
- Case C-ROL-73 (and C-CLI-132 for the client dialog) leave the node out of their axe scan with this ticket as the reason: `button-name (critical): Buttons must have discernible text — .space-y-2 > button[data-slot="popover-trigger"]`.

## Impact / failure scenario
Screen-reader users cannot tell what the control is for; voice-control users cannot say its name.

## Recommended fix
Give the trigger `aria-labelledby` pointing at the label (or `id` + `htmlFor`) and keep the selected value as its value text.

## Acceptance criteria
- [ ] The picker has the accessible name "Select API" in both dialogs.
- [ ] Case C-ROL-74 passes without `knownBug`; the `exclude` with this ticket is removed from C-ROL-73 and C-CLI-132.

## Tests to add
- Console: a role-and-name query in the dialog tests.
- Remove the `knownBug('UIX-227', …)` line from case C-ROL-74 and the `exclude` in cases C-ROL-73 and C-CLI-132.

## Fix 2026-12-19

The API picker trigger takes `aria-labelledby` pointing at its label in both dialogs.
