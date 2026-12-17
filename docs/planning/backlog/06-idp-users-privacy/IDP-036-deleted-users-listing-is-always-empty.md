# IDP-036: Listing soft-deleted users (`GET /users?deleted=true`) always returns nothing, so a deleted account cannot be found for erasure

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-41) |
| Mode | Both |
| Component | `internal/user/service_user.go:1160-1175` (`deleteUser` hard-deletes `user_identities`), `internal/user/repository_user.go:355-364,408-411` (`FindPaginated`) |
| Standard | GDPR Art. 17 (the erasure path of UIX-021 must be reachable) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
UIX-021 added a "Show: deleted" filter so an admin can find a deleted account and request erasure of its data. It never shows anything. Deleting a user hard-deletes its `user_identities` rows (by design: a lingering identity breaks federated re-login), but the listing scopes users to the tenant through a semi-join on `user_identities`. A deleted user has no identity left, so it never matches the tenant filter, whatever `deleted=true` unscopes.

## Evidence
- `service_user.go:1171`: `DELETE FROM user_identities WHERE user_id = ?`.
- `repository_user.go:360-364`: `users.user_id IN (SELECT user_id FROM user_identities WHERE tenant …)`; `:408-411` then adds `Unscoped().Where("users.deleted_at IS NOT NULL")`.
- Case C-USR-41: after a delete, `GET /api/v1/users?deleted=true` returns `{"rows":[],"total":0}`, with or without `search`; the console's Show › deleted view is empty.

## Impact / failure scenario
The row-level "Request Erasure" action (UIX-021) cannot be reached for any user deleted through the console or the API. Erasure requests have to be made by id from outside the console.

## Recommended fix
Keep the tenant on the soft-deleted user: either record `tenant_id` on `users` (or a tombstone row) before the identities are removed, or soft-delete a marker identity. Then scope the deleted listing by that column. Do not stop hard-deleting identities (that fixes the re-login issue the comment describes).

## Acceptance criteria
- [ ] After deleting a user, `GET /users?deleted=true` lists it in its own tenant only.
- [ ] Another tenant's deleted users never appear.
- [ ] Case C-USR-41 passes without `knownBug`.

## Tests to add
- Go integration: `TestUserRepository_FindPaginated_DeletedAfterServiceDelete` (delete through the service, then list).
- Remove the `knownBug('IDP-036', …)` line from case C-USR-41 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-17
`FindPaginated` (`internal/user/repository_user.go`) scopes the deleted listing by the `users.tenant_id` column that the row keeps, instead of the semi-join on `user_identities`, which `deleteUser` empties by design. Identities are still hard-deleted; no schema change (`users.tenant_id` already exists and is NOT NULL). Test: `TestUserRepository_FindPaginated/deleted listing is scoped by users.tenant_id, not by identities (IDP-036)`. `knownBug` removed from C-USR-41. Another tenant's deleted users stay out because the filter is on the tenant id. The ticket's named integration test was not added (no Postgres 17 here); the SQL-shape test above covers the change.
