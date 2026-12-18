# UIX-217: User row and details menus offer Edit, status and Delete to an admin whose role cannot perform them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-71) |
| Mode | Both |
| Component | `web/console/src/pages/users/components/UserActions.tsx`, `web/console/src/pages/users/details/components/UserHeader.tsx` |
| Standard | UIX-009 (the console hides what the server would refuse) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
UIX-009 hides the "New User" button and refuses `/users/create` for a caller without `user:create`, but the row menu and the details header build their items without `useCan`. A `user:read`-only admin is offered Edit User, Deactivate User, Suspend User and Delete User; choosing one ends in a 403 toast (the server enforces it, case C-USR-72).

## Evidence
- `UserActions.tsx`: `items` is built unconditionally.
- Case C-USR-71: a user whose only role holds `user:read` opens a row menu and sees five items instead of `View Details`.

## Impact / failure scenario
Not a security hole (the API refuses), but read-only operators are invited to do things that fail, which is what UIX-009 set out to remove.

## Recommended fix
Filter the items with `useCan`: Edit and status changes need `user:update`, Delete needs `user:delete`, Erasure and MFA reset their own permissions (see `lib/access.ts` and the backend `routes.go`). Apply the same to the header's Edit button and ⋮ menu.

## Acceptance criteria
- [ ] A `user:read`-only admin sees only View Details in the row menu and no Edit/⋮ write items on the details page.
- [ ] A full admin still sees every item.

## Tests to add
- Console: `UserActions.test.tsx` with a read-only permission set.
- Remove the `knownBug('UIX-217', …)` line from case C-USR-71 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-18

Fixed at the root: the row menu and the details header filter their items with a shared `useUserAccess` hook: edit and status changes follow the edit route's rule (`canAccess('/users/:id/edit')`, i.e. `user:update`), Delete and erasure need `user:delete` (added to `lib/access.ts` and to the permissions the test session grants). The header hides Edit and the ⋮ menu when nothing is left. Follow-up from IDP-037: on the signed-in user's own page Delete is disabled, with a tooltip and an accessible description (`users.actions.deleteSelfHint`).

Files: `useAccess.ts`, `access.ts`, `UserActions.tsx`, `UserHeader.tsx`.

Tests: `UserActions.test.tsx` and `UserHeader.test.tsx` (read-only, update-only, delete-only, self); cases C-USR-71 un-marked and C-USR-46 rewritten to assert the disabled item and no DELETE request.
