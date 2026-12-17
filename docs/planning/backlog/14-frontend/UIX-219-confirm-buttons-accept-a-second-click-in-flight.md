# UIX-219: Delete and Assign Roles accept a second click while the first request is in flight: double DELETE, double POST

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-42, C-USR-52) |
| Mode | Both |
| Component | `web/console/src/components/dialog/DeleteConfirmationDialog.tsx` (`handleConfirm`), `web/console/src/pages/users/details/components/AssignUserRolesDialog.tsx` (`handleSubmit`) |
| Standard | Exactly-once submission of state-changing actions |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
A fast double click on the type-to-confirm Delete button sends two `DELETE /api/v1/users/{id}`, and on Assign Roles two `POST /api/v1/users/{id}/roles` (two "1 role assigned successfully" toasts). Both buttons are only disabled once the mutation's `isPending` has re-rendered; a second click that lands before that render runs the handler again. The status dialog (`ConfirmationDialog` via `RowActions`) and the create/edit forms do not have the problem (cases C-USR-10, C-USR-24, C-USR-34).

## Evidence
- Case C-USR-42: `["DELETE /api/v1/users/01a2…", "DELETE /api/v1/users/01a2…"]` from one double click.
- Case C-USR-52: two POSTs, two success toasts.
- `DeleteConfirmationDialog.tsx`: `disabled={!isConfirmEnabled}` and `loading={isDeleting}`, with `isDeleting` coming from the caller's `mutation.isPending`.

## Impact / failure scenario
The second DELETE answers 404 and shows an error toast after the success toast; an admin may think the delete failed. A second role POST is harmless today only because assignment is idempotent; any non-idempotent write wired through these dialogs would run twice. Audit logs record the duplicate attempt.

## Recommended fix
Guard in the component, not the caller: keep a local `submitting` ref/state set synchronously on the first click and ignore further clicks until the promise settles (as `RowActions.runConfirm` already does with `isSubmitting`). Apply it in `DeleteConfirmationDialog`, `ConfirmationDialog` and `AssignUserRolesDialog`.

## Acceptance criteria
- [ ] A double click on Delete sends one DELETE; on Assign Roles one POST.
- [ ] Cases C-USR-42 and C-USR-52 pass without `knownBug`.

## Tests to add
- Console: unit tests that fire two clicks before resolving the mutation and assert one call.
- Remove the `knownBug('UIX-219', …)` line from case C-USR-42, C-USR-52 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-17
New `useSubmitOnce` hook (`web/console/src/hooks/useSubmitOnce.ts`): a ref set synchronously ignores a second call until the first settles. Used in `DeleteConfirmationDialog`, `ConfirmationDialog` and `AssignUserRolesDialog`. Tests: `useSubmitOnce.test.ts`, `dialogs.test.tsx`, a double-click case in `AssignUserRolesDialog.test.tsx`. `knownBug` removed from C-USR-42 and C-USR-52.
