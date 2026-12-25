# UIX-300: Choosing an option in the Status select with the keyboard drops focus to the page body in the registration flow and identity provider forms

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-REG-19, C-IDP-22) |
| Mode | Both |
| Component | `web/console/src/pages/registration-flows/form/RegistrationFlowAddOrUpdateForm.tsx` (Status `FormSelectField`), `web/console/src/pages/identity-providers/form/IdentityProviderAddOrUpdateForm.tsx` (Status and Provider selects) |
| Standard | Focus is never lost after a keyboard choice (docs/qa/README.md, case K). Same class as UIX-221 and UIX-235 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
UIX-221 and UIX-235 fixed the user form's Status select and the client type select. In these two forms, after Enter on an option the listbox closes and `document.activeElement` is `body`, so Tab starts again from the top of the page.

## Evidence
- C-REG-19 and C-IDP-22: open the Status select with Enter, ArrowDown, Enter. The value changes to Inactive and focus is on `BODY` instead of the combobox.

## Impact / failure scenario
A keyboard user loses their place in a long form after every select.

## Recommended fix
Return focus to the trigger on select close, as the fixed selects do (the shared `FormSelectField` change).

## Acceptance criteria
- [ ] After choosing an option with the keys, focus is on the select.
- [ ] Cases C-REG-19 and C-IDP-22 pass without `knownBug`.

## Tests to add
- Console: select component test. Remove the two `knownBug('UIX-300', …)` lines.
