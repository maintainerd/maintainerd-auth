# UIX-235: Choosing a client type with the keyboard drops focus to the page body

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-25) |
| Mode | Both |
| Component | `web/console/src/pages/clients/form/ClientAddOrUpdateForm.tsx` (`FormSelectField` with `key={`clientType-${field.value}`}`) |
| Standard | WCAG 2.1 SC 2.4.3 Focus Order; UIX-221 (fixed in `FormSelectField`) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
UIX-221 stopped `FormSelectField` re-keying its Select. The client form still passes its own `key` that changes with the value, so choosing a type re-creates the control and focus falls to `<body>`; Tab then starts from the top of the page.

## Evidence
- Case C-CLI-25: Enter, ArrowDown, Enter on Client Type changes it to "Traditional Web Application", then `toBeFocused()` fails (`inactive`).

## Impact / failure scenario
Keyboard users lose their place on the longest form of the console right after the first choice.

## Recommended fix
Remove the `key` props on the client type and status selects (the controlled value already updates them).

## Acceptance criteria
- [ ] After a keyboard choice the Client Type select keeps focus and Tab reaches Status.
- [ ] Case C-CLI-25 passes without `knownBug`.

## Tests to add
- Console: a form test with `userEvent.keyboard`.
- Remove the `knownBug('UIX-235', …)` line from C-CLI-25.

## Fix 2026-12-19

The value-derived `key` props on the client type and status selects are removed.
