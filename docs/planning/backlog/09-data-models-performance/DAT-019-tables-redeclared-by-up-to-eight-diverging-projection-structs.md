# DAT-019: 75 tables are mapped by 133 Go structs — `tenants` and `clients` are each re-declared 8 times with different columns and tags, and some adapters can write those partial copies back

| Field | Value |
|---|---|
| Status | 🟨 Partial (seeder copy removed; authn `users` projection and its lossy adapter removed (ADR-0005 unit A); authn role port narrowed to its two calls (unit C, part 2); authn client port narrowed to its five calls (unit C, part 3); authn invite port down to its three calls, invite's unused `roles` projection deleted (unit C, part 5); authn's unused identity-provider port and its mapping adapter deleted (unit C, part 6); user's five projection ports lose `WithTx` and its session-revoker adapter is deleted (unit C, part 8); oauth's `apis` and `client_apis` projections deleted, the audience rule served by the client domain (unit C, part 10); client's `users`/`user_identities` and iam's `users` projections deleted, the actor read through `user.ActorService` (unit C, part 11); idp's provider and registration-flow services read the actor the same way (unit C, part 12); invite's `clients`, `identity_providers` and `tenants` projections deleted, invite reads through the owning services (unit C, part 17); mfa's `users` projection deleted, mfa reads `shared.UserAccount` through `user.SignInAccountService` (unit C, part 18); user's `user_mfa_backup_codes` projection deleted, recovery spends codes through mfa (unit C, part 20); iam's unused `clients` projection deleted, client's `apis`/`permissions`/`roles` and iam's `tenants` base repositories replaced by the iam and tenant services (unit C, part 21); other cross-domain projections stay with ARC-004) |
| Type | Tech debt · Data integrity |
| Severity | Low |
| Confidence | Confirmed (counted every `TableName()` outside tests and migrations) |
| Mode | Both |
| Component | `internal/{authn,client,iam,idp,invite,oauth,user,mfa,federation}/deps.go`, `internal/oauth/api_audience.go`, `internal/client/model_client.go`, `internal/client/service_binding.go`, `internal/mfa/service_mfa.go`, `internal/app/adapters_*` |

## Summary
To avoid importing each other, domain packages re-declare other domains' tables as local GORM structs. These have their own columns, relationships, defaults and soft-delete behaviour. Nothing keeps them in sync with the migration or the owning model. DAT-004 is the security-relevant fallout (missing `DeletedAt`). The rest is drift and latent foot-guns. Some adapters accept a projection and `Save` it through the owning repository, which would zero every column the projection does not carry; those methods appear unused today but sit on public interfaces.

## Evidence
`TableName()` counts per table (non-test): `tenants` 8, `clients` 8, `users` 6, `user_identities` 6, `roles` 6, `identity_providers` 6, `user_roles` 4, `branding` 4, `user_tokens` 3, `services` 3, `permissions` 3, `client_uris` 3, `client_identity_providers` 3, `apis` 3; 133 structs for 75 tables in total.
Divergence examples: `oauth.Tenant` derives `Identifier` from `Name` in an `AfterFind` hook (`oauth/deps.go:24-46`); `idp.Tenant` does not. `oauth.Client` has 43 fields, `iam.Client` 5. `oauth/api_audience.go:34` re-declares `apis` and `client_apis` beside `iam.API` and `client.ClientAPI`.
Lossy write path: `app/adapters_authn_user.go:27-30`
```go
func (a *authnUserRepoAdapter) CreateOrUpdate(e *authn.User) (*authn.User, error) {
    r, err := a.repo.CreateOrUpdate(toUserUser(e))
```
`app/adapters_authn_user_models.go:35-58` (`toUserUser`) does not copy `Metadata`, `LastLoginAt`, `LoginCount`, `EmailVerifiedAt`, `ExternalID`, `CreatedBy` or `DeletedAt`, so a `Save` would null or zero them. The same shape exists for IdPs, identities, invites, clients, roles and user roles (`adapters_authn_{idp,identity,invite,client,role}.go`).

## Impact / failure scenario
A developer adds a column (or a soft-delete, or a CHECK value) to the owning model. The seven other copies keep reading the old shape, or keep skipping the soft-delete scope, with no compile error. A future call to one of the `CreateOrUpdate` adapters silently wipes columns on a live row.

## Recommended fix
1. Replace table re-declarations with narrow read ports that return DTOs (no GORM tags), implemented once next to the owning model in `internal/app`.
2. Delete adapter write methods that take projections (`CreateOrUpdate` on the authn adapters), or map from a freshly loaded canonical row.
3. Until then, add a reflection test that every projection's columns exist in the migration and that soft-delete tables carry `DeletedAt` (shared with DAT-004).

## Checklist
| # | Item (file / table) | Status |
|---|---|---|
| 1 | `tenants` ×7 projections | ⬜ Todo |
| 2 | `clients` ×7 projections | ⬜ Todo |
| 3 | `users`, `user_identities`, `roles`, `identity_providers` ×5 each | 🟨 Partial (`users` now mapped by idp, mfa and user; client's `user_identities` copy gone) |
| 4 | Remaining duplicated tables (`user_roles`, `branding`, `user_tokens`, `services`, `permissions`, `client_uris`, `client_identity_providers`, `apis`, `client_apis`, `role_permissions`, `invites`, `registration_flows`, `user_trusted_devices`, `user_mfa_backup_codes`) | 🟨 Partial (`client_apis` now mapped only by its owner; oauth's `apis` copy gone) |
| 5 | Lossy `CreateOrUpdate` adapters in `app/adapters_authn_*.go` | 🟨 Partial (user adapter deleted, ADR-0005 unit A) |
| 6 | Projection ↔ migration column test | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Every `TableName()` struct's columns exist in the parsed migration | unit | ⬜ Todo |

## Related
DAT-004, DAT-017, DAT-020.

## Re-audit 2026-11-28
I cross-checked every one of the 133 `TableName()` structs against every `CREATE TABLE` column, using a script over the struct tags plus GORM's default snake_case names. Every tagged column exists except these projection fields. They map to columns that do not exist, so they always read as zero, and a write through them would fail with "column does not exist":
- `Permission.IsDefault` in `internal/client/deps.go:35` and `internal/user/deps.go:85`. `permissions` has no `is_default`, and the user copy even tags `gorm:"column:is_default"`.
- `IdentityProvider.AllowMagicLink` in `internal/client/deps.go:88`. The real flag is `clients.allow_magic_link`.
- `Tenant.Identifier` in `internal/iam/deps.go:16`. The column was dropped; oauth/authn use `gorm:"-"` + `AfterFind`, and iam does neither.
- `IdentityProviderID` on the `clients` projections in `internal/authn/deps.go:44`, `internal/user/deps.go:137` and `internal/invite/deps.go:29`. `clients` has no such column.
- `RegistrationFlow.Identifier` in `internal/invite/deps.go`. `registration_flows` has no `identifier`.
Fix addition: delete these fields or mark them `gorm:"-"` with explicit mapping. The reflection test in item 3 of the fix would have caught all of them.

## Fix 2026-11-28
Removed the re-audit's phantom fields: `Permission.IsDefault` (client, user), `IdentityProvider.AllowMagicLink` (client), `Tenant.Identifier` (iam), `Client.IdentityProviderID` (user, invite), `RegistrationFlow.Identifier` (invite). None was read. On user/invite `Client`, the `IdentityProvider` relation hung off the removed column, so it is `gorm:"-"`: it was never loadable, and `user/service_account.go` still compiles against it (always nil, as before).

Test: `TestProjectionsMatchSchema` (runner, real DB) parses every exported `TableName()` struct against the migrated schema. Every stored column must exist; read-only `->` join fields are skipped. On the old code it reports all seven fields.

Left open, listed in the test's `projectionDebt`: `authn.Client.IdentityProviderID` (authn fixer: delete it) and two authn projections whose relations GORM cannot parse (`authn.Client.ConnectedProviders`, `authn.ClientIdentityProvider.IdentityProvider`; harmless only if GORM never loads them). Items 1-5 (consolidating projections, lossy adapters) are not started.

## Fix 2026-11-28 (sweep)
Commit `56ec714e`. The last three `projectionDebt` entries: `authn.Client.IdentityProviderID` and its `IdentityProvider` / `ConnectedProviders` relations, and `authn.ClientIdentityProvider.IdentityProvider`, are filled in memory by `app/adapters_authn_client_models.go` from `client.Client` and never loaded by GORM through authn, so they are now `gorm:"-"` instead of deleted (login and registration read them). The phantom `clients.identity_provider_id` mapping and both unparsable relations are gone; `TestProjectionsMatchSchema` parses and checks all 133 structs with an empty debt map.
Left: items 1-5 (consolidating the per-package projections, lossy adapters). That is an architecture refactor across packages.

## Fix 2026-11-28 (sweep 3)
Item 5 done (commit `86863f1c`). authn's repository ports embedded `BaseRepositoryMethods`, which forced `internal/app` to implement `CreateOrUpdate` (and `Create`) by converting a partial projection back into the owning model, zeroing every column the projection lacks. authn never called them. The ports now declare only `Create`, and only where authn creates rows (users, identities, user roles, user tokens); the eight `CreateOrUpdate` adapters, the four unused `Create` adapters and their converters (`toClientClient`, `toIdpIDP`, `toIamRole`, `toInviteInvite`) are deleted.
- Test: `TestAuthnProjectionPortsCannotSaveWholeRows` (authn, reflection over the port interfaces). Fails on HEAD.
- Projection drift is guarded by `TestProjectionsMatchSchema` and now `TestProjectionNullabilityMatchesSchema` (DAT-017).
Left: items 1-4. Replacing the 133 per-package projections with read ports is the ARC-004 refactor; `tests/arch` `TestOneStructPerTable` already ratchets it (its allow-list may only shrink), and the architecture fixers own it.

## Fix 2026-12-06

The `authn.User` projection of `users` is gone: it is now an alias of `shared.UserAccount`, which carries no GORM tags and is filled only by `user.SignInAccountService` from the canonical `user.User`. `app/adapters_authn_user.go` (with `toUserUser`, the lossy write path named in the evidence) is deleted; account creation maps to `user.User` inside the user domain. `authn.User` leaves `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`. The other authn projections (identity, token, user role, client, IdP, role, invite) remain.

## Fix 2026-12-06

ADR-0005 unit C, part 2 (branch `arc-c-iam-mfa-tx`): `authn.RoleRepository` loses `WithTx`, and `internal/app/adapters_authn_role.go` keeps only the two calls authn makes (`FindPaginated`, `FindByNameAndTenantID`). Nine forwarding methods over `iam.RoleRepository` that no caller reached (`FindAll`, `FindByUUID`, `FindByUUIDs`, `FindByID`, `UpdateByUUID`, `UpdateByID`, `DeleteByUUID`, `DeleteByID`, `Paginate`) are deleted. The `authn.Role` projection itself stays until roles get a kernel reference type.

## Fix 2026-12-06

ADR-0005 unit C, part 3 (branch `arc-c-client-tx`): `authn.ClientRepository` lists only the five reads authn makes (`FindByClientIDAndIdentityProvider`, `FindByIdentifier`, `FindSystem`, `FindSystemByTenantIdentifierAndName`, `FindByUUIDAndTenantID`) and loses `WithTx`. `internal/app/adapters_authn_client.go` drops 18 methods no caller reached (nine base-repository forwards, `FindSystemByTenantIdentifier`, `FindByNameAndIdentityProvider`, `FindByNameAndTenantID`, `FindByClientID`, `FindAllByTenantID`, `FindDefaultByTenantID`, `FindPaginated`, `SetStatusByUUID`, `DeleteByUUIDAndTenantID`), along with `mapAuthnClients` and the unused `authn.ClientRepositoryGetFilter`. The `authn.Client` projection itself stays (shapes differ) until clients get a kernel reference type.

## Fix 2026-12-06

ADR-0005 unit C, part 5 (branch `arc-c-tenant-invite-tx`): `authn.InviteRepository` loses `WithTx`. `internal/app/adapters_authn_invite.go` keeps only the three calls authn makes (`FindByToken`, `FindByTokenForUpdate`, `MarkAsUsed`) and drops nine base-repository forwards no caller reached, with `mapAuthnInvites`. `invite.Role`, a projection of `roles` behind a `RoleRepository` port that nothing implemented or called, is deleted. The `authn.Invite` projection stays (shapes differ).

## Fix 2026-12-06

ADR-0005 unit C, part 6 (branch `arc-c-idp`): `authn.IdentityProviderRepository` had no caller in authn. The port, its filter type, `internal/app/adapters_authn_idp.go` (nine base-repository forwards plus six finders, including `UpdateByUUID` / `UpdateByID` that returned the projection) and the mapping helpers in `adapters_authn_idp_models.go` are deleted. The `authn.IdentityProvider` projection stays, because `authn.Client` carries it. `authn.RegistrationFlowRoleRepository` loses `WithTx` and its adapter loses an unused field. Items 1-4 are unchanged: idp still declares its own `tenants`, `users`, `user_identities`, `clients`, `roles`, `user_roles`, `client_uris` and `branding` projections.

## Fix 2026-12-06

ADR-0005 unit C, part 8 (branch `arc-c-user-tx`): user's `TenantRepository`, `RoleRepository`, `ClientRepository`, `IdentityProviderRepository` and `UserMFABackupCodeRepository` ports lose `WithTx`, and their adapters in `internal/app/adapters_user.go` read through `Conn(ctx)`. `sessionRevokerAdapter` is deleted: `user.SessionRevoker` now takes authn's session repository directly. The user projections of `tenants`, `roles`, `clients`, `identity_providers` and `user_mfa_backup_codes` stay until those tables get kernel reference types or owning-service ports. Items 1-4 are otherwise unchanged.

## Fix 2026-12-06

ADR-0005 unit C, part 10: `oauth.API` and `oauth.ClientAPI` are deleted (and leave `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`). `client_apis` is now mapped by `client.ClientAPI` alone, and `apis` by `iam.API` and `client.API`. oauth asks `client.ClientService` through `oauth.ClientAudienceChecker` / `ConsentAudiences` / `ExchangeAudiences` instead. Details and counts in ARC-004's Fix of the same date. Items 1-4 stay open for the other tables.

## Fix 2026-12-06

ADR-0005 unit C, part 11: `client.User`, `client.UserIdentity` and `iam.User` are deleted (and leave `projectionModels()`). client and iam read the acting user as `shared.ActorRef` from `user.ActorService`, which fills it from the canonical `user.User`. Item 3: `users` is now mapped by idp, mfa and user only; `user_identities` loses client's copy. Details and counts in ARC-004's Fix of the same date.

## Fix 2026-12-06

ADR-0005 unit C, part 12: idp's provider and registration-flow services read the acting user as `shared.ActorRef` from `user.ActorService` instead of loading `idp.User` with its identities. The `idp.User` projection stays: the federation service still provisions and links users through it. Items 1-4 are unchanged in count (`users` is still mapped by idp, mfa and user). Details in ARC-004's Fix of the same date.

## Fix 2026-12-06

ADR-0005 unit C, part 17 (branch `arc-c-invite-owners`, ARC-004): invite's `TenantRecord` (`tenants`), `IdentityProvider` (`identity_providers`) and `Client` (`clients`) projections are deleted, with `internal/app/adapters_invite.go`. invite reads clients, redirect URIs, registration flows and their roles, role holdings and the tenant slug through the client, idp, user and tenant services (`shared.ClientRef`, `shared.RegistrationFlowRef`). They leave `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`. invite's `RegistrationFlow` stays as the list's preload relation (row 4's `registration_flows`).

## Fix 2026-12-06

ADR-0005 unit C, part 18 (branch `arc-c-mfa-user-owner`, ARC-004): `mfa.User` (`users`) is deleted, with its base repository in `internal/app/adapters_mfa.go`, and leaves `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`. mfa reads the account as `shared.UserAccount` and writes its MFA flags through `user.SignInAccountService`. Item 3: `users` is now mapped by idp and user only. mfa's `user_trusted_devices` record stays. Details and counts in ARC-004's Fix of the same date.

## Fix 2026-12-06

ADR-0005 unit C, part 20 (branch `arc-c-user-owners`, ARC-004): `user.UserMFABackupCode` (`user_mfa_backup_codes`) is deleted, with its base repository in `internal/app/adapters_user.go`, and leaves `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`; `user_mfa_backup_codes` is now mapped by mfa alone. The user domain's tenant and identity-provider shadow repositories are deleted too; `user.Tenant` and `user.IdentityProvider` stay only as preload relations. Details and counts in ARC-004's Fix of the same date.

## Fix 2026-12-06

ADR-0005 unit C, part 21 (branch `arc-c-iam-client-owners`, ARC-004): `iam.Client` (`clients`) is deleted; it and its port had no caller. It leaves `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`, and `clients` loses iam's copy. The base repositories over `client.API`, `client.Permission`, `client.Role` and `iam.Tenant` are deleted: the client domain reads through `iam.APIService`, `iam.PermissionService` and `iam.RoleService`, and iam through `tenant.TenantService`. Those four projections stay only as preload relations and the client's own audience queries. Details and counts in ARC-004's Fix of the same date.

