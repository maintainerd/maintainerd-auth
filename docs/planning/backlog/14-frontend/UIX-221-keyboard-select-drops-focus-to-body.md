# UIX-221: Choosing an option in the user form's Status select with the keyboard drops focus to the page body

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-19) |
| Mode | Both |
| Component | `web/console/src/components/form/FormSelectField.tsx` (Radix Select usage), seen on `/users/create` |
| Standard | WCAG 2.2 SC 2.4.3 Focus Order |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
Open the Status select with Enter, move with the arrow keys and press Enter: the value changes, the listbox closes, and `document.activeElement` is `<body>`. The next Tab starts again at the top of the page (the sidebar toggle) instead of moving to Password.

## Evidence
- Case C-USR-19: after Enter on "Inactive", the Status trigger is not focused; probing `document.activeElement` gave `<body>` and then the sidebar trigger on Tab.
- Pointer selection is not affected.

## Impact / failure scenario
A keyboard-only admin loses their place in every form that uses `FormSelectField` and must tab through the whole shell again.

## Recommended fix
Let Radix return focus to the trigger (do not unmount or re-key the trigger on value change, and do not call `preventDefault` in `onCloseAutoFocus`). Check the other `FormSelectField` users once fixed.

## Acceptance criteria
- [ ] After a keyboard selection the trigger keeps focus and Tab moves to the next field.

## Tests to add
- Console: a Testing Library test with `userEvent.keyboard` asserting focus on the trigger.
- Remove the `knownBug('UIX-221', …)` line from case C-USR-19 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.
