# IAM-045: Nobody can grant a permission they created for their own API, so roles and m2m clients cannot use custom APIs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Critical |
| Confidence | Confirmed (reproduced over REST on a fresh install, 2026-12-25) |
| Mode | Both |
| Component | `internal/iam/service_role.go` (`assertNoPrivilegeEscalation`), `internal/iam/service_service.go` (`assertPolicyWithinActorAuthority`), `internal/client/service_client_access.go`, `internal/iam/service_permission.go` (create) |
| Standard | `docs/integration/api.md` step 2: add `orders:read` and grant it through roles, or to m2m clients |
| Found | The write sweep `TestDocumentedWrites_WorkOnTheRealSchema` |

## Summary
An admin may grant only what they hold. The rule rests on "a super-admin is seeded with every administrative permission, so it does not restrict them". That holds for seeded permissions only. A permission created later belongs to no role, so nobody holds it and nobody can grant it.

## Evidence
As the first super-admin of a fresh install: `POST /services`, `/apis`, `/permissions` (`orders:read`) and `/roles` answer 201. Then:
- `POST /roles/{role}/permissions` answers 403 `you cannot grant "orders:read" because you do not hold it`.
- `POST /roles/{super-admin}/permissions` answers 400 `system role is not allowed to be updated`, so there is no way round it.

The browser tests use seeded permissions "instead of minting new ones" for this reason (`web/e2e/tests/console/roles/roles.ts`), which hid it.

## Impact / failure scenario
An operator who protects their own API with this server cannot give any user or machine client a permission of that API. The `permissions` claim for a custom API is always empty.

## Recommended fix
Keep the containment rule and restore what it rests on, in the one query that every grant check reads (`EffectivePermissions` in `internal/user/repository_user.go`): the holder of the tenant's seeded super-admin role also counts as holding the tenant's own custom permissions.

Considered and not chosen:
- Attaching each new permission to the super-admin role. It writes a row per permission, misses the permissions that already exist, and signs the super-admins out whenever a custom permission changes, because a change ends the sessions of its holders.
- Exempting custom APIs from the rule. Any admin with `role:permission:create` could then give themselves every permission of every custom API.

## Acceptance criteria
- [x] A super-admin grants a new permission to a role and to an m2m client; a user with the role gets it in the token for that API.
- [x] An admin without super-admin who may create permissions still cannot grant one they do not hold.
- [x] No reserved name can be created, by create or by rename.
- [x] Permissions created through gRPC behave the same.

## Tests to add
- Integration: the journey of `docs/integration/api.md`, from the API to the token's `permissions`.
- Browser: the roles case with a freshly created permission.

## Fix 2026-12-26
`EffectivePermissions` is a union of the roles' permissions and, for an active seeded super-admin role, the tenant's active permissions with `is_system = FALSE`. It is read only by the "may this actor grant or manage this" checks (role, user, client, policy, workload federation), so no request is authorized by it and no token changes.

It opens no way up:
- A seeded permission still needs the role to carry it, so a tenant's super-admin does not gain the root-only ones.
- The role must be the seeded one (`is_system`), not one named like it, active, and in the same tenant.
- A custom permission cannot carry a guarded name: every namespace the seeder and the route guards use is in `reservedPermissionNamespaces`, on create and on rename.

A super-admin could not manage a user who held a custom permission either; the same query fixes that.

`docs/integration.md` and `docs/integration/api.md` now say that a client that asks for consent (the default) must request the permissions as scopes. Without it the token has no `permissions`, by design (OAU-027), and the guide did not mention it.

Tests: `TestCustomAPI_PermissionsReachItsTokens` (the guide's journey to a user's and a machine's token, the lesser admin refused, the reserved names refused), `TestGrantAuthority_ActorAndRolePermissions` (the query's limits), `TestUserRepository_EffectivePermissions`. gRPC creates permissions through the same service, and its grants are authorized by the caller's policy, not by this rule. The browser case with a new permission is left to the roles lane.

## Decision 2026-12-26 (owner: "go with the recommended one and the common practice")
Approved as built. It is what the reference products do:
- **Keycloak:** a realm administrator manages the whole realm, roles of its clients included, while an admin with only `manage-users` can assign just the admin roles they hold ([admin permissions](https://docs.redhat.com/es/documentation/red_hat_build_of_keycloak/26.4/html/server_administration_guide/admin_permissions)). That is this rule and its limit.
- **ZITADEL:** `ORG_OWNER` manages everything within its organization ([administrators](https://zitadel.com/docs/guides/manage/console/administrators)).
- **Auth0 and Logto:** an administrator adds any permission of a registered API to a role.
