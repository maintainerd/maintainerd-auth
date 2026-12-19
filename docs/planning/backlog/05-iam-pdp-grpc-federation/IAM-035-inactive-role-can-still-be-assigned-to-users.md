# IAM-035: A deactivated role can still be assigned to users, although the console says it cannot

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-ROL-56) |
| Mode | Both |
| Component | `internal/user/service_user_role.go:55-110` (`assignUserRoles`), `web/console/src/i18n/locales/en/roles.json` (`roles.deactivateDialog.description`) |
| Standard | A status the console promises must be enforced by the server |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
"Deactivate Role" tells the operator "It can no longer be assigned to users." `POST /users/{id}/roles` loads the roles, checks tenant and grant authority, and assigns them without looking at `role.Status`. An inactive role is assigned with 200.

## Evidence
- Case C-ROL-56: after `PUT /roles/{id}/status {"status":"inactive"}`, `POST /users/{id}/roles {"role_ids":[<id>]}` answers 200 and the user then lists the role.
- `assignUserRoles` reads `roles` and runs `assertCanGrantRoles`; there is no `Status` check.

## Impact / failure scenario
An operator who deactivates a role to stop new grants still sees new holders appear (API, invitations, registration flows that name the role). Whether a deactivated role still grants permissions is covered by case C-ROL-57.

## Recommended fix
Refuse `inactive` roles in `assignUserRoles` (400 "role is inactive"), and in the client, invitation and registration-flow role assignment paths that share the rule.

## Acceptance criteria
- [ ] Assigning an inactive role answers 400 and assigns nothing.
- [ ] Case C-ROL-56 passes without `knownBug`.

## Tests to add
- Go: a service test for `assignUserRoles` with an inactive role.
- Remove the `knownBug('IAM-035', …)` line from case C-ROL-56.
