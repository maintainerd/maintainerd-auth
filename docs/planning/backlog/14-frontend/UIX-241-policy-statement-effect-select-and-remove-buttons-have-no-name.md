# UIX-241: The policy editor's Effect select and its resource/action remove buttons have no accessible name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-17 and C-POL-53) |
| Mode | Both |
| Component | `web/console/src/pages/policies/form/components/StatementField.tsx:81-98` (Effect `Label` without `htmlFor`, `SelectTrigger` unnamed), `:141-151,:205-215` (icon-only `X` buttons) |
| Standard | WCAG 2.1 4.1.2 Name, Role, Value (axe `button-name`) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
On /policies/create and /policies/:id/edit axe reports four critical `button-name` violations: the Effect combobox of each statement and every remove (X) button next to a second resource or action. Screen-reader users hear "button" with no purpose.

## Evidence
- Cases C-POL-17 and C-POL-53: axe `button-name` (critical), 4 nodes with two resources and statements: `button[role=combobox][data-slot=select-trigger]` and `button[data-slot=button][data-variant=ghost]`.
- The Effect `<Label>` has no `htmlFor`/`id` link, and the remove buttons render only an icon (no `sr-only` text, unlike the Remove statement button).

## Impact / failure scenario
Keyboard and screen-reader users cannot tell which control sets the effect or removes an entry.

## Recommended fix
Give the select an `id` and the label a `htmlFor` (or `aria-label`), and add `aria-label` ("Remove resource" / "Remove action") to the icon buttons, with translations in `policies.statementField`.

## Acceptance criteria
- [ ] axe finds no violation on the create and edit forms with two entries.
- [ ] Cases C-POL-17 and C-POL-53 pass without `knownBug`.

## Tests to add
- Console: `StatementField` test asserting the names. Remove the `knownBug('UIX-241', …)` lines from C-POL-17 (`create.spec.ts`) and C-POL-53 (`edit.spec.ts`).

## Fix 2026-12-19

The Effect select is labelled (`htmlFor` and `id`) and the entry remove buttons carry `aria-label` ("Remove resource N", "Remove action N").
