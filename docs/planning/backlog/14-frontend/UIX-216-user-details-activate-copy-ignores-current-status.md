# UIX-216: The user details page shows the "inactive" activation text for suspended and pending users

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-33) |
| Mode | Both |
| Component | `web/console/src/pages/users/details/components/UserHeader.tsx` (Activate menu item) |
| Standard | Consistent copy between the listing and the details page |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
The list row's Activate action picks a description per status (`activateInactive`, `activateSuspended`, `activatePending` in `UserActions.tsx`). The details page always uses `users.statusDialogs.activateInactive`, so activating a suspended user says "Are you sure you want to activate this user?" instead of explaining that a suspended account is being restored.

## Evidence
- `UserHeader.tsx`: `setStatusAction({ status: "active", …, description: t("users.statusDialogs.activateInactive") })` for every non-active status.
- Case C-USR-33: the dialog for a suspended user reads "Are you sure you want to activate this user? They will be able to sign in and access the system."

## Impact / failure scenario
An admin restoring a user suspended for a security reason gets no reminder of that from the details page.

## Recommended fix
Reuse `STATUS_ACTIONS` from `UserActions.tsx` in the header (export it), so both menus offer the same transitions with the same copy.

## Acceptance criteria
- [ ] The details page's Activate dialog for a suspended user shows `activateSuspended`, for a pending user `activatePending`.

## Tests to add
- Console: `UserHeader.test.tsx` per status.
- Remove the `knownBug('UIX-216', …)` line from case C-USR-33 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-18

Fixed at the root: the details header builds the status items from the exported `STATUS_ACTIONS` of the row menu, so both menus offer the same transitions with the same per-status copy.

Files: `UserHeader.tsx`, `UserActions.tsx`.

Tests: `UserHeader.test.tsx` (inactive, suspended, pending copy); case C-USR-33 un-marked.
