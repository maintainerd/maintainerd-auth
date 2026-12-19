# UIX-225: The assign dialogs load the first 100 rows and filter them in the browser, so the 101st user, role or permission can never be picked

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-ROL-92, C-CLI-134 and C-CLI-149) |
| Mode | Both |
| Component | `web/console/src/pages/roles/details/components/AssignUsersToRoleDialog.tsx:38-60`, `web/console/src/pages/clients/details/components/AssignClientRolesDialog.tsx:40-67`, `AddClientApiDialog.tsx:48-66`, `AddClientApiPermissionsDialog.tsx`, `ConnectProviderDialog.tsx:44-67` |
| Standard | A picker must reach every row it offers (the `AddRolePermissionsDialog` was fixed for this: its search is sent to the server) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
Each dialog requests `page=1&limit=100` sorted by name and applies the search box to those rows in the browser. With more than 100 users, roles, APIs, permissions or providers, the rest are unreachable: typing the exact name finds nothing, and "Select All" selects only the first page. The roles dialog on a user's page and the permission dialog on a role were already fixed; these five were not.

## Evidence
- Case C-ROL-92 seeds 100 users that sort before `zz-last-…` and searches for it in "Assign Users to Role": no checkbox appears.
- Case C-CLI-134: the seeded Auth API has 125 permissions; `webhook-endpoint:read` sorts after the first 100 and cannot be found in "Add API to Client".
- Case C-CLI-149 does the same with 100 roles in "Assign Roles to Client".

## Impact / failure scenario
A tenant with a few hundred users cannot assign a role to most of them from the role page, and a client cannot be granted the last permissions of the Auth API at all from the console.

## Recommended fix
Send the search to the server (`search`/`name` filter), as `AddRolePermissionsDialog` does, and say "Showing the first N of M" when more match (the strings exist: `roles.addPermissionsDialog.moreApis`).

## Acceptance criteria
- [ ] A user, role, API, permission or provider beyond the first 100 can be found by name and picked.
- [ ] Cases C-ROL-92, C-CLI-134 and C-CLI-149 pass without `knownBug`.

## Tests to add
- Console: dialog tests with a server that has 101+ rows and a search that matches the last.
- Remove the `knownBug('UIX-225', …)` lines from the three cases.
