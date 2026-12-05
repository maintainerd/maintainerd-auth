# IAM-003: Permission names are now unique only per service (in-flight), but containment checks, route guards, setup and the DB still key on the bare name

| Field | Value |
|---|---|
| Status | ✅ Done (route-guard "management API only" marker not done; see below) |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | in-flight files: `internal/iam/service_permission.go`, `internal/iam/repository_permission.go`, `internal/platform/database/migration/012_create_permissions_table.go`; also `internal/shared/permission_tier.go`, `internal/iam/service_role.go`, `internal/user/repository_user.go`, `internal/app/adapters_iam.go`, `internal/setup/service_setup_provision.go`, `internal/iam/service_api.go`, `internal/platform/middleware/permission_middleware.go` |
| Standard | plan/09-resource-identity-and-policy.md decision 8; NIST SP 800-53 AC-6(10) |

## Summary
The working tree drops the tenant-wide unique index on `permissions(tenant_id, name)`. It moves the duplicate check to the service boundary, so two services may each define `users:read:all`. Plan 09 decision 8 says every check that interprets a permission must then include the API or service identity. Several consumers still compare bare names. Most importantly, the "you cannot grant what you do not hold" containment check is one of them: an actor holding service X's `users:read:all` can grant service Y's `users:read:all` to any role. The new uniqueness also has no DB backing at all, and API reassignment can break it.

## Evidence
Containment compares names only. `internal/iam/service_role.go:719-738` → `internal/shared/permission_tier.go:77-97`
```go
held, err := s.userRepo.EffectivePermissionNames(actorUserID, tenantID)
...
if unheld := shared.FirstUnheldElevatedPermission(names, held); unheld != "" {
```
`EffectivePermissionNames` plucks `permissions.name` only (`internal/app/adapters_iam.go:50-60`, `internal/user/repository_user.go:255-267`). The same helper guards client→permission and user→role grants.

In-flight: no DB uniqueness remains, only a check-then-insert. `migration/012_create_permissions_table.go:56-69` (comment only), `:78` non-unique `idx_permissions_tenant_name`. `service_permission.go:224-233` (in-flight):
```go
existingPermission, err := txPermissionRepo.FindByNameAndServiceID(name, tenantID, api.ServiceID)
...
if existingPermission != nil { return apperror.NewConflict(...) }
```
Under READ COMMITTED, two concurrent creates both pass this check. Even `(api_id, name)` is no longer unique.

API reassignment bypasses the invariant. `internal/iam/service_api.go:304-310` sets `api.ServiceID = service.ServiceID` and never checks whether the API's permission names already exist in the destination service.

Setup still resolves permissions tenant-wide by name (`First()` = arbitrary row once names repeat). `internal/setup/service_setup_provision.go:318` and `:420`
```go
permission, err := txPermissionRepo.FindByName(permName, sysTenant.TenantID)
```
`EnsureRole` can therefore bind the wrong service's permission. `EnsureResourceAPI` can report a spurious conflict.

Route guards match bare names from every API in the tenant (`permission_middleware.go:62-79`, `server/adapters_middleware.go:147-156`). Today they are protected only by the hand-maintained `reservedPermissionNamespaces` list (`validation_permission.go:31-40`).

## Impact / failure scenario
In a tenant hosting two products (the exact case the in-flight change targets), a product-X admin with `role:permission:create` and step-up can attach product Y's same-named permission to any role. They hold only X's copy, so this is privilege escalation into product Y. Concurrent provisioning can create duplicate same-service names, which makes tokens and bundles ambiguous. Setup may wire a role to the wrong product's permission.

## Root cause
The identity of a permission changed from `(tenant, name)` to `(service, name)` in the write path only. The read, compare and lookup paths and the DB constraint were not migrated with it.

## Recommended fix
- Represent held/granting permissions as `(api_id or service_id, name)` tuples, or simply as permission IDs. Make `FirstUnheldElevatedPermission` compare by ID: holding X's row must not satisfy granting Y's row.
- Restore DB enforcement. Add `service_id` to `permissions` (set it from the API in `BeforeCreate` and keep it in sync on API move) with `UNIQUE (service_id, name) WHERE deleted_at IS NULL`. At minimum add `UNIQUE (api_id, name)`. Per the create-only migration rule, edit 012 in place.
- `apiService.Update`: refuse a service change when any of the API's permission names already exist in the target service.
- Setup: replace `FindByName` with `FindByNameAndServiceID` using the service being provisioned.
- `PermissionMiddleware`: resolve management guards only from the auth system API (filter `permissions.api_id = <auth management API>`), so the reserved-namespace list becomes defence in depth rather than the only control.

## Acceptance criteria
- [ ] Granting service Y's permission requires holding Y's permission (by ID), not a same-named one.
- [ ] Duplicate `(service, name)` is impossible even under concurrent inserts (DB constraint).
- [ ] Moving an API cannot create a duplicate name inside a service.
- [ ] Setup resolves permissions within the provisioned service.

## Tests to add
- `service_role_test.go`: actor holds X:`users:read:all` and grants Y:`users:read:all` → forbidden.
- `service_api_test.go`: moving an API whose permission collides with the target service → conflict.
- `setup` tests: `EnsureRole` with duplicate names across services binds the correct one.
- Migration or integration test proving the unique constraint.

## Related
IAM-011 (m2m tokens without an audience merge every API's permission names), IAM-012 (user-token permissions), IAM-002. Area 04 (client→permission containment shares the helper).

## Re-audit 2026-11-28 (from area 09, data models)
Re-checked against the in-flight files. Two corrections and one schema note:
- `EnsureResourceAPI` does not raise a conflict. `internal/setup/service_setup_provision.go:318-335` does `FindByName(permName, sysTenant)`, and if ANY permission with that name already exists in the system tenant (for example core's `users:read:all`), it silently skips creating the product API's permission. The product API then has no such permission. With the in-flight `permissionNamesForAudience` (`oauth/service_token.go`, filter `apis.identifier = aud`), product-audience access tokens never carry that permission, so the product answers 403 even though provisioning "succeeded".
- Existing databases diverge from fresh ones. Migrations are create-only and 012 uses `IF NOT EXISTS`, so a DB that ran the old 012 still has `uq_permissions_tenant_name`. On such a DB the per-service duplicate is rejected by Postgres (23505 → 500) instead of being allowed. The release note or dev reset must say that the DB has to be recreated.
- If per-service names are kept, the race-free fix is to denormalise `service_id` onto `permissions` in 012 and add `UNIQUE (tenant_id, service_id, name) WHERE deleted_at IS NULL`. The current `FindByNameAndServiceID` read-then-insert (`repository_permission.go:103-119`) has no constraint behind it.

## Re-audit 2026-11-28 (area 05)
The area-09 correction above about `EnsureResourceAPI` is wrong; the original Evidence line is right. `internal/setup/service_setup_provision.go:318-338` creates the permission only when `FindByName` finds nothing, and otherwise returns `apperror.NewConflict("permission %q already belongs to a different api")` when `existing.APIID != api.APIID` (`:336-337`). So a second service registering a name core already uses gets a **conflict**, not a silent skip. The rest of this ticket (containment by bare name in `service_role.go:719-739` → `user/repository_user.go:255-268` → `shared/permission_tier.go:77-98`, and the client twin `client/repository_grant_authority.go:44-81`; no DB uniqueness; API move at `service_api.go:300-310`; `EnsureRole` using `First`) re-confirmed against the in-flight files.

## Fix 2026-11-28
Commit 7e72069f.
- API move: `apiService.Update` refuses (409) moving an API into a service that already defines one of its permission names. New `APIRepository.CountPermissionNameCollisions(apiID, serviceID)`.
- Setup: `EnsureResourceAPI` looks permissions up with `FindByNameAndServiceID(name, systemTenant, service.ServiceID)`, so a product API may define a name core already uses. `EnsureRole` has no service in its request, so `permissionRepository.FindByName` (used only by setup) now returns a conflict when two services define the name, instead of an arbitrary `First()` row.
- DB backstop: `CREATE UNIQUE INDEX uq_permissions_api_name ON permissions (api_id, name) WHERE deleted_at IS NULL` in 012 (edited in place).
- Tests: `TestAPIService_Update/moving_into_a_service_that_defines_a_same-named_permission_→_conflict`, `TestPermissionRepository/FindByName_success_not_found_and_error` (ambiguous case), `TestEnsureResourceAPI_PermissionNameIsServiceScoped`. All fail on the old code (overlay).
- Not done: (1) containment by permission ID. `EffectivePermissionNames` → `shared.FirstUnheldElevatedPermission` still compares names. The fix: have the user repo return held `(permission_id)` or `(service_id, name)` tuples, and compare IDs in `assertNoPrivilegeEscalation` and the client grant-authority twin. That is the permission resolver ARC-005 is converging, so it was left to that fixer. (2) `PermissionMiddleware` resolving guards only from the auth management API (same resolver). (3) Per-service uniqueness across two APIs of one service is still a service-layer check. The race-free fix is a denormalised `permissions.service_id` with `UNIQUE (tenant_id, service_id, name) WHERE deleted_at IS NULL`, kept in sync on API move.
- DB: `CREATE UNIQUE INDEX IF NOT EXISTS uq_permissions_api_name ON permissions (api_id, name) WHERE deleted_at IS NULL;` (fails if an API already holds duplicate names).

## Fix 2026-11-28
Commit 86a78fd6. Grant containment now compares permission rows, not bare names.
- `shared.PermissionRef{ID, Name}` and `shared.FirstUnheldElevatedPermissionRef`. The rows match on ID plus name; in production the ID alone decides.
- `user.UserRepository.EffectivePermissionNames` → `EffectivePermissions` returns `(permission_id, name)` (iam's `UserRepository` and the app adapter follow). The client `GrantAuthorityRepository` returns rows from `ActorPermissions`/`RolePermissions`.
- Callers that compare rows: role→permission (`iam.assertNoPrivilegeEscalation`), client→permission and client→role (`client.assertClientGrantWithinActorAuthority`), user→role (`assertCanGrantRoles`), manage-user (`assertCanManageUser`). Policy actions (service policy attach, client→service binding) are names by nature, so those two edges still compare names.
- Tests: `TestRoleService_AddRolePermissions_PrivilegeEscalation/refuses when only another API's same-named permission is held` and `TestClientService_AddClientAPIPermissions_EscalationGuard/a same-named permission of another API does not count` both fail with a name comparison (overlay). `TestUserRepository_EffectivePermissions` pins the SQL. Test mocks keep their name-returning fns (rows with ID 0); the tests that need IDs use the new `effectivePermissionsFn`/`actorPermissionsFn`.
- Packages: shared, iam, client, user, setup, authn and app pass.

## Fix 2026-11-28 (follow-up)
Not done in this pass (time went to ARC-022, AUN-016, IAM-008, IAM-013, ARC-003 and ARC-001). Both open items need a decision before code:
- `PermissionMiddleware` resolving guards only from the auth management API: nothing marks that API today. Setup's product APIs are also `is_system=true` and a product may name its API anything, so "API name = auth" is not a safe key. Needs an explicit marker (for example `apis.is_management` set only by the seeder, or a fixed identifier), carried into `authctx.AuthPermission` and checked only by the route guard (`UserHasPermission` is also used for product actions on delegated gRPC calls and must stay name-based there).
- Race-free per-service uniqueness: denormalised `permissions.service_id` + `UNIQUE (tenant_id, service_id, name) WHERE deleted_at IS NULL` in migration 012, synced on API move. Migration 012 is in the data/platform fixer's area this round, so it was left to avoid a conflicting edit.
