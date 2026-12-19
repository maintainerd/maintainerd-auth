# UIX-233: Role and client menus, headers and tabs offer actions the caller's role cannot perform

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-ROL-131 and C-CLI-181) |
| Mode | Both |
| Component | `web/console/src/pages/roles/components/RoleActions.tsx`, `pages/roles/details/components/RoleHeader.tsx`, `RolePermissionsTab.tsx`, `RoleUsers.tsx`, `web/console/src/pages/clients/components/ClientActions.tsx`, `pages/clients/details/components/ClientHeader.tsx`, the client Credentials, API Permissions, Roles and Identity Providers tabs |
| Standard | UIX-009 and UIX-217 (the console hides what the server would refuse) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
UIX-217 filtered the user menus by permission. The role and client equivalents still build their items without `useCan`: only `RolePoliciesTab.tsx` checks it. A `role:read`-only or `client:read`-only admin is offered Edit, Deactivate, Delete, Add Permission, Add Users, Rotate Secret, Add API, Assign Role and Connect provider; each ends in a 403 toast (cases C-ROL-132 and C-CLI-182 show the server refuses every one).

## Evidence
- Case C-ROL-131: the row menu of a `role:read` admin lists View Details, Edit Role, Deactivate Role (and Delete Role) instead of View Details only.
- Case C-CLI-181: the same for `client:read` on the row menu, header and four tabs.

## Impact / failure scenario
Not a security hole (the API refuses), but read-only operators are invited to do things that fail.

## Recommended fix
Filter the items and buttons with `useCan` as UIX-217 did for users: `role:update`, `role:delete`, `role:permission:create|delete`, `client:update`, `client:delete`, `client:secret:rotate`, `client:api:create`, `client:role:create`, `client:identity_provider:create`.

## Acceptance criteria
- [ ] A read-only admin sees View Details only, and no write buttons on the details tabs.
- [ ] Cases C-ROL-131 and C-CLI-181 pass without `knownBug`.

## Tests to add
- Console: tests with a read-only permission set, as in `UserActions.test.tsx`.
- Remove the `knownBug('UIX-233', …)` lines from C-ROL-131 and C-CLI-181.

## Fix 2026-12-19

Role and client row menus, headers and tabs check `useCan` with the permission the server route requires (`role:update|delete|permission:create|delete`, `user:update` for the Users tab, `client:update|delete|secret:rotate|api:*|role:*|identity_provider:*`). `RowActions` renders nothing for an empty menu. The service, API, policy and permission menus are separate tickets and are untouched.
