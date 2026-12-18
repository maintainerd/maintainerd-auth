# UIX-214: The phone field's country picker is a combobox button with no accessible name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-16) |
| Mode | Both |
| Component | `web/console/src/components/inputs/FormPhoneFieldWithCountry.tsx:160-176` |
| Standard | WCAG 2.2 SC 4.1.2 Name, Role, Value; axe `button-name` (critical) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
The country-code button next to every phone input renders a flag emoji and a dial code but has no label, so a screen reader announces "combobox, 🇺🇸 +1" with no indication of what it is. axe reports `button-name` (critical) on `/users/create` and `/users/:id/edit`.

## Evidence
- `FormPhoneFieldWithCountry.tsx:165-172`: `<Button role="combobox" …>` with no `aria-label`/`aria-labelledby`; the visible `<FieldLabel htmlFor={fieldId}>` labels only the text input.
- Case C-USR-16: `button-name (critical): Buttons must have discernible text — 1 node(s): .rounded-r-none`.

## Impact / failure scenario
Keyboard and screen-reader users cannot tell what the control does or which country is selected in words. The field is reused wherever a phone is entered.

## Recommended fix
Give the trigger an accessible name from the catalog, e.g. `aria-label={t('components.phoneField.countryCode', { country: selectedCountry.name, dial: selectedCountry.dial })}` ("Country code: United States +1"), and mark the flag `aria-hidden`.

## Acceptance criteria
- [ ] axe reports no `button-name` violation on the user form.
- [ ] The trigger's accessible name says it is the country code and which one is selected.

## Tests to add
- Console: extend `src/test/a11y.test.tsx` with the phone field.
- Remove the `knownBug('UIX-214', …)` line from case C-USR-16 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-18

Fixed at the root: the country trigger has an accessible name from the catalog (`components.phoneField.countryCode`, "Country code: United States +1") and the flag is `aria-hidden`.

Files: `FormPhoneFieldWithCountry.tsx`, `components.json`.

Tests: `FormPhoneFieldWithCountry.test.tsx` (named combobox), `src/test/a11y.test.tsx` (phone field axe); case C-USR-16 un-marked.
