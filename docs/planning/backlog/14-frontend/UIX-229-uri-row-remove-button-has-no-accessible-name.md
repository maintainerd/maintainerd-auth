# UIX-229: The trash button beside each redirect URI, logout URL and origin has no accessible name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-46; axe `button-name`, critical) |
| Mode | Both |
| Component | `web/console/src/pages/clients/form/UriListField.tsx` (the `Trash2` button) |
| Standard | WCAG 2.1 SC 4.1.2 Name, Role, Value |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
`UriListField` renders the remove control as `<Button>` with only the `Trash2` icon. It appears as soon as a list has two entries, on the redirect URI, logout URL and web origin lists. A screen reader says "button" and nothing else, so the operator cannot tell which row it removes.

## Evidence
- Case C-CLI-46 edits a client with two redirect URIs: axe reports `button-name (critical): Buttons must have discernible text` on the trash buttons.
- Case C-CLI-32 can only reach the button through its icon.

## Impact / failure scenario
Keyboard and screen-reader users cannot remove a URI with confidence.

## Recommended fix
Add `<span className="sr-only">` text ("Remove {label} {index}") or an `aria-label`, using the same label as the input (`clients.form.uriItemLabel`).

## Acceptance criteria
- [ ] Every remove button has a name that identifies its row.
- [ ] Case C-CLI-46 passes without `knownBug`; C-CLI-32 queries the button by role and name.

## Tests to add
- Console: a `UriListField` test that finds each remove button by name.
- Remove the `knownBug('UIX-229', …)` line from case C-CLI-46.

## Fix 2026-12-19

Each remove button carries `aria-label` "Remove {label} {index}" (`clients.form.uriRemoveLabel`).
