# UIX-324: Select All picks the rows of the previous search while the new results are loading

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (case C-IDP-91 failed in CI: one row listed, "100 clients selected") |
| Mode | Both |
| Component | `web/console/src/pages`: `ConnectClientDialog`, `PolicyAssignDialog`, `AssignUsersToRoleDialog`, `AddRolePermissionsDialog`, `AssignClientRolesDialog`, `AddClientApiDialog`, `AddClientApiPermissionsDialog`, `ConnectProviderDialog` |
| Standard | UIX-225, UIX-305 (pickers search on the server) |
| Found | First Playwright run of the UIX-295..305 fixes, 2026-12-25 |

## Summary
Eight pickers send the search to the server after a 500 ms pause and keep the old rows on screen until the answer arrives. Select All stayed clickable during that time and took the old rows. The list then shrank to the matches, with up to 100 rows still selected out of sight.

## Impact / failure scenario
An admin types "support" in Assign Users to Role, clicks Select All at once, sees one user listed and submits: up to 100 users get the role. Only the "100 users selected" line under the list says so.

## Recommended fix
Disable Select All while the rows on screen do not answer the text in the search box.

## Acceptance criteria
- [x] Select All is disabled from the first keystroke until the results of that search are shown.
- [x] A selection made with Select All holds only rows that match the search.

## Tests to add
- Console: `ConnectClientDialog` (during the pause, and while the old rows are kept), `AddRolePermissionsDialog`.
- C-IDP-91 passes unchanged: Playwright waits for the button to be enabled.

## Fix 2026-12-25
Each dialog compares the text in the box with the searched text and reads `isPlaceholderData` from its query; either one disables Select All.
