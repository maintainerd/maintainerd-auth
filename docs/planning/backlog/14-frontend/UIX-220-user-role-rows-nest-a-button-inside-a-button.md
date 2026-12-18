# UIX-220: Each row of the user's Roles tab is a role=button that contains another button

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-58) |
| Mode | Both |
| Component | `web/console/src/pages/users/details/components/UserRoles.tsx:100-145` |
| Standard | WCAG 2.2 SC 4.1.2; axe `nested-interactive` (serious) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
The role rows are clickable containers exposed as `role="button"` (focusable, Enter opens the role) and each contains the "Open menu" button. Assistive technology flattens the inner button into the outer one's name ("qa-role QA seeded role Added December 7, 2026 Open menu"), and the inner control may be unreachable.

## Evidence
- `UserRoles.tsx:103-113`: the row's own `onClick`/key handling, with `RowActions` inside (`:145`).
- Case C-USR-58: `nested-interactive (serious): Interactive controls must not be nested — 1 node(s): .cursor-pointer`.

## Impact / failure scenario
Screen-reader users hear one long button and may not reach the row menu (Remove from User).

## Recommended fix
Make the role name a link (`<Link to=/roles/:id>`) and drop `role=button` from the row, or put the row action outside the clickable element. The listing tables use the same pattern on `<tr tabindex=0>`; check them with the same fix.

## Acceptance criteria
- [ ] axe reports no `nested-interactive` on the Roles tab.
- [ ] The row menu is reachable by Tab and opens with Enter.

## Tests to add
- Console: `UserRoles.test.tsx` with jest-axe.
- Remove the `knownBug('UIX-220', …)` line from case C-USR-58 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-18

Fixed at the root: the role row is no longer a `role=button`: the role name is a link stretched over the row, and the row menu is a sibling control above it, so nothing is nested and Tab reaches the link then the menu.

Files: `UserRoles.tsx`.

Tests: `UserRoles.test.tsx` (link, no role/tabindex, axe, Tab order), `src/test/a11y.test.tsx` (Roles tab); case C-USR-58 un-marked. The listing tables' `<tr tabindex=0>` rows were not changed.
