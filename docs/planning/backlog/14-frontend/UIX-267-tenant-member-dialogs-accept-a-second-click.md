# UIX-267: The tenant member dialogs (Add Member, Change role, Invite, Transfer ownership) accept a second click while the first request is in flight

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-TEN-85, C-TEN-86, C-TEN-87 and C-TEN-88) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/details/members/AddMemberDialog.tsx` (`handleSubmit`), `MemberRoleDialogs.tsx` (`save`, `send`), `TransferOwnershipDialog.tsx` (`handleSubmit`) |
| Standard | Exactly-once submission of state-changing actions (UIX-219, UIX-226) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
UIX-219 and UIX-226 put `useSubmitOnce` on the delete, confirm, assign and attach dialogs. The four dialogs of the tenant Members tab still rely on `isPending` re-rendering the button as disabled, so a fast double click sends two requests. Remove Member goes through the guarded type-to-confirm dialog and sends one.

## Evidence
- C-TEN-85: two `POST /api/v1/tenants/<id>/members` from one double click on Add Member (the second answers 409, shown as a failure after the success).
- C-TEN-86 and C-TEN-88: two `PATCH …/members/<id>/role`. C-TEN-87: two `POST …/members/invites`, i.e. two invitation emails.

## Impact / failure scenario
A duplicate invitation email, and a 409 error toast that follows a successful add.

## Recommended fix
Wrap the four submit handlers in `useSubmitOnce` (`web/console/src/hooks/useSubmitOnce.ts`).

## Acceptance criteria
- [ ] A double click on each of the four dialogs sends one request.
- [ ] Cases C-TEN-85…88 pass without `knownBug`.

## Tests to add
- Console: a double-click test per dialog, as in `AssignUserRolesDialog.test.tsx`. Remove the `knownBug('UIX-267', …)` lines from C-TEN-85…88 in `web/e2e/tests/console/tenants/members.spec.ts`.

## Fix
The submit handlers of Add Member, Change role, Invite and Transfer ownership are wrapped in `useSubmitOnce`. Vitest: `AddMemberDialog.test.tsx` and `MemberDialogsDoubleClick.test.tsx` (a double click sends one request); the markers are removed from C-TEN-85 to C-TEN-88.
