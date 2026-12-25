# IAM-045: Nobody can grant a permission they created for their own API, so roles and m2m clients cannot use custom APIs

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
Keep the containment rule and restore what it rests on: creating a permission also attaches it to the tenant's super-admin role, in the same transaction. The rule then lets a super-admin grant it, and still refuses an admin with a lesser role.

It opens no way up: `reservedPermissionNamespaces` (`internal/iam/validation_permission.go`) already refuses a custom permission in a namespace the seeder uses, and `PermissionMiddleware` matches seeded names. Pin both with tests.

Not recommended: exempting custom APIs from the rule. Any admin with `role:permission:create` could then give themselves every permission of every custom API.

## Acceptance criteria
- [ ] A super-admin grants a new permission to a role and to an m2m client; a user with the role gets it in the token for that API.
- [ ] An admin without super-admin who may create permissions still cannot grant one they do not hold.
- [ ] No reserved name can be created, by create or by rename.
- [ ] Permissions created through gRPC behave the same.

## Tests to add
- Integration: the journey of `docs/integration/api.md`, from the API to the token's `permissions`.
- Browser: the roles case with a freshly created permission.
