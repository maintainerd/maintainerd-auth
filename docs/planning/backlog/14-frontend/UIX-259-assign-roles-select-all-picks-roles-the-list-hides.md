# UIX-259: Select All in the registration flow Assign Roles dialog selects every role of the tenant, including the system and inactive roles the list hides

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-REG-72) |
| Mode | Both |
| Component | `web/console/src/pages/registration-flows/details/components/AssignRegistrationFlowRolesDialog.tsx:68-80` (`handleSelectAll` reads `rolesData.rows`, not `assignableRoles`) |
| Standard | Select All selects what is listed |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The list is filtered to custom, active roles that are not yet assigned (`assignableRoles`, `filteredRoles`), but `handleSelectAll` builds its selection from the unfiltered `rolesData.rows`. After Select All the counter counts roles the list does not show, and Assign Roles sends the system roles too, which the server refuses with a 403. Search is ignored as well.

## Evidence
- C-REG-72: search one custom role (one row listed), press Select All: the counter reads more than "1 role selected", because the hidden system roles are in the selection too.

## Impact / failure scenario
Select All makes the dialog unusable on any tenant that has the built-in roles: the whole assignment is refused.

## Recommended fix
Select from `filteredRoles` (the rows the user sees), and toggle Deselect All on that same set.

## Acceptance criteria
- [ ] Select All selects exactly the listed roles; the counter matches.
- [ ] Case C-REG-72 passes without `knownBug`.

## Tests to add
- Console: `AssignRegistrationFlowRolesDialog.test.tsx` (system role in the data, Select All). Remove the `knownBug('UIX-259', …)` line.
