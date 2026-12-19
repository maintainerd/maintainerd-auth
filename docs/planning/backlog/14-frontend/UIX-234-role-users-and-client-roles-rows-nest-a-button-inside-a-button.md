# UIX-234: The Users tab of a role and the Roles tab of a client nest the "Open menu" button inside a role=button row

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-ROL-91 and C-CLI-151; axe `nested-interactive`) |
| Mode | Both |
| Component | `web/console/src/pages/roles/details/components/RoleUsers.tsx`, `web/console/src/pages/clients/details/components/ClientRoles.tsx` |
| Standard | WCAG 2.1 SC 4.1.2; UIX-220 (fixed for the user's Roles tab) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
UIX-220 turned the user's Roles rows into links. The same row pattern (`<div role="button" tabIndex=0>` containing the row menu button) remains on these two tabs; axe reports `nested-interactive` (serious) and a screen reader cannot reach the inner button reliably.

## Evidence
- Cases C-ROL-91 and C-CLI-151: `nested-interactive (serious): Interactive controls must not be nested — .cursor-pointer`.

## Impact / failure scenario
Keyboard and screen-reader users cannot use the row menu reliably.

## Recommended fix
Apply the UIX-220 fix: a link for the row's main action and a sibling button for the menu.

## Acceptance criteria
- [ ] axe reports no `nested-interactive` on either tab.
- [ ] Cases C-ROL-91 and C-CLI-151 pass without `knownBug`.

## Tests to add
- Console: `RoleUsers` and `ClientRoles` tests with axe.
- Remove the `knownBug('UIX-234', …)` lines from C-ROL-91 and C-CLI-151.

## Fix 2026-12-19

`RoleUsers` and `ClientRoles` rows follow the UIX-220 pattern: a stretched name link and a sibling menu.
