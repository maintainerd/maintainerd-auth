# UIX-226: The Add Permissions, Assign Users, Attach policy, Add API, Assign Roles and Connect provider dialogs accept a second click while the first request is in flight

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-ROL-63, C-ROL-83, C-ROL-100, C-CLI-124, C-CLI-142 and C-CLI-162) |
| Mode | Both |
| Component | `web/console/src/pages/roles/details/components/AddRolePermissionsDialog.tsx` (`handleSubmit`), `AssignUsersToRoleDialog.tsx` (`handleSubmit`), `RolePoliciesTab.tsx` (`doAttach`), `web/console/src/pages/clients/details/components/AddClientApiDialog.tsx`, `AssignClientRolesDialog.tsx`, `ConnectProviderDialog.tsx` |
| Standard | Exactly-once submission of state-changing actions (UIX-219) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
UIX-219 added `useSubmitOnce` and applied it to the delete and confirmation dialogs and to the user's Assign Roles dialog. Three sibling dialogs on the role page and three on the client page still rely on `isPending` re-rendering the button as disabled, so a fast double click sends two requests.

## Evidence
- Case C-ROL-63: `["POST /api/v1/roles/<id>/permissions", "POST /api/v1/roles/<id>/permissions"]` from one double click on Add Permissions.
- Case C-ROL-83: two `POST /api/v1/users/<id>/roles`.
- Case C-ROL-100: two `POST /api/v1/roles/<id>/policies/<policy>`.
- Cases C-CLI-124, C-CLI-142 and C-CLI-162: two `POST /api/v1/clients/<id>/apis`, `…/roles` and `…/identity_providers`.

## Impact / failure scenario
The second request is answered 200 today because these writes are idempotent, but each one is audited twice and a non-idempotent write wired through the same pattern would run twice.

## Recommended fix
Wrap the six submit handlers in `useSubmitOnce` (`web/console/src/hooks/useSubmitOnce.ts`).

## Acceptance criteria
- [ ] A double click on each of the six dialogs sends one request.
- [ ] Cases C-ROL-63, C-ROL-83, C-ROL-100, C-CLI-124, C-CLI-142 and C-CLI-162 pass without `knownBug`.

## Tests to add
- Console: a double-click unit test per dialog, as in `AssignUserRolesDialog.test.tsx`.
- Remove the `knownBug('UIX-226', …)` lines from the six cases.

## Fix 2026-12-19

The six submit handlers (`AddRolePermissionsDialog`, `AssignUsersToRoleDialog`, `RolePoliciesTab`, `AddClientApiDialog`, `AssignClientRolesDialog`, `ConnectProviderDialog`) run through `useSubmitOnce`; the form `preventDefault` stays outside the guard.
