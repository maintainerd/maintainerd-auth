# UIX-238: Reopening Add Permission after Cancel shows the name and description typed before

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-API-91) |
| Mode | Both |
| Component | `web/console/src/pages/apis/details/components/PermissionFormDialog.tsx:50-67` (`reset` only runs when `isEditing`/`permission` changes) |
| Standard | A closed dialog form starts empty the next time (docs/qa/README.md case J) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
`useForm` lives in `PermissionFormDialog`, which stays mounted while the dialog is closed. The `reset` effect depends on `isEditing` and `permission`, which do not change between two "Add Permission" opens, so values typed and abandoned with Cancel or Escape are still there on the next open (and are kept after a successful create too).

## Evidence
- Case C-API-91: open Add Permission, type a name and description, Cancel, open it again: the Permission Name still holds the old value.
- Case C-API-86 sends no request on Cancel or Escape, so the stale values are only a display problem.

## Impact / failure scenario
After creating `reports:read` the next Add Permission opens pre-filled with it and a quick Enter meets a 409; an abandoned half-typed name appears to be a saved draft.

## Recommended fix
Reset the form when the dialog opens (`useEffect` on `open`), or give the dialog `key` the open state so it remounts.

## Acceptance criteria
- [ ] Add Permission opens empty after Cancel, after Escape and after a successful create.
- [ ] Case C-API-91 passes without `knownBug`.

## Tests to add
- Console: `PermissionFormDialog.test.tsx` (reopen after typing shows empty fields).
- Remove the `knownBug('UIX-238', …)` line from C-API-91 in `web/e2e/tests/console/apis/permissions.spec.ts`.

## Fix 2026-12-19

`PermissionFormDialog` resets its form each time it opens.
