# IDP-037: An admin can delete their own account through the management API, including the last super-admin

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-46) |
| Mode | Both |
| Component | `internal/user/service_user.go:1108-1160` (`deleteUser`) |
| Standard | Keycloak and Auth0 keep an admin from removing their own access by accident; self-service deletion is the account app's job (`DELETE /account`) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
`deleteUser` refuses only tenant owners. An admin who opens their own user in the console and confirms Delete removes their account: the session ends, and if they were the only super-admin of a non-owner tenant, nobody can administer it any more.

## Evidence
- `service_user.go:1124-1156`: the deleter is loaded and checked for tenant access, then only the ownership guard runs; there is no `deleterUserUUID == userUUID` check and no last-administrator check.
- Case C-USR-46: the signed-in admin deletes themselves; `GET /api/v1/users/{self}` then answers 404.

## Impact / failure scenario
One mis-click locks an operator (or a whole tenant's administration) out. Self-deletion through the management plane also bypasses the account-deletion flow's grace period and notifications.

## Recommended fix
Refuse with a validation error when `userUUID == deleterUserUUID` ("use account settings to delete your own account"), and refuse removing the last active holder of the super-admin role in the tenant. Hide Delete on the console's own-user page.

## Acceptance criteria
- [ ] `DELETE /users/{self}` answers 400 with an actionable message.
- [ ] Deleting the last super-admin is refused.
- [ ] Case C-USR-46 passes without `knownBug`.

## Tests to add
- Go: `TestUserService_Delete_RefusesSelf`, `TestUserService_Delete_RefusesLastSuperAdmin`.
- Remove the `knownBug('IDP-037', …)` line from case C-USR-46 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-17
`deleteUser` (`internal/user/service_user.go`) refuses `userUUID == deleterUserUUID` with a 400 validation error ("you cannot delete your own account here; use account settings to delete it"), before any lookup, and `assertNotLastSuperAdmin` refuses removing the last active holder of the tenant's super-admin role. Tests: `TestUserService_DeleteByUUID` subtests for self-delete, last super-admin, another remaining, and a failed count. `knownBug` removed from C-USR-46. The console still offers Delete on the own-user page, because C-USR-46 drives that path and expects the 400; the server's message is shown as the error toast and nothing is deleted. Hiding the button is left out on purpose (the server is the guard).

## Fix 2026-12-18

Follow-up: the console no longer offers Delete on the signed-in user's own details page. The menu item is disabled, with a tooltip and an accessible description (`users.actions.deleteSelfHint`); the server stays the guard. Case C-USR-46 now asserts the disabled item, the tooltip, no DELETE request and that the account remains. Tests: `UserHeader.test.tsx` (own page).
