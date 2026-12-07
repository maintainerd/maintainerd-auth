# ARC-004: Domain boundaries are bypassed at the persistence layer — 52 shadow GORM mappings, 29 shadow repositories in `internal/app`, raw SQL on other domains' tables

| Field | Value |
|---|---|
| Status | 🟨 Partial (row 19 done and raw-SQL growth frozen; row 1 `users` projection gone (ADR-0005 unit A); oauth transactions in ctx, no `WithTx` (unit C, part 1); iam and mfa likewise (unit C, part 2); client likewise (unit C, part 3); event, webhook, branding and federation likewise, `event.Service.Emit` takes no `*gorm.DB` (unit C, part 4); tenant and invite likewise, `TenantSeeder` and `UserProvisioner` take no `*gorm.DB`, invite's `roles` projection removed (unit C, part 5); idp likewise, authn's unused identity-provider port and its adapter deleted (unit C, part 6); notifier, secpolicy, authevent and authn's own repositories likewise (unit C, part 7); the user domain and setup likewise, `WithTx` gone from `internal/` and the `*gorm.DB` port allow-list empty (unit C, part 8); user, tenant and oauth ports split so the owning services satisfy them without forwarding adapters (unit C, part 9); the API-audience rule moves to the client domain and oauth stops reading `apis`/`client_apis` (unit C, part 10); client and iam read the acting user through `user.ActorService`, their `users`/`user_identities` projections gone (unit C, part 11); idp's provider and registration-flow services read the acting user through `user.ActorService` (unit C, part 12); row 11 done, the machine-client permission SQL moves to the client domain (unit C, part 13); row 17 done, the dashboard counts through the owning services (unit C, part 14); oauth's raw SQL on `user_sessions`, `registration_flows` and `permissions` moves to authn, idp and the client domain (unit C, part 15); idp's back-channel `user_sessions` read and the user service's `user_sessions`/`oauth_refresh_tokens` revokes on disable, reset and delete go through authn and the oauth refresh repository (unit C, part 16); row 14 done, invite reads `clients`, `client_uris`, `registration_flows`, `registration_flow_roles`, `user_roles` and `tenants` through their owners and its `clients`, `identity_providers` and `tenants` projections and `adapters_invite.go` are gone (unit C, part 17); mfa reads and writes the user row and its policy tenant through `user.SignInAccountService`, its `users` projection and `adapters_mfa.go` are gone (unit C, part 18); the composition root's raw SQL on `invites`, `registration_flow_roles`, `role_permissions` and `users` moves to the invite, idp, iam and user domains, and the redeem-time grant cap moves from `internal/app` into authn (unit C, part 19); rows 1 (other tables)–10, 12–13, 15–16, 18, 20–21 left) |
| Type | Architecture · Security-relevant design · Tech debt |
| Severity | High |
| Confidence | Confirmed |
| Component | `internal/{authn,client,federation,iam,idp,invite,mfa,oauth,user}/deps.go`, `internal/app/adapters_*.go`, `internal/{user,mfa,invite,oauth,dashboard,authn}/service_*.go`, `internal/platform/{email,sms}`, `internal/oauth/cleanup_runner.go` |

## Summary
The documented decoupling ("consumer interface in `deps.go`, adapter in `internal/app` bound to the upstream **service**") is in practice decoupling of *imports* only. Nine domains declare GORM projection structs with `TableName()` pointing at tables they do not own:
- `tenants` is mapped by 8 Go structs in 8 packages;
- `clients` by 8;
- `users` by 6.

`internal/app` then builds 29 second repository implementations (`database.NewBaseRepository[idp.Tenant]…`) over those shadow structs, instead of calling the owning service. Services and platform helpers issue raw `tx.Table("…")` writes against foreign tables. Owner invariants, soft-delete rules, tenant scoping and the tenant-isolation predicate (ARC-005) are therefore re-implemented per consumer, and the compiler cannot tell you when a schema change breaks a consumer. A dropped column has already forced edits across several projections.

## Evidence
A shadow model whose comment records the schema-drift cost (`internal/authn/deps.go:24-40`):
```go
	// Identifier is the tenant slug. The tenants.identifier COLUMN was dropped —
	// the DNS-safe name is now the slug — so this must be gorm:"-" or every
	// SELECT through this projection asks for a column that no longer exists.
	// Mirrored from Name in AfterFind, matching internal/oauth's projection.
	Identifier string `gorm:"-"`
	…
func (Tenant) TableName() string { return "tenants" }
```
The "adapter" is really a second repository (`internal/app/adapters_idp.go:16-17,28-29`):
```go
func newIDPTenantRepo(db *gorm.DB) idp.TenantRepository {
	return &idpTenantRepo{database.NewBaseRepository[idp.Tenant](db, "tenant_uuid", "tenant_id")}
func newIDPUserRepo(db *gorm.DB) idp.UserRepository {
	return &idpUserRepo{database.NewBaseRepository[idp.User](db, "user_uuid", "user_id")}
```
A user service writing authn's and oauth's tables (`internal/user/service_user.go:764-772`):
```go
	if e := tx.Table("user_sessions").
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Updates(map[string]any{"revoked_at": now, "revoked_reason": reason}).Error; e != nil {
	if e := tx.Table("oauth_refresh_tokens").
```
A platform helper reading notifier's table and encoding the system-tenant fallback rule (`internal/platform/sms/factory.go:22-37`). An oauth worker constructing five other domains' repositories (`internal/oauth/cleanup_runner.go:26-35`).

Contrast with the reference `internal/tenant/deps.go`: consumer interfaces (`UserReader`, `AccessActor`) and projections with no `TableName`.

## Target pattern
TARGET-ARCHITECTURE R4 + R14.
- **One Go struct per table**, in the owning package.
- `deps.go` projections are plain structs without gorm tags or hooks.
- Adapters in `internal/app` call the **owner's service**, or a narrow owner-exported reader. They never call `NewBaseRepository` over a foreign table.
- Cross-domain side effects (revoke sessions on password change, purge expired rows) are owner-service calls or owner-side event subscribers, inside a shared `UnitOfWork` when they must be atomic.
- Navigation across aggregates uses IDs + service calls, not `Preload` of foreign relations.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/authn/deps.go` | maps `tenants identity_providers clients client_identity_providers users user_identities user_tokens user_roles roles invites` (10) | 🟨 Partial (`users` now `shared.UserAccount` via `user.SignInAccountService`; 9 left) |
| 2 | `internal/idp/deps.go` | maps `tenants user_identities users clients roles client_uris branding user_roles` (8) | 🟨 Partial (the provider and registration-flow services find the actor through `user.ActorService` behind `idp.ActorReader`; all 8 projections stay, the federation services still use `users` and `user_identities` for JIT and linking) |
| 3 | `internal/client/deps.go` | maps `apis permissions tenants identity_providers users user_identities roles` (7) | 🟨 Partial (`users`, `user_identities` gone: the actor is `shared.ActorRef` from `user.ActorService` behind `client.ActorReader`; 5 left) |
| 4 | `internal/oauth/deps.go`, `api_audience.go:34,46` | maps `tenants identity_providers client_identity_providers clients services client_uris user_identities` + `apis client_apis` (9) | 🟨 Partial (`apis`, `client_apis` gone: the audience rule is `client.ClientService` behind `oauth.ClientAudienceChecker`; 7 left) |
| 5 | `internal/user/deps.go` | maps `tenants permissions roles role_permissions clients identity_providers user_mfa_backup_codes` (7) | ⬜ Todo |
| 6 | `internal/iam/deps.go` | maps `tenants user_identities users clients user_roles user_tokens` (6) | 🟨 Partial (`users` gone: `iam.ActorReader` is `user.ActorService`; 5 left, `user_identities` stays for the token invalidator) |
| 7 | `internal/invite/deps.go` | maps `tenants identity_providers clients roles registration_flows` (5) | 🟨 Partial (`roles` gone in part 5; `tenants`, `identity_providers`, `clients` gone in part 17; `registration_flows` stays only as the `Invite.RegistrationFlow` relation the list preloads, row 21) |
| 8 | `internal/mfa/deps.go`, `service_mfa.go:211` | maps `users`, `user_trusted_devices` | 🟨 Partial (`users` gone: mfa reads `shared.UserAccount` through `user.SignInAccountService` behind `mfa.UserAccounts`, unit C part 18; `user_trusted_devices` stays) |
| 9 | `internal/federation/deps.go`, `internal/client/service_binding.go:20` | maps `clients`; `services` | ⬜ Todo |
| 10 | `internal/app/adapters_idp.go`, `adapters_user.go`, `adapters_oauth.go`, `adapters_client.go`, `adapters_iam.go`, `adapters_invite.go`, `adapters_tenant.go`, `adapters_mfa.go`, `adapters_authn_{client,identity,idp,invite,role,tokens,user}.go` | 29 `NewBaseRepository` shadow repos + 38 raw query calls | 🟨 Partial (`iamUserRepo` and the client `users`/`tenants` base repositories deleted, unit C part 11; `adapters_invite.go` and its two base repositories deleted, unit C part 17; `adapters_mfa.go` and its `users` base repository deleted, unit C part 18; the raw `invites`, `registration_flow_roles`, `role_permissions` and `users` queries in `adapters_idp.go`, `adapters_authn_invite.go` and `adapters_authn_account_link.go` deleted, unit C part 19) |
| 11 | `internal/app/adapters_oauth_client_perms.go:20-98` | permission resolution via raw `client_permissions`/`client_roles` queries (79-line func, cc 11, coverage-ignored) | ✅ Done (`client.ClientService.ResolvePermissions` over two client repository queries; the adapter is deleted, unit C part 13) |
| 12 | `internal/user/service_user.go:764,770,1038,1221,1430,2244,2260,2390` | raw writes/reads on `user_sessions`, `oauth_refresh_tokens`, `tenant_members`, `user_mfa_*` | 🟨 Partial (admin disable, update, password reset and delete end sessions through `authn.SessionRecordService` and refresh tokens through oauth's refresh repository, unit C part 16; erasure's `user_sessions`/`oauth_refresh_tokens` UPDATEs, `tenant_members` and `user_mfa_*` left) |
| 13 | `internal/mfa/service_mfa.go:376,505,892,958,968,1935` | `s.db.Model(&User{})` writes on `users`; reads `user_identities` | 🟨 Partial (the `users` flag writes and the `user_identities` tenant read go through `user.SignInAccountService`, unit C part 18; the step-up `UPDATE user_sessions` waits for the MTN-005 R3 decision noted in part 16) |
| 14 | `internal/invite/service_invite.go:156-188` | raw `registration_flows`, `clients`, `registration_flow_roles`, `user_roles` | ✅ Done (idp, client and user services behind `invite.RegistrationFlowReader`, `ClientReader` and `RoleHolder`; the `client_uris` and `tenants` reads too, unit C part 17) |
| 15 | `internal/oauth/service_authorize.go:466,536`, `service_session.go:338`, `service_backchannel_logout.go:76` and the token service's `permissions` read | raw `user_sessions`, `registration_flows`, `clients`, `permissions` | 🟨 Partial (`user_sessions` through `authn.SessionRecordService`, `registration_flows` through `idp.RegistrationFlowService.SignupFlowID`, `permissions` through `client.ClientService.UserPermissionNamesForAudience`, unit C part 15; the back-channel logout participants query is left) |
| 16 | `internal/authn/service_sms_login.go:351` | raw `sms_config` (notifier's table) | ⬜ Todo |
| 17 | `internal/dashboard/service.go:51-83` | raw `users`, `auth_events` counts | ✅ Done (the summary counts through the user, iam, client, idp and authevent services behind `dashboard.StatusCounter` / `AuthEventCounter`; no SQL left in `internal/dashboard`, unit C part 14) |
| 18 | `internal/platform/email/{email.go:55,63, factory.go:28,38, template.go:99}`, `internal/platform/sms/{factory.go:23,33, template.go:67}` | platform reads `email_config`, `sms_config`, `email_templates`, `sms_templates`, `tenants` | ⬜ Todo |
| 19 | `internal/oauth/cleanup_runner.go:26-35` | constructs `user`, `notifier`, `invite`, `mfa`, `authn` repositories | ⬜ Todo |
| 20 | `internal/app/issuer_allowlist.go`, `adapters_oauth_dpop.go` | raw `clients` queries in the composition root | ⬜ Todo (`issuer_allowlist.go` no longer exists; `adapters_oauth_dpop.go` and `adapters_tenant_gate.go` read `clients`/`tenants` by public id with no tenant, so their owner-side query needs an MTN-005 R3 decision first, see part 19) |
| 21 | Cross-aggregate `Preload` — `internal/client/repository_client.go` (31), `internal/user/repository_user.go` (6), `internal/app/adapters_oauth.go` (5), `internal/iam/repository_{api,permission}.go`, `internal/oauth/repository_*` | 93 `Preload` calls, 21× `Preload("Tenant")`; 89 call sites pass relation names from callers, including handlers | ⬜ Todo |
| 22 | `internal/tenant/deps.go` | interfaces + untagged projections (reference) | ✅ Done |

## How to enforce going forward
- `tests/arch/tables_test.go`: collect every `TableName()` return value and every `Table("…")` literal outside `repository_*.go`/`migration/`. Fail on a table claimed by two packages, or touched outside its owner. Seed the allow-list with today's list and shrink it.
- Semgrep rule: `database.NewBaseRepository[$PKG.$T](...)` in `internal/app` → error.
- Review rule: a PR that adds a field to an owner model must not need edits in another package's `deps.go`.

## Related
ARC-005 (duplicated tenant-access predicate that rides on these projections), ARC-010 (import-level coupling), ARC-011 (composition root as dumping ground), PLT-015, PLT-016, IDP-016

## Fix 2026-11-28
Not touched. `tests/arch` `TestOneStructPerTable` now holds the 78 shadow table mappings as a shrinking allow-list, so new ones fail.

## Fix 2026-11-28
Not touched. Time went to the minter- and resolver-blocked IAM items.

## Fix 2026-11-28 (follow-up)
Not reached in this pass; no code changed for them on this branch. ARC-006 row 4 (user/profile gRPC `resolveTenant` without a boundary) is already closed by the shared `GRPCAssertCallerMayActOnTenant`, which now also carries the IAM-013 target check.

Checklist row 19 (`internal/oauth/cleanup_runner.go` constructs user/notifier/invite/mfa/authn repositories) → ✅ Done.

## Fix 2026-12-06

ADR-0005 unit A (branch `arc-a-foundation`): the foundation and the `authn` <-> `user` reference pair.

- `internal/platform/database/tx.go`: `database.RunInTx(ctx, db, fn)` opens a transaction and hands `fn` a ctx that carries it; a ctx that already carries one reuses it. `database.Conn(ctx, db)` returns that transaction, unless `db` is already a transaction (a `WithTx` repository keeps its binding). `BaseRepository` reaches the database only through `Conn`, so every base-backed repository joins a `RunInTx` transaction. Tests: `TestRunInTx_CommitsAndConnJoins`, `TestRunInTx_RollsBackOnError`, `TestRunInTx_RollsBackOnPanic`, `TestRunInTx_NestedReusesOuterTransaction`, `TestRunInTx_NestedErrorRollsBackOuter`, `TestConn`, `TestBaseRepository_ConnJoinsCtxTransaction`.
- Every `internal/user` repository uses `r.Conn(ctx)` / `database.Conn(ctx, r.db)`.
- `internal/shared/user_account.go`: `shared.UserAccount` (the sign-in view of a user row, no GORM tags) and `shared.RoleRef`. `user.SignInAccountService` (`internal/user/service_user_signin_account.go`) fills them; `authn.User` is now an alias of `shared.UserAccount` and `authn.UserRepository` lists only the nine calls authn makes. `internal/app/adapters_authn_user.go` and its mapping code are deleted; the app passes the user service straight in.
- authn's other user ports are narrowed and lose `WithTx`: `UserIdentityRepository` (3 calls), `UserTokenRepository` (4), `UserRoleRepository` (2), `UserPasswordHistoryRepository` (the user repository satisfies it directly; its forwarding adapter is deleted), `UserConsentRecorder` (no `*gorm.DB`; `user.UserConsentService.Record` reads the transaction from ctx).
- Every authn transaction (`login`, `register` x2, `reset password`, `forgot password`, `email verification` x2, `magic link` x2, `SMS login`) runs through `database.RunInTx`. Only the calls that were bound to the transaction before receive the transaction ctx; auth-event and other side writes keep the outer ctx, so what commits or rolls back together is unchanged.

Counts (non-test `WithTx` methods and interface entries under `internal/`; non-test lines in `internal/app/adapters_*.go`): `WithTx` 222 -> 212; adapter lines 3,734 -> 3,237; ports in a `deps.go` that mention `*gorm.DB` 45 -> 39.

Left for unit C: authn's client, IdP, role, invite and registration-flow ports still take `WithTx(tx)` with `tx := database.Conn(txCtx, s.db)`; the user domain's own services still use `WithTx` internally; authn still reads `user_tokens` with raw `tx.Where(...)` in email verification and reset password; the identity, token and user-role adapters remain (shapes differ) until those types move to the kernel.

## Fix 2026-12-06

ADR-0005 unit C, part 1 (branch `arc-c-oauth-tx`): the `oauth` domain and the `user` -> `oauth` refresh-revoker port move to transactions in the context.

- `internal/oauth`: every repository reaches the database through `r.Conn(ctx)` / `database.Conn(ctx, r.db)` instead of `r.DB().WithContext(ctx)`, so it joins a `database.RunInTx` transaction. `WithTx` is gone from the nine oauth repository interfaces that had it (authorization code, broker session, CIBA, consent challenge, consent grant, device code, authorize request, PAR, refresh token) and from the five cross-domain ports in `deps.go` (`ClientRepository`, `ClientURIRepository`, `TenantRepository`, `UserRepository`, `UserIdentityRepository`).
- The six oauth transactions use `database.RunInTx`: consent approval (`HandleConsent`), `ContinueAuthorize`, the two broker completions (callback and `BrokerResume`), refresh-token rotation, and dynamic client registration. Only the calls that were bound to the transaction before receive the transaction ctx, with one exception: `ContinueAuthorize` used to run `Authorize` on a copy of the service whose six repositories were bound; it now runs `Authorize` with the transaction ctx, so `Authorize`'s other reads and its `oauth_authorize` auth event also join that transaction (the event is only logged on success, which then commits).
- `internal/app/adapters_oauth.go`: the five adapters lose `WithTx` and query through `r.Conn(ctx)`; the client-URI adapter is gone (the base repository satisfies the port). `internal/app/adapters_refresh_revoker.go`: `refreshRevokerAdapter` (pure forwarding plus `WithTx`) is deleted; `logoutNotifyingRefreshRepo` satisfies both `authn.RefreshTokenRevoker` and `user.RefreshTokenRevoker` directly.
- `user.RefreshTokenRevoker` loses `WithTx`. The password change (`service_account.go`) and the account-deletion request (`service_account_deletion.go`) open their transaction with `database.RunInTx` and pass the transaction ctx to `RevokeByUserID`, so the revocation still commits or rolls back with the password update / deletion request. The user repositories in those transactions still use `WithTx(tx)` with `tx := database.Conn(txCtx, s.db)` until the user domain moves.
- Tests: oauth mocks and repository tests drop their `WithTx` cases; `go test ./internal/oauth ./internal/user ./internal/authn`, `tests/arch`, and the integration tests `TestExternalClientRoundTrip`, `TestPAR_RequestURIIsSingleUse`, `TestDPoPNonce_ReplayAtTheTokenEndpoint`, `TestIntegration_PKCE_ChallengeVerifierBinding`, `TestSessionRevocation_AdminSuspendsUser`, `TestAccountDeletion_RequestCancelAndErase` pass.

Counts: `WithTx` methods 210 -> 179; adapter lines in `internal/app/adapters_*.go` 3,237 -> 3,172; ports in a `deps.go` that mention `*gorm.DB` lose the five oauth entries.

Left for later unit C parts: oauth still declares its shadow projections (row 4) and raw SQL (rows 11, 15, 20); `resolveRequestedAudience(s.db, ...)` and the registration's IdP lookup still query foreign tables; iam, tenant, client, idp, mfa, invite, federation, event, webhook and branding are not migrated.

## Fix 2026-12-06

ADR-0005 unit C, part 2 (branch `arc-c-iam-mfa-tx`): the `iam` and `mfa` domains, and the `authn` -> `iam` and `setup` -> `iam` uses, move to transactions in the context.

- `internal/iam`: the nine repositories (`api`, `permission`, `policy`, `policy_version_history`, `role`, `role_permission`, `role_policy`, `service`, `service_policy`) reach the database through `r.Conn(ctx)` / `database.Conn(ctx, r.db)` and lose `WithTx`. The three ports in `deps.go` (`ClientRepository`, `TenantRepository`, `UserRepository`) lose `WithTx` and leave the `TestPortsDoNotMentionGorm` allow-list.
- The 25 iam transactions (api x4, permission x4, policy x4, role x7 including attach/detach policy, service x6) use `database.RunInTx`. Only the calls that were bound to the transaction before receive the transaction ctx; the actor-authority checks (`assertNoPrivilegeEscalation`, `assertPolicyWithinActorAuthority`, `assertAttachedPolicyWithinActorAuthority`) keep the outer ctx as before. `event.Service.Emit` still takes a `*gorm.DB`; it gets `database.Conn(txCtx, s.db)` until the event domain moves.
- `internal/app/adapters_iam.go`: the three adapters lose `WithTx` (the escalation guard's `EffectivePermissions` already reads through `Conn`). `internal/app/adapters_authn_role.go`: `authn.RoleRepository` loses `WithTx`; the adapter keeps only the two calls authn makes (`FindPaginated`, `FindByNameAndTenantID`) and drops nine unused forwarding methods. Registration passes the transaction ctx to `findDefaultRole`.
- `internal/setup`: the five setup transactions that touch iam repositories (`CreateAdmin`, the control-policy registration, and three provisioning steps) use `database.RunInTx`; the iam calls take the transaction ctx, and the user, tenant and client repositories in them keep `WithTx(tx)` with `tx := database.Conn(txCtx, s.db)` until those domains move.
- `internal/mfa`: the six repositories use `Conn`; `WithTx` is gone from the four repository interfaces that had it and from the `mfa.UserRepository` port (and `internal/app/adapters_mfa.go`). mfa opens no transaction of its own, so nothing else changes.
- Tests: `internal/iam/repository_conn_tx_test.go` (`TestRepositoriesJoinRunInTxTransaction`); iam, mfa, setup and authn mocks and repository tests drop their `WithTx` cases.

Counts: `WithTx` methods 179 -> 143; adapter lines in `internal/app/adapters_*.go` 3,172 -> 3,105; the `*gorm.DB` port allow-list loses `authn.RoleRepository`, `iam.ClientRepository`, `iam.TenantRepository`, `iam.UserRepository` and `mfa.UserRepository`.

Left for later unit C parts: tenant (its `UnitOfWork`, `TenantSeeder` and `UserProvisioner` still pass a `*gorm.DB`), client, idp, invite, federation, event, webhook, branding and the user domain's own `WithTx`. `setup` still reaches iam through its repositories rather than the iam services.

## Fix 2026-12-06

ADR-0005 unit C, part 3 (branch `arc-c-client-tx`): the `client` domain, and the `authn` -> `client` and `setup` -> `client` uses, move to transactions in the context.

- `internal/client`: the seven repositories (`client`, `client_api`, `client_identity_provider`, `client_permission`, `client_role`, `client_uri`, `grant_authority`) reach the database through `r.Conn(ctx)` / `database.Conn(ctx, r.db)` and lose `WithTx`. The six ports in `deps.go` (`APIRepository`, `PermissionRepository`, `RoleRepository`, `IdentityProviderRepository`, `TenantRepository`, `UserRepository`) lose `WithTx` and leave the `TestPortsDoNotMentionGorm` allow-list.
- The 16 client transactions (create, update, set status, delete; add/remove API, add/remove API permission; add/update/remove connection; rotate secret; create/update/delete/replace URIs) use `database.RunInTx`. Every repository call that was bound to the transaction before gets the transaction ctx; no call that ran outside it joins it. The helpers that took a `tx` only to bind a repository (`requireActorTenantAccess`, `assertClientGrantWithinActorAuthority`, `actorPermissions`, `assertServiceBindingWithinActorAuthority`, `isBuiltInConnection`, `assertConnectionMutationKeepsClientUsable`, `assertSystemClientKeepsBuiltInDefault`, `resolveInitialIdentityProvider`'s repository argument) now take only the ctx. The raw-SQL helpers (`resolveBrandingID`, `resolveServiceBinding`, `ensureClientIdentityProviderConnection`, the delete cascade) and `event.Service.Emit` still take `tx := database.Conn(txCtx, s.db)`.
- `internal/app/adapters_client.go` is deleted: its six adapters were empty wrappers over `database.BaseRepository`, which satisfies each port, so `services.go` builds the base repositories directly. The read projections themselves (row 3) stay.
- `authn.ClientRepository` loses `WithTx`; the ten authn transactions that read a client (login, register x2, forgot password, reset password, email verification x2, magic link x2, SMS login) pass the transaction ctx to the client lookups instead of binding a copy. `resolvePublicClient` / `resolveClientForContext` now get that ctx too, so their tenant-slug lookup carries it; the tenant repositories do not read the transaction from ctx yet, so nothing changes until the tenant domain moves (then it becomes a read inside the same transaction).
- `internal/setup`: `EnsureControlClient` and `EnsureConsoleClient` (now `database.RunInTx`) pass the transaction ctx to the client and client-URI repositories.
- Tests: `internal/client/repository_conn_tx_test.go` (`TestRepositoriesJoinRunInTxTransaction`); client, authn and setup mocks and repository tests drop their `WithTx` cases.

Counts: `WithTx` methods 143 -> 115; adapter lines in `internal/app/adapters_*.go` 3,105 -> 2,917; the `*gorm.DB` port allow-list loses `authn.ClientRepository` and the six `client.*` ports.

Left for later unit C parts: tenant (its `UnitOfWork`, `TenantSeeder`, `UserProvisioner` and `TenantMembershipJoiner` still pass a `*gorm.DB`), idp, invite, federation, event, webhook, branding and the user domain's own `WithTx`. The client domain still declares its shadow projections of `apis`, `permissions`, `roles`, `identity_providers`, `tenants`, `users` and `brandings` (row 3), and queries `identity_providers` and `brandings` with raw SQL.

## Fix 2026-12-06

ADR-0005 unit C, part 4 (branch `arc-c-event-webhook-branding-federation`): the `event`, `webhook`, `branding` and `federation` domains move to transactions in the context, and `event.Service.Emit` loses its `*gorm.DB`.

- Repositories: `event` (`event_route`, `event_type`, `outbox`, `tenant_event_type`), `webhook` (`endpoint`, `delivery_history`), `branding` (`branding`, `email_template`, `sms_template`) and `federation` (`workload_identity_federation`) reach the database through `r.Conn(ctx)` instead of `r.DB().WithContext(ctx)`, so they join a `database.RunInTx` transaction. The eight repository interfaces that had `WithTx` lose it, with their implementations and the test mocks' copies.
- `event.EventService.Emit(ctx, event)`: the outbox row is written through `Conn(ctx)`, so it joins the transaction ctx carries; callers no longer pass a `*gorm.DB`. The write gate's cache fill (`ShouldEmit`) reads with `database.WithoutTx(ctx)` (new in `internal/platform/database/tx.go`), so a gate read neither joins nor can abort the emitting mutation's transaction; before, those reads used their own repositories outside it, and they still do.
- Emit callers:
  - iam (22 sites) and client (5) already passed the transaction ctx; they drop the `tx` argument, and the `tx := database.Conn(txCtx, s.db)` lines that only fed `Emit` are gone.
  - user (`CreateUser`, `UpdateUser`, `SetStatus`, `DeleteUser`, assign/remove role) and idp (`attachResolvedIdentity`, the two unlink paths): the nine transactions that emit open with `database.RunInTx` instead of `s.db.Transaction`, take `tx := database.Conn(txCtx, s.db)` for their `WithTx` repositories and raw SQL as before, and pass the transaction ctx to `Emit` only. Every other call keeps the outer ctx, so what commits together is unchanged.
  - tenant: `UnitOfWork.Do` hands its callback the transaction ctx (`gormUnitOfWork` now uses `database.RunInTx`; `tx.Tx()` is the same transaction). Only `emitTenantEvent` and `addMember` (whose other calls are bound to that transaction already) receive it.
- `tenant.TenantMemberService.JoinByInvite` and the `authn.TenantMembershipJoiner` port lose their `*gorm.DB`: registration passes its transaction ctx, and the member service joins it through its unit of work (`RunInTx` reuses a ctx's transaction), so the membership, the owner's role grant and the `tenant.member_added` event still commit with the new account. The port leaves the `TestPortsDoNotMentionGorm` allow-list.
- Tests: `TestWithoutTx` (platform/database); `TestEmit_WritesOutboxInCtxTransaction` (event: the outbox insert joins the transaction, the three gate reads do not); `TestGormUnitOfWork_DoPassesTransactionCtx` (tenant); `TestBrandingRepository_JoinsRunInTxTransaction`, `TestDeliveryHistoryRepository_JoinsRunInTxTransaction` and `TestWorkloadIdentityFederationRepository_JoinsRunInTxTransaction` replace the `WithTx` tests.

Counts: `WithTx` methods (the `tests/arch` ratchet) 115 -> 99; `WithTx(` occurrences under `internal/` 398 -> 362 (non-test 286 -> 261); adapter lines in `internal/app/adapters_*.go` 2,917 -> 2,917 (the adapters next to these domains map between real shapes: federation's exchange auditor, audience verifier and token lifetime, the tenant branding reader, event public IDs); the `*gorm.DB` port allow-list loses `authn.TenantMembershipJoiner`.

Left for later unit C parts: tenant's own repositories, `TenantSeeder` and `UserProvisioner` (still pass a `*gorm.DB`), idp, invite, the user domain's own `WithTx`, notifier, secpolicy, authevent and authn's own repositories. `branding.ClientBrandingResolver` and federation's client lookups still query foreign tables with `s.db` (rows 3 and 20).

## Fix 2026-12-06

ADR-0005 unit C, part 5 (branch `arc-c-tenant-invite-tx`): the `tenant` and `invite` domains, and the `setup` -> `tenant` and `authn` -> `invite` uses, move to transactions in the context.

- `internal/tenant`: the three repositories (`tenant`, `tenant_member`, `tenant_setting`) reach the database through `r.Conn(ctx)` and lose `WithTx`. `TenantRepository.DeleteCascade` takes no `*gorm.DB`; it writes through `Conn(ctx)`.
- `tenant.Transaction` loses `Tx() *gorm.DB`. The unit of work's repositories join the transaction through the ctx `UnitOfWork.Do` hands its callback, so `TenantRepository()` / `TenantMemberRepository()` return the repositories unchanged. The four raw-SQL steps that took `tx.Tx()` (revoke a suspended tenant's sessions, deactivate a deleted tenant's users, deactivate a removed member, retarget a renamed tenant's system-client hosts) are `Transaction` methods like `DeleteTenantCascade`: the gorm unit runs them through `database.Conn(txCtx, db)`, the direct (non-transactional) unit skips them as before. Every call in a `Do` callback that went through a bound repository now gets the transaction ctx; the member service's user reads (`s.userRepo`) keep the outer ctx.
- Ports: `tenant.TenantSeeder.SeedTenant(ctx, tenantID)` and `tenant.UserProvisioner.GrantRoleByName` / `RevokeRoleByName(ctx, userID, tenantID, role)` take no `*gorm.DB` and leave the `TestPortsDoNotMentionGorm` allow-list. `internal/app/adapters_tenant_seeder.go` seeds through `database.RunInTx` (joins the create transaction; without one it opens its own), and `internal/app/adapters_tenant.go` grants and revokes the owner's super-admin role through `database.Conn(ctx, db)`. The tenant service's "seeding requires a transactional unit of work" guard is gone: production always passes the gorm unit, and the adapter can no longer half-apply a seed.
- `internal/setup`: `CreateTenant` uses `database.RunInTx` (the tenant insert and `seeder.Run` share it as before); `CreateAdmin` passes the transaction ctx to the tenant and tenant-member repositories instead of binding them. The user repositories there keep `WithTx(tx)` until the user domain moves.
- `internal/invite`: the invite repository uses `Conn` and loses `WithTx`; `ClientRepository` and `RegistrationFlowRepository` lose `WithTx` and leave the allow-list; the unused `RoleRepository` port and its `Role` projection of `roles` are deleted (R4 allow-list loses `roles in internal/invite`). `SendInvite` opens `database.RunInTx`; its repository calls get the transaction ctx and its raw reads use `database.Conn(txCtx, s.db)`. `internal/app/adapters_invite.go` loses both `WithTx` methods and reads through `r.Conn(ctx)` (before, `r.DB()` ignored ctx).
- `authn.InviteRepository` loses `WithTx`; invite registration passes its transaction ctx to `FindByTokenForUpdate` and `MarkAsUsed`. `authnInviteRepoAdapter` drops nine forwarding methods no caller reached, and `mapAuthnInvites` goes with them.
- Reads that now join a transaction they did not before: tenant-repository reads made with a ctx that already carries one (the authn tenant-slug lookups inside login and registration, noted in part 3) run on that transaction's connection. They are reads, so nothing else changes.
- Tests: `TestGormUnitOfWork_DoPassesTransactionCtx` (the unit's repositories join the transaction), `TestTenantMemberRepository_JoinsRunInTxTransaction`, `TestTenantSettingRepository_JoinsRunInTxTransaction`, `TestInviteRepository_JoinsRunInTxTransaction` replace the `WithTx` tests; `TestTenantRepository_DeleteCascade` runs inside `RunInTx`; `TestTenantUserProvisioner_RoleChangesJoinCtxTransaction` (app) covers the owner role grant and revoke inside a transaction.

Counts: `WithTx` methods (the `tests/arch` ratchet) 99 -> 84; `WithTx(` occurrences under `internal/` 363 -> 316 (non-test 262 -> 231); adapter lines in `internal/app/adapters_*.go` 2,917 -> 2,862; the `*gorm.DB` port allow-list loses `authn.InviteRepository`, `invite.ClientRepository`, `invite.RegistrationFlowRepository`, `invite.RoleRepository`, `tenant.TenantSeeder` and `tenant.UserProvisioner`.

Left for later unit C parts: idp (and authn's `IdentityProviderRepository` / `RegistrationFlowRoleRepository`), the user domain's own `WithTx` (setup's user repositories with it), notifier, secpolicy, authevent and authn's own repositories. The tenant unit of work still runs raw SQL on `users`, `user_sessions`, `oauth_refresh_tokens`, `client_uris` and `clients` (rows 11 and 20), and invite still reads `registration_flows`, `clients`, `registration_flow_roles`, `user_roles` and `client_uris` directly.

## Fix 2026-12-06

ADR-0005 unit C, part 6 (branch `arc-c-idp`): the `idp` domain, and the `authn` -> `idp` uses, move to transactions in the context.

- `internal/idp` repositories (`identity_provider`, `identity_provider_allowed_audience`, `identity_provider_email_domain`, `registration_flow`, `registration_flow_role`) reach the database through `r.Conn(ctx)` / `database.Conn(ctx, r.db)` and lose `WithTx`.
- `internal/idp/deps.go`: the eight consumer ports (`TenantRepository`, `UserRepository`, `UserIdentityRepository`, `ClientRepository`, `UserRoleRepository`, `RoleRepository`, `RegistrationFlowInviteCounter`, `RolePermissionNameReader`) lose `WithTx` and leave the `TestPortsDoNotMentionGorm` allow-list. `CountPendingByRegistrationFlowID` and `FindPermissionNamesByRoleID` take a `ctx` so they can join the caller's transaction.
- idp services: the 14 `s.db.Transaction` blocks in `service_provider.go`, `service_registration_flow.go`, `service_federated_principal.go`, `service_federation_broker.go`, `service_federation_exchange.go` and `service_saml.go` open `database.RunInTx` and pass its ctx to every call inside, so each repository they bound with `WithTx` before joins the same transaction. The helpers that took `tx *gorm.DB` (`provisionUser`, `refreshMetadata`, `loadActorForTenant`, `tenantOf`, `assertRolesGrantable`, `resolveGrantableRoles`, `syncRoles`) take the ctx instead; their raw writes and reads (the JIT default-role insert, the metadata refresh, the tenant read, the `client_identity_providers` soft delete) use `database.Conn(ctx, s.db)`. `attachResolvedIdentity` and both unlink paths drop the `tx := database.Conn(...)` shim from part 4 and pass the transaction ctx to the repository.
- `internal/app/adapters_idp.go`: the eight `WithTx` methods go; every query uses `r.Conn(ctx)` (before, `r.DB()` ignored ctx, so these queries now also stop when the request is cancelled). The invite counter and the permission reader use `database.Conn(ctx, db)`.
- `authn.IdentityProviderRepository` was injected into the login, magic-link, SMS-login and registration services but never called. The port, `authn.IdentityProviderRepositoryGetFilter`, `internal/app/adapters_authn_idp.go` (106 lines of forwarding) and `adapters_authn_idp_models.go` (`toAuthnIDPFromIdp`, `mapAuthnIDPs`, `toAuthnTenantFromIdp`) are deleted, with the constructor parameters and the test mock. The `authn.IdentityProvider` type stays: `authn.Client` carries it.
- `authn.RegistrationFlowRoleRepository` loses `WithTx`; registration passes its transaction ctx to `registrationFlowByName`, `validateInviteRegistrationFlow` and `assignRegistrationFlowRoles`. Its adapter drops the unused `idp.RegistrationFlowRoleRepository` field, and the grant-cap queries use `database.Conn(ctx, db)`.
- Reads that now join a transaction they did not before: in `provisionUser`, `idpRepo.FindSystemByTenantID`; in `resolveFederatedPrincipal`, the system-IdP lookup. Both are reads. `secpolicy.LoadRegistrationPolicy` also gets the transaction ctx, but the secpolicy repository does not use `Conn` yet, so it still reads outside it.
- Tests: `TestIdpAdapters_JoinTheTransactionInCtx` (15 sub-tests, one per changed adapter query), `TestIdpNarrowReaders_JoinTheTransactionInCtx`, `TestAuthnRegistrationFlowRoleAdapter_GrantableRolesJoinTheTransaction` (app); `TestFederationService_RefreshMetadata` runs inside `RunInTx`. The five `Test*Repository_WithTx` tests in idp are deleted with the method.

Counts: `WithTx` methods (the `tests/arch` ratchet) 84 -> 54; `WithTx(` occurrences under `internal/` 315 -> 201 (non-test 230 -> 141); adapter lines in `internal/app/adapters_*.go` 2,862 -> 2,678; the `*gorm.DB` port allow-list loses `authn.IdentityProviderRepository`, `authn.RegistrationFlowRoleRepository` and eight `idp` ports.

Left for later unit C parts: the user domain's own `WithTx` (setup's user repositories with it), notifier, secpolicy, authevent and authn's own repositories (`account_link_request`, `user_session`, `user_lockout`, the SMS OTP and the session revoke in password reset). Rows 2 and 10 stay open: idp still declares its eight projections and `adapters_idp.go` still holds its shadow repositories; they need kernel types or the owning services.

## Fix 2026-12-06

ADR-0005 unit C, part 7 (branch `arc-c-notifier-secpolicy-authn`): the `notifier`, `secpolicy` and `authevent` repositories, and authn's own `account_link_request`, `user_session` and `user_lockout` repositories, lose `WithTx`.

- `internal/notifier` (`user_otp`, `email_config`, `sms_config`), `internal/secpolicy` (`setting`, `settings_audit`, `ip_restriction_rule`), `internal/authevent` (`event`), `internal/authn` (`account_link_request`, `user_session`): every query uses `r.Conn(ctx)`, so it joins the transaction in ctx. `authevent`'s two retention deletes open their `Transaction` on `r.Conn(ctx)`; the workers that call them carry no transaction, so nothing changes.
- `authn.userLockoutRepository` loses its `WithTx` (it was not on the port and had no caller) and keeps `r.db` on purpose: a failed attempt must be counted even when the caller's transaction rolls back. A comment on the struct says so.
- `secpolicy.updateConfig` opens `database.RunInTx` instead of `s.db.Transaction` and passes its ctx to the row lock, the read, the save, the version bump and the `security_settings_audit` insert. The audit row was already inside the transaction.
- `authn` SMS login: `VerifyOTP` passes the transaction ctx to `FindValid` and `MarkUsed` instead of binding the OTP repository with `WithTx`. The wrong-code `RecordFailure` still runs after the transaction with the outer ctx (DAT-005).
- `authn` password reset: the session revoke passes the transaction ctx instead of `sessionRepo.WithTx(tx)`.
- `internal/app/adapters_user_sessions.go`: `user.SessionRevoker` still has `WithTx` (the user domain is the next part). The adapter now builds a session repository on that transaction with `authn.NewUserSessionRepository(tx)`; `Conn` keeps a bound transaction, so the revoke still runs on it.
- Callers checked for a new join: no session, lockout, link-request or OTP-failure write is reached with a transaction ctx today. Reads that may now join one: `secpolicy.Load*Policy` from idp's registration-flow transactions, which part 6 already listed.
- Tests: `TestUserSessionRepository_JoinsTheTransactionInCtx` (8 sub-tests), `TestAccountLinkRequestRepository_JoinsTheTransactionInCtx` (8), `TestUserOTPRepository_JoinsTheTransactionInCtx` (5), `TestAuthEventRepository_JoinsTheTransactionInCtx`, one `FindByTenantID joins the transaction in ctx` sub-test per secpolicy repository, the error paths of `FindActiveByUUID`, `DeleteExpired`, `FindByToken`, `BindToBrowser` and `FindValidByUserAndChannel`, and `TestSessionRevokerAdapter_WithTxRevokesOnTheTransaction`. `TestVerifyOTP_WrongCodeAttemptSurvivesRollback` now asserts that the failure is written after the rollback. The four `WithTx returns tx-bound repository` tests and the 12 `WithTx` methods on test mocks are deleted.

Counts: `WithTx` methods (the `tests/arch` ratchet) 54 -> 35; `WithTx(` occurrences under `internal/` 201 -> 150 (non-test 141 -> 108); adapter lines in `internal/app/adapters_*.go` 2,678 -> 2,677.

Left for later unit C parts: the user domain's own `WithTx` (with setup's user repositories, `user.SessionRevoker` and the five `user` ports still on the `*gorm.DB` allow-list) and `BaseRepository.WithTx`. The notifier email and SMS config updates write one row and then audit it with no transaction; moving the audit into one would change what a failed audit write does, so they stay as they are.

## Fix 2026-12-06

ADR-0005 unit C, part 8 (branch `arc-c-user-tx`): the `user` domain, and setup's use of the user repositories, move to transactions in the context. No `WithTx` method is left under `internal/`.

- `internal/user`: the eleven repositories (`user`, `user_identity`, `user_role`, `user_token`, `user_consent`, `user_trusted_device`, `user_password_history`, `profile`, `profile_picture`, `setting`, `data_erasure_request`) lose `WithTx`. They already reached the database through `Conn(ctx)`, so no query changes.
- `internal/user/deps.go`: `TenantRepository`, `RoleRepository`, `ClientRepository`, `IdentityProviderRepository` and `UserMFABackupCodeRepository` lose `WithTx` and leave the `TestPortsDoNotMentionGorm` allow-list, which is now empty. `SessionRevoker` loses `WithTx`; both revokes join the transaction ctx carries.
- user services: the thirteen `s.db.Transaction` blocks (`VerifyBackupCode`, `CancelAccountDeletion`, `CancelAccountDeletionByAdmin`, `CreateOrUpdateProfile`, `CreateOrUpdateSpecificProfile`, profile `DeleteByUUID`, `SetDefault`, `SetProfilePicture`, `ClearProfilePicture`, `CreateOrUpdateUserSetting`, `setUserPassword`, `EnsureUserInTenant`, `GrantRoleByName`) open `database.RunInTx`, and every `RunInTx` block passes its ctx to each repository it bound with `WithTx` before. Calls that used the outer ctx before keep it. `cancelPendingDeletion` takes the ctx instead of a `*gorm.DB`. `findDefaultRole`, `assertCanManageUser` and `assertCanGrantRoles` get the transaction ctx where they were handed a bound repository. Callers checked: none of these services is reached with a transaction ctx today (tenant's `EnsureUserInTenant` call runs outside its unit of work; tenant grants owner roles through its own adapter), so `RunInTx` opens a new transaction exactly as `s.db.Transaction` did.
- `internal/setup`: `CreateAdmin` and `EnsureRole` pass the transaction ctx to the user, user-role and user-identity repositories instead of binding them.
- `internal/app`: `sessionRevokerAdapter` is deleted; `user.SessionRevoker` takes authn's session repository directly. `adapters_user.go` loses five `WithTx` methods, and its queries use `r.Conn(ctx)` instead of `r.DB()`, so they join the transaction in ctx and stop when the request is cancelled. They are reads, except `CreateBulk` and `MarkUsed`, which no caller reaches with a transaction ctx.
- `internal/platform/database`: `BaseRepository.WithTx` is deleted.
- Tests: `TestUserAdapters_JoinTheTransactionInCtx` (11 sub-tests, app), `TestProfileService_PictureWritesJoinOneTransaction` and `TestProfileService_SetDefaultJoinsOneTransaction` (user, commit and rollback paths), `TestEnsureRole_AssignToUser` (setup, 7 sub-tests). The seven `Test*Repository_WithTx` tests, `TestSessionRevokerAdapter_WithTxRevokesOnTheTransaction` and every `WithTx` method on a test mock are deleted.

Counts: `WithTx` methods (the `tests/arch` ratchet) 35 -> 0; `WithTx(` occurrences under `internal/` 151 -> 0 (non-test 108 -> 0); adapter lines in `internal/app/adapters_*.go` 2,677 -> 2,636; the `*gorm.DB` port allow-list loses its last five entries.

Left for unit C: a few adapters still forward one call without changing shapes (`adapters_tenant.go` `EnsureUserInTenant`, `adapters_refresh_revoker.go`, parts of `adapters_authn_tokens.go` and `adapters_oauth_broker.go`); and audit rows that could join their transaction. Rows 1 (other tables)-18 and 20-21 stay open: the user domain still declares its `tenants`, `roles`, `clients`, `identity_providers` and `user_mfa_backup_codes` projections, and `adapters_user.go` still holds shadow repositories over them.

## Fix 2026-12-06

ADR-0005 unit C, part 9 (branch `arc-c-forwarding-adapters`): the adapters that forwarded calls unchanged go; the ports they served are split per use, so the owning service satisfies each one directly (ADR-0005 decision 5).

- `user.SessionService` keeps only `RevokeSession` and `RevokeAllSessions`, the two calls the account service makes; `authn.SessionService` satisfies it and is wired straight in. The account handler's `ListSessions` moves to a new `user.SessionLister`, served by `userSessionLister` in `internal/app/adapters_user_sessions.go` (it copies `authn.SessionDataResult` into `user.SessionDataResult`, a real shape change). `CreateSession`, `EnforceConcurrentLimit` and `ValidateAndTouch` had no caller in `user` and leave the port, the adapter and the test mock. `server.Application.UserSessionService` and `app.App.UserSessionService` are typed `user.SessionLister`.
- `tenant.UserProvisioner` keeps only `EnsureUserInTenant`; `user.UserService` satisfies it and is wired straight in. The owner's super-admin grant and revoke move to a new `tenant.OwnerRoleGranter`, a `TenantMemberServiceDeps.OwnerRoles` field served by `tenantOwnerRoles` (`internal/app/adapters_tenant.go`, the same `user_roles` SQL, joining the membership transaction through `database.Conn`). The member service guards the grant and revoke on `OwnerRoles` instead of `Provisioner`; production sets both, so nothing changes.
- `oauth.BrokerProviderResolver` keeps only `ResolveBrokerProvider`. `BrokerSAMLRequestURL` moves to a new `oauth.BrokerSAMLRequester`, a `BrokerDeps.SAML` field that `idp.FederationService` satisfies directly. Like every other `BrokerDeps` field, a nil `SAML` fails its step closed ("failed to start the SAML sign-in"); production always sets it.
- Kept on purpose: `logoutNotifyingRefreshRepo` (it adds the back-channel logout, OAU-021), `identityLinkStoreAdapter.Consume` (it supplies the time), `accountLinkVerifierAdapter` (it holds the confirmed-and-unexpired rule), and the single forwarding methods inside `authnUserTokenRepoAdapter`, `authnInviteRepoAdapter`, `iamUserRepo` and `userSessionBackedTokenRepo`: each sits in an adapter that maps a copied model or adds a revoke reason, and goes when those projections do (rows 2 and 10, DAT-019).
- Tests: `TestUserSessionLister_ListSessions` (app, mapping and error), `TestTenantOwnerRoles_RoleChangesJoinCtxTransaction` (renamed), `TestOAuthAuthorizeService_StartBroker/a_SAML_connection_without_a_SAML_requester_fails_closed`; the tenant member tests set `OwnerRoles` beside `Provisioner`.

Counts: `WithTx` methods 0 -> 0; `WithTx(` occurrences under `internal/` 0 -> 0; adapter lines in `internal/app/adapters_*.go` 2,636 -> 2,583 (the `tests/arch` ratchet is lowered to match).

Unit C's exit criteria are met: no `WithTx` is left, and every remaining adapter maps between different shapes or adds behaviour. ARC-014 rows 1-5 (workers that take a `*gorm.DB`) and the audit rows listed in ARC-002 stay open. Rows 1 (other tables)-18 and 20-21 stay open: the domains still declare projections of foreign tables, and `internal/app` still holds shadow repositories over them.

## Fix 2026-12-06

ADR-0005 unit C, part 10 (branch `arc-c-tail`): the API-audience rule moves to the client domain, which owns `client_apis`; oauth no longer declares or queries `apis` or `client_apis`.

- `internal/client`: `ClientAPIRepository` gains `CountAudience` (the same join and filters `oauth.VerifyClientAudience` ran, scoped with `database.TenantScopeOn("apis", …)`), `FindAPIByIdentifier` (the consent screen's API name lookup, `database.TenantScope`) and `CountServiceAPIs` (token exchange's "aud is an API of my service" check). `ClientService` gains `IsClientAudience`, `APIDisplayName` and `IsServiceAPI` over them.
- `internal/oauth`: the `API` and `ClientAPI` projections are deleted. `deps.go` declares three narrow ports: `ClientAudienceChecker` (1 call), `ConsentAudiences` (+ `APIDisplayName`, authorize service only) and `ExchangeAudiences` (+ `IsServiceAPI`, token-exchange service only); `client.ClientService` satisfies all three and is wired straight in. `resolveRequestedAudience`, `VerifyClientAudience` and `ResolveClientAudience` take `ctx` and the checker instead of a `*gorm.DB`; a nil checker fails closed exactly as a nil db did (`invalid_target`), a lookup error is still "could not be verified" and a missing link is still "not an API this client may request a token for". The consent screen's API name and `subjectTokenAddressedTo` read through the port. The six token-path services (authorize, token, PAR, device, CIBA, token exchange) take the checker as a constructor argument after the client repository.
- `oauth.AudienceRule` carries the rule as a value: `federation.ClientAudienceVerifier` takes it as is, and `idp.TokenAudienceResolver` embeds it for `ResolveAudience`. `internal/app`'s `federationAudienceVerifier` is deleted and `idpTokenAudienceResolver` loses its forwarding `ResolveAudience`. Both ports gain `ctx` (the federation write paths and the federation token builder already had one).
- `internal/app/services.go`: the client service is built before the federation and identity-provider services, so all three consumers get it; nothing else in its construction changes.
- Behaviour: the SQL is the same query in the owner (only the order of the `WHERE` terms moves with the tenant scope). The reads now take the request ctx, so a request that is cancelled stops them, and the audience check in `ContinueAuthorize` and in the workload-identity federation update, which run inside a transaction, now reads on that transaction. It writes nothing, so what commits is unchanged.
- Tests: `TestClientService_IsClientAudience`, `TestClientService_APIDisplayName`, `TestClientService_IsServiceAPI`, `TestClientAPIRepository_CountAudience`, `TestClientAPIRepository_FindAPIByIdentifier`, `TestClientAPIRepository_CountServiceAPIs` (client); `TestResolveRequestedAudience`, `TestResolveClientAudience`, `TestVerifyClientAudience`, `TestAudienceRule`, `TestSubjectTokenAddressedTo_ServiceAPI` (oauth, against a fake checker). The oauth service tests that script a whole query sequence on sqlmock run the same queries through a test-only `sqlAudiences` double, so their order assertions stay.

Counts: adapter lines in `internal/app/adapters_*.go` 2,583 -> 2,568 (ratchet lowered); `TestOneStructPerTable` allow-list 3 entries shorter (`apis in internal/oauth`, `client_apis in internal/oauth`, `client_apis in internal/client`); raw-table allow-list 1 shorter (`apis in internal/oauth`); oauth `TableName()` projections 9 -> 7; `WithTx` 0 -> 0.

Left for the C tail: the other shadow projections (rows 1-3, 4's seven remaining tables, 5-9) and shadow repositories in `internal/app` (row 10), the machine-client permission SQL (row 11), the raw SQL of rows 12-18 and 20 (including oauth's `permissions` read and `PermissionNamesForAudience`), and the ARC-002 audit rows; ARC-010, ARC-011 and ARC-014 rows are not touched by this part.

## Fix 2026-12-06

ADR-0005 unit C, part 11 (branch `arc-c-actor-lookups`): client and iam stop reading `users` and `user_identities` to find the acting user. The user domain, which owns both tables, answers instead.

- `internal/shared`: `ActorRef` (`UserID`, `TenantIDs`) is the acting user as the tenant-isolation rule needs it. Two domains consume it (client, iam).
- `internal/user`: `ActorService` (`service_user_actor.go`) has `FindActor` (`UserRepository.FindByUUID` with the `UserIdentities` preload; nil, nil for no live user) and `EffectivePermissions` (the user repository's query, ARC-005).
- `internal/client`: the `User` and `UserIdentity` projections and the `UserRepository` port are deleted. So is `TenantRepository`, a port the service stored but never called; the `Tenant` projection stays because `Client` and `IdentityProvider` preload it (row 21). `ClientServiceDeps.UserRepo` and `.TenantRepo` become one `Actors ActorReader` (one call: `FindActor`). The 13 actor lookups call `s.actors.FindActor`, and `ValidateTenantAccess` / `validateActorTenant` take `*shared.ActorRef`.
- `internal/iam`: the `User` projection is deleted. `UserRepository` becomes `ActorReader` (`FindActor`, `EffectivePermissions`), and the `UserRepo` fields of the role, policy and service deps become `Actors`. The 6 actor lookups call `FindActor`. `ValidateTenantAccess` / `validateActorTenant` take `*shared.ActorRef`. `iam.UserIdentity` stays: `token_invalidator.go` reads it.
- `internal/app`: `iamUserRepo` (`adapters_iam.go`) and the client `users`/`tenants` base repositories are deleted. `user.NewActorService(r.userRepo)` is wired straight into the client service and the three iam services.
- Behaviour: the same `users` row is read (soft-deleted rows are still excluded), and so are the same identities. The rule still looks only at each identity's `tenant_id`. The `.Tenant` preload behind each identity is gone. Nothing read it, so each actor lookup makes one query fewer. Missing user, lookup error and wrong tenant give the same errors as before. Every lookup still takes the transaction ctx it took before. No route changes (`route_authz.golden` is identical).
- Tests: `TestActorService_FindActor` (4 sub-tests) and `TestActorService_EffectivePermissions` (user). client and iam tests use `mockActorReader` returning `shared.ActorRef` in place of `mockUserRepo` returning the projection. The client and iam `User` table-name tests and `TestIAMUserRepo_EffectivePermissionsIsTheUserRepositorys` are deleted with what they tested. The deleted projections leave `projectionModels()` in `internal/platform/runner/migcheck_projection_test.go`.

Counts: adapter lines in `internal/app/adapters_*.go` 2,568 -> 2,547 (ratchet lowered); `TestOneStructPerTable` allow-list 3 entries shorter (`users in internal/client`, `user_identities in internal/client`, `users in internal/iam`); `users` mapped by 5 packages -> 3, `user_identities` by 6 -> 5; `NewBaseRepository` over a foreign table in `internal/app` 3 fewer; `WithTx` 0 -> 0.

Left for the C tail: idp's actor lookups (provider and registration-flow services) still go through `idp.User` (they can use `user.ActorService` next; the projection itself stays for JIT); the other shadow projections (rows 1-9) and repositories (row 10); rows 11-18 and 20; the ARC-002 audit rows. `ValidateTenantAccess` still has one adapter in each of client, iam, idp and user (ARC-005 R18 row, unit D).

## Fix 2026-12-06

ADR-0005 unit C, part 12 (branch `arc-c-idp-actor`): idp's provider and registration-flow services stop reading the acting user through the `idp.User` projection. The user domain answers, as it already does for client and iam (part 11).

- `internal/idp/deps.go`: new `ActorReader` port (one call, `FindActor`), served by `user.ActorService`. `ValidateTenantAccess` takes `*shared.ActorRef` instead of `*User`, so client, iam and idp now share one actor shape (folding the copies is ARC-005 row 1, unit D).
- `internal/idp/service_provider.go`: `IdentityProviderServiceDeps.UserRepo` becomes `Actors ActorReader`. The four actor lookups (`Create`, `Update`, `SetStatusByUUID`, `DeleteByUUID`) call `s.actors.FindActor`.
- `internal/idp/service_registration_flow.go`: `RegistrationFlowServiceDeps.UserRepo` becomes `Actors`. `loadActorForTenant` calls `FindActor` and returns `*shared.ActorRef`; `assertRolesGrantable`, `resolveGrantableRoles` and `syncRoles` take it (they read only `UserID`).
- `internal/app/services.go`: the `actors` service built for client and iam (`user.NewActorService(r.userRepo)`) is wired into both idp services; `idpUserRepo` now serves only the federation service.
- Behaviour: the same `users` row is read (soft-deleted rows are still excluded), and so are the same identities. The rule still looks only at each identity's `tenant_id`; the `.Tenant` preload behind each identity is gone (nothing read it), so each actor lookup makes one query fewer. Missing user, lookup error and wrong tenant give the same errors as before. Every lookup still takes the ctx it took before, so the ones inside `database.RunInTx` still read on that transaction. No route changes (`route_authz.golden` is identical).
- Tests: idp's provider and registration-flow tests use `mockActorReader` returning `shared.ActorRef` instead of `mockUserRepo` returning the projection; `TestValidateTenantAccess` takes `shared.ActorRef`; "actor is looked up by the acting user uuid" replaces the preload assertion. `TestActorService_FindActor` (user) already covers the service.

Counts: adapter lines in `internal/app/adapters_*.go` 2,547 -> 2,547 (no adapter was involved); `TestOneStructPerTable` allow-list unchanged (`idp.User` stays for JIT provisioning, linking and the SAML/OIDC callbacks); idp services that depend on `idp.UserRepository` 3 -> 1 (federation only); `WithTx` 0 -> 0.

Left for the C tail:
- idp's provider service still reads `tenants` through `idpTenantRepo` (one `FindByUUID` in `Create`); replacing it needs a tenant-owned narrow reader.
- idp (SAML redirect and post-logout checks) and invite (callback URL) import `internal/client` only for `MatchClientRedirectURI` and read `client_uris` themselves. Routing them through the client service needs a kernel URI reference and one decision first: invite's query has no `deleted_at` filter, so a soft-deleted redirect URI still validates an invite callback URL, while idp's projection excludes deleted rows. Unifying them changes invite's behaviour, so it is not done here.
- The other shadow projections (rows 1-9) and repositories (row 10); rows 11-18 and 20; the ARC-002 audit rows; ARC-010/011/014 rows are not touched by this part.

## Fix 2026-12-06

ADR-0005 unit C, part 13 (branch `arc-c-client-sql`): the machine-client permission SQL leaves the composition root for the client domain, which owns `client_permissions` and `client_roles` (row 11).

- `internal/client`: `ClientPermissionRepository.FindGrantedPermissionNames` (direct grants: `client_permissions` -> `permissions`, scoped to the client's APIs through `client_apis`) and `ClientRoleRepository.FindInheritedPermissionNames` (`client_roles` -> `roles` -> `role_permissions` -> `permissions`) hold the two queries `clientPermissionResolver` ran, with the same joins, the same `deleted_at`/`status` filters on permissions, roles and APIs, and the same optional `apis.identifier` join. Both start from `Model(&ClientPermission{})` / `Model(&ClientRole{})` instead of `Table("…")`. Neither model has a `DeletedAt`, so GORM adds no scope and the SQL is the same. `ClientService.ResolvePermissions` trims the audience once, runs both queries and appends inherited names not already granted directly, as the adapter did.
- `internal/app`: `adapters_oauth_client_perms.go` and its test are deleted. `client.ClientService` satisfies `oauth.ClientPermissionResolver` (client_credentials) and `federation.ClientPermissionResolver` (workload identity exchange) and is wired straight into both (`services.go`). The client service was already built before both consumers, so the build order does not change.
- Behaviour: the same two queries run in the same order, and the merge and error handling are the same (a failed read is still returned, and both callers turn it into `server_error`). The queries now use `Conn(ctx)` instead of `db.WithContext(ctx)`, so they would join a transaction carried in ctx. Neither caller runs inside one (`exchangeClientCredentials` and the workload exchange open no `RunInTx`), so nothing changes today. No route changes (`route_authz.golden` is identical).
- Tests: `TestClientService_ResolvePermissions` (merge order and de-duplication, trimmed audience, a failed direct read and a failed inherited read), `TestClientPermissionRepository_FindGrantedPermissionNames` and `TestClientRoleRepository_FindInheritedPermissionNames` (the deleted/inactive filters and the audience join, with and without an audience, and query errors). They replace `TestClientPermissionResolver_FiltersDeletedAndInactiveRolesAndPermissions` (app).

Counts: adapter lines in `internal/app/adapters_*.go` 2,547 -> 2,449 (ratchet lowered); raw-table allow-list 2 entries shorter (`client_permissions in internal/app`, `client_roles in internal/app`); `TestOneStructPerTable` allow-list unchanged; `WithTx` 0 -> 0.

Not done, and why:
- Row 20's `adapters_oauth_dpop.go` (the DPoP requirement read on `clients`) stays. Its query looks a client up by its public identifier before the tenant is known. Moved into `client/repository_client.go`, it becomes a new `TestTenantOwnedRepositoriesUseTenantScope` violation, and that allow-list may not grow. The other route, `ClientRepository.FindByIdentifier`, adds three preload queries to every token request. The lead should choose one: an exemption with the `byPublicID` reason, or the extra queries.
- Left for the C tail: the other shadow projections (rows 1-9) and repositories (row 10), rows 12-18 and 20, the ARC-002 audit rows, idp's `tenants` read in `Create`, and the `client_uris` decision noted in part 12.

## Fix 2026-12-06

ADR-0005 unit C, part 14 (branch `arc-c-dashboard-counts`): the dashboard summary stops running SQL on six other domains' tables (row 17). Each owning service counts its own rows.

- `internal/dashboard`: `service_dashboard.go` no longer holds a `*gorm.DB`. `deps.go` declares two ports: `StatusCounter` (`CountByStatus(ctx, tenantID, status)`; `""` counts every live row) and `AuthEventCounter` (`CountByEventTypeSince`). `NewService(ServiceDeps)` takes the users, services, clients, identity-providers and roles counters and the auth-event counter. The rules that stay in the dashboard are the same: users are counted in total and per status (active, inactive, suspended, pending); the four resources are counted in total and active, and inactive is total minus active; logins are counted for the last 24 hours.
- Owners: `user.UserService`, `iam.ServiceService`, `iam.RoleService`, `client.ClientService` and `idp.IdentityProviderService` gain `CountByStatus`. Each calls a new repository method of the same name. `authevent.AuthEventService` (and its no-op) gains `CountByEventTypeSince`, over `AuthEventRepository.CountByEventTypeSince`.
- `internal/platform/database/count_by_status.go`: `CountByStatus(query, column, status)` adds the optional status filter and counts. All five repository methods use it.
- `internal/app/app.go`: `dashboard.NewService` takes the five services and the auth-event service instead of `db`.
- Behaviour: the same counts come back from the same rows. Each query has the same predicates as before:
  - users: the `user_identities` join, `user_identities.tenant_id`, `COUNT(DISTINCT users.user_id)` and `users.deleted_at IS NULL`;
  - the four resources: `tenant_id`, `deleted_at IS NULL` and `status`;
  - auth events: `tenant_id`, `event_type` and `created_at >= now-24h`.
  The `deleted_at IS NULL` filters now come from GORM's soft-delete scope (every one of these models has `gorm.DeletedAt`). The predicates come out in a different order, which does not change the result. The queries now carry the request ctx, where before they ran on the bare pool handle, so a cancelled request stops counting. The dashboard runs no transaction, so they still run on the pool. The number and order of queries are the same: 5 + 4×2 + 2. No route changes (`route_authz.golden` is identical).
- Tests:
  - `TestService_GetSummary_CountsThroughTheOwningServices` and `TestService_GetSummary_ReturnsTheFirstCountError` (8 sub-tests) in `internal/dashboard`;
  - `Test{User,Service,Role,Client,IdentityProvider}Repository_CountByStatus`, which pin the SQL with and without a status, plus a query error;
  - `TestAuthEventRepository_CountByEventTypeSince`;
  - one delegation test per owning service;
  - `TestAuthEventService_CountByEventTypeSince_AsksTheRepository`;
  - `TestCountByStatus` (database).

Counts: raw-table allow-list 2 entries shorter (`auth_events in internal/dashboard`, `users in internal/dashboard`). The four resource tables went through `Table(table)` with a variable, which the rule could not see; they are gone too. Adapter lines in `internal/app/adapters_*.go` 2,449 -> 2,449 (no adapter was involved). `TestOneStructPerTable` allow-list unchanged. `WithTx` 0 -> 0. Also removed: the stale R25 entry `internal/app/adapters_oauth_client_perms.go: clientPermissionResolver.ResolvePermissions` in `tests/arch/allowlist_arc016_test.go`. Part 13 deleted that file, so `go test ./tests/arch` failed on `main`.

Left for the C tail: the other shadow projections (rows 1-9) and repositories (row 10); rows 12-16, 18 and 20; the ARC-002 audit rows; idp's `tenants` read in `Create`; the `client_uris` decision noted in part 12.

## Fix 2026-12-06

ADR-0005 unit C, part 15 (branch `arc-c-oauth-raw-sql`): oauth stops running SQL on three tables it does not own (row 15). Each owner answers through its service.

- `user_sessions` (authn):
  - `internal/authn/service_session_record.go`: new `SessionRecordService` with `ResolveSessionAuthContext` and `EndSessions`. Unlike `SessionService` it has no side effects: ending a row revokes no refresh token, so oauth keeps its own per-session or per-user refresh revocation as before. `shared.SessionAuthContext` (`internal/shared/session_auth_context.go`) is the read type; `oauth.SessionAuthContext` is an alias of it.
  - `ResolveSessionAuthContext` reads the row through the base `FindByUUID` (now listed on `UserSessionRepository`) and treats a revoked row as no session. That is the old `user_session_uuid = ? AND revoked_at IS NULL` read. The session uuid is globally unique, so the read needs no tenant, and no new unscoped repository method is added (the MTN-005 R3 allow-list does not grow).
  - `EndSessions` with one session runs `FindActiveByUUID` then `RevokeByUUID`, the same pair `SessionService.RevokeSession` uses; with no usable sid it runs `RevokeAllByUserID`. The predicates are the old ones (`user_id`, `revoked_at IS NULL`, optional `user_session_uuid`), as are the reason (`logout`) and the logged-not-returned failure.
  - `internal/oauth/repository_user_session_auth.go` is deleted; `SessionAuthContextResolver` and the new `SessionEnder` port live in `deps.go`. The token service's resolver, the authorize service's `sessionAuthTime` (prompt=login, max_age) and the session service's `terminateSessions` (RP-initiated and back-channel logout) use the authn service.
- `registration_flows` (idp): `idp.RegistrationFlowService.SignupFlowID` (repository `FindByNameAndClientTenant`: name, client, tenant scope and the soft-delete scope) applies the "active and not a system flow" rule; oauth's `/authorize` signup pre-check calls it behind `oauth.SignupFlowFinder` and keeps its one undifferentiated `unknown registration flow` error.
- `permissions` (iam's table, the client grant limit is the client domain's): `oauth.PermissionNamesForAudience` is deleted. Its query moves unchanged to `client.ClientPermissionRepository.FindUserPermissionNamesForAudience`, next to part 13's `FindGrantedPermissionNames`; the three `tenant_id` predicates now come from `database.TenantScopeOn` and GORM adds `"permissions"."deleted_at" IS NULL` (the query already had `permissions.deleted_at IS NULL`). `client.ClientService.UserPermissionNamesForAudience` keeps the trim, zero-argument guard, dedupe and sort. The token, device and CIBA services take `oauth.TokenAudiences` (the audience rule plus this call), which `client.ClientService` already passed in satisfies; `issueSessionlessUserTokens` takes it instead of `*gorm.DB`. The federation token builder's port method becomes `UserPermissionNamesForAudience`, so `idpTokenAudienceResolver` embeds `oauth.UserAudiencePermissions` (the client service) instead of holding `db`.
- `internal/app/services.go`: one `authn.NewSessionRecordService(r.userSessionRepo)` serves the three oauth consumers; the registration-flow service is passed to the authorize service. `oauth.NewOAuthSessionService` takes an `OAuthSessionServiceDeps` struct (it would otherwise pass six arguments); `NewOAuthAuthorizeService` gains two positional arguments (its constructor is already an ARC-012 row).
- Behaviour: the same rows answer every question, with the same predicates and error handling. Differences, all outside the result: the session read selects the whole row instead of three columns and filters `revoked_at` in Go; a single-session logout reads the live row before revoking it (as authn's own logout does), so a concurrent revoke between the two statements is overwritten where the single UPDATE would have skipped it; the registration-flow read now carries the request ctx (it had none), and both reads use `Conn(ctx)`, so the session read that `Authorize` makes inside `ContinueAuthorize`'s transaction now runs on that transaction instead of the pool (nothing in that transaction writes `user_sessions`). No route changes (`route_authz.golden` is identical).
- Tests: `TestSessionRecordService_ResolveSessionAuthContext`, `TestSessionRecordService_EndSessions` (authn); `TestRegistrationFlowService_SignupFlowID` (idp); `TestClientService_UserPermissionNamesForAudience`, `TestClientPermissionRepository_FindUserPermissionNamesForAudience` (pins the SQL, the client-grant subqueries and the tenant scope); `TestAuthorizeService_SessionAuthTime`, `TestAuthorizeService_ValidateRegistrationFlow`, `TestTokenService_PermissionNamesForAudience`, `TestOAuthSessionService_TerminateSessions` (oauth). The oauth tests that pinned the moved SQL with sqlmock now use fakes; the integration test is `TestFindUserPermissionNamesForAudience_FollowsTheAPISwitch` (was `TestPermissionNamesForAudience_FollowsTheAPISwitch`).

Counts: raw-table allow-list 3 entries shorter (`permissions in internal/oauth`, `registration_flows in internal/oauth`, `user_sessions in internal/oauth`); adapter lines in `internal/app/adapters_*.go` 2,449 -> 2,446 (ratchet lowered); `TestOneStructPerTable` and MTN-005 R3 allow-lists unchanged; `WithTx` 0 -> 0.

Left for the C tail: the back-channel logout participants query (row 15); idp's raw `user_sessions` reads in SAML SLO and OIDC back-channel logout, and mfa's step-up `UPDATE user_sessions` (the same authn service can serve them); the other shadow projections (rows 1-9) and repositories (row 10); rows 12-14, 16, 18 and 20; the ARC-002 audit rows; idp's `tenants` read in `Create`; the `client_uris` decision noted in part 12.

## Fix 2026-12-06

ADR-0005 unit C, part 16 (branch `arc-c-session-sql`): idp and the user service stop writing and reading `user_sessions` (authn's table) and the user service stops writing `oauth_refresh_tokens` (oauth's) with their own SQL. Row 12 is partly done; idp's back-channel read was listed as left by part 15.

- authn:
  - `UserSessionRepository.FindLiveBrokered(ctx, tenantID, identityProviderID, idpSessionID, userID)` holds idp's query: live rows of one provider in one tenant, by upstream `idp_session_id` when the logout token has a `sid`, otherwise by user. The `tenant_id` predicate now comes from `database.TenantScope`, so the method needs no MTN-005 R3 exemption.
  - `SessionRecordService.FindBrokeredSessions` maps the rows to `shared.SessionRef` (new, `internal/shared/session_ref.go`: user id and session uuid).
  - `shared.SessionRevokeUserDeleted` names the `user_deleted` reason, which the user and account services both write.
- idp: `BrokeredSessionFinder` (`deps.go`, one call) is served by `authn.SessionRecordService` through `FederationServiceDeps.BrokeredSessions`. `HandleOIDCBackchannelLogout` keeps the identity lookup for a `sub`-only token and the per-session `SessionService.RevokeSession` (which revokes refresh tokens and notifies relying parties); a missing finder fails closed like a missing session service.
- user:
  - `SessionEnder` (`deps.go`, one call: `EndSessions`) is served by `authn.SessionRecordService`. The existing `RefreshTokenRevoker` port is served by oauth's plain refresh-token repository, not the notifying wrapper the account service gets, because the user service already sends the back-channel logout itself before revoking.
  - `UserServiceDeps.Sessions` and `RefreshTokens` are required: `NewUserService` refuses nil, so a wiring gap fails at boot instead of leaving a disabled user signed in.
  - `revokeLiveCredentials` becomes a method that takes the transaction ctx (admin update, `SetStatus`, `SetPassword`). `DeleteByUUID` ends sessions and refresh tokens through the same two ports instead of two raw `Exec`s.
- `internal/app/services.go`: the `sessionRecords` service built for oauth in part 15 serves idp and the user service too.
- Behaviour: the same rows are read and written with the same predicates, reasons and error messages, and every write still joins the caller's transaction (`Conn(ctx)` on the `RunInTx` ctx), so a failed revoke still rolls back the status change, reset or delete. Differences, all outside the result:
  - delete's `revoked_at` is stamped by the application clock (`time.Now()`) instead of the database's `now()`, as `RevokeAllByUserID` already does for self-service account deletion;
  - the back-channel read now runs on `Conn(ctx)` (the pool here: nothing opens a transaction around it), where it ran on `db.WithContext(ctx)`.
  No route changes (`route_authz.golden` is identical).
- Tests: `TestUserSessionRepository_FindLiveBrokered` (pins both SQL shapes and a query error), `TestSessionRecordService_FindBrokeredSessions` (authn); `TestFederationService_HandleOIDCBackchannelLogout` uses a fake finder and gains the `sub`-only, no-identity, lookup-error, finder-error, nil-finder, concurrent-revoke and revoke-error cases (idp); `TestUserService_RevokeLiveCredentials`, `TestNewUserService_RequiresTheCredentialRevokers` and `TestUserService_DeleteByUUID_RevokesCredentials` (user). The user tests that pinned the moved UPDATEs with sqlmock now use `recordingCredentialRevoker`.

Counts: raw-table allow-list 3 entries shorter (`oauth_refresh_tokens in internal/user`, `user_sessions in internal/idp`, `user_sessions in internal/user`); adapter lines in `internal/app/adapters_*.go` 2,446 -> 2,446 (no adapter was involved); `TestOneStructPerTable` and MTN-005 R3 allow-lists unchanged; `WithTx` 0 -> 0.

Not done, and why:
- mfa's step-up `UPDATE user_sessions` (`elevateSession`) and erasure's `user_sessions` scrub (`AnonymizeUser`) are keyed by user, not tenant. Moved into authn's repository, each becomes a new MTN-005 R3 violation, and that allow-list may not grow; rebuilding them from existing scoped calls would turn one atomic UPDATE into a read and a write. They need the lead's choice: an exemption (`byOwnerKey`, like `RevokeAllByUserID`) or the tenant passed in.
- The tenant repository's `user_sessions` and `oauth_refresh_tokens` UPDATEs on suspend, delete and member removal (inside its unit of work, together with `users`).
- Left for the C tail: the back-channel logout participants query (row 15); the other shadow projections (rows 1-9) and repositories (row 10); rows 12 (rest)-14, 16, 18 and 20; the ARC-002 audit rows; idp's `tenants` read in `Create`; the `client_uris` decision noted in part 12.

## Fix 2026-12-06

ADR-0005 unit C, part 17 (branch `arc-c-invite-owners`): the invite service stops reading six tables it does not own (row 14, and row 7 except the list's `RegistrationFlow` preload). Each owner answers through its service.

- Ports (`internal/invite/deps.go`), each listing only the calls invite makes:
  - `ClientReader` (`client.ClientService`): `SystemIdentityClient`, `ClientRef`, `MatchRedirectURI`.
  - `RegistrationFlowReader` (`idp.RegistrationFlowService`): `InviteFlow`, `FlowRoleIDs`.
  - `RoleHolder` (`user.UserService`): `HoldsRole`.
  - `TenantSlugReader` (`tenant.TenantService`): `TenantSlug`.
  - New kernel read types: `shared.ClientRef` and `shared.RegistrationFlowRef`.
- Owners:
  - client: `ClientRepository.FindActiveSystemByTenantIDAndName` (the old adapter's query, now with `database.TenantScope`, no preloads); `SystemIdentityClient` and `ClientRef` (base `FindByID`, soft-delete scoped) map to `shared.ClientRef`; `MatchRedirectURI` reads the redirect URIs with `ClientURIRepository.FindByClientIDAndType` and applies `MatchClientRedirectURI`, returning the mismatch reason apart from a read error.
  - idp: `InviteFlow` (the existing `FindByUUIDAndTenantID`) and `FlowRoleIDs` (new `RegistrationFlowRoleRepository.FindRoleIDsByRegistrationFlowID`, the same `SELECT "role_id" … WHERE registration_flow_id = $1` the raw query ran).
  - user: `HoldsRole` over `UserRoleRepository.FindByUserIDAndRoleID`. tenant: `TenantSlug` over the base `FindByID`.
- invite: `TenantRecord`, `IdentityProvider` and `Client` projections, the `ClientRepository` and `RegistrationFlowRepository` ports, the private `clientURI` read model and `validateCallbackURL` are deleted; so is the `internal/invite -> internal/client` import. `RegistrationFlow` stays only as the `Invite.RegistrationFlow` relation the list preloads (row 21). `internal/app/adapters_invite.go` (two base repositories over `clients` and `registration_flows`) and its test are deleted; `services.go` passes the four services, all built before the invite service.
- Behaviour: the same rows answer the same questions, inside the same transaction (every read takes the transaction ctx and the owners use `Conn(ctx)`), with the same error messages and status codes. Differences, all outside the result:
  - the flow's client was three reads (`registration_flows.client_id`, then `clients.tenant_id` with `deleted_at IS NULL`, then `clients.identifier` without it); it is now the flow row's `client_id` and one soft-delete-scoped client read. The identifier was only used when the tenant read had already found the live row, so the result is the same; a failed `client_id` read used to skip the flow client silently and can no longer happen on its own.
  - the redirect-URI read adds `tenant_id = <invite tenant>`; the client was already checked to belong to that tenant, and a URI carries its client's tenant.
  - the identity-client read adds the tenant scope last instead of first; the tenant-slug read now carries the request ctx (it ran on the bare pool handle) and selects the whole row instead of two columns.
  No route changes (`route_authz.golden` is identical).
- Tests: `TestInviteService_SendInvite_{PersistsOnlyTheDigest,RequiresAnActiveIdentityClient,FlowLookupInTransaction,FlowLookupMisses,RefusesAnUnusableFlowClient,FlowRoles,CallbackURL}`, `TestInviteService_ResendInvite_{FlowClient,IdentityClient}` (invite fakes of the four ports, which also check the reads run in the transaction); `TestClientService_{SystemIdentityClient,ClientRef,MatchRedirectURI}`, `TestClientRepository_FindActiveSystemByTenantIDAndName` (pins the SQL); `TestRegistrationFlowService_{InviteFlow,FlowRoleIDs}`, `TestRegistrationFlowRoleRepository_FindRoleIDsByRegistrationFlowID` (pins the SQL); `TestUserService_HoldsRole`; `TestTenantService_TenantSlug`. Removed: `TestInviteAdapters_JoinCtxTransaction` (app) and invite's `TableName` tests for the deleted projections. The SQL-pinning invite tests (`CallbackIgnoresDeletedRedirectURIs`, `RefusesDeletedFlowClient`) became fake-based; the soft-delete scope they pinned is the owners' (`ClientURI` and `Client` carry `gorm.DeletedAt`).

Counts: adapter lines in `internal/app/adapters_*.go` 2,446 -> 2,383 (ratchet lowered); raw-table allow-list 4 entries shorter (`clients`, `registration_flow_roles`, `registration_flows`, `user_roles` in `internal/invite`); `TestOneStructPerTable` allow-list 3 entries shorter (`clients`, `identity_providers`, `tenants` in `internal/invite`); sibling-import allow-list 1 shorter (`internal/invite -> internal/client`); MTN-005 R3 allow-list unchanged; `WithTx` 0 -> 0.

Left for the C tail: invite's `email.SendEmail(ctx, s.db, …)` (row 18, platform reads `email_config`); the back-channel logout participants query (row 15); the other shadow projections (rows 1-6, 8-9) and repositories (row 10); rows 12 (rest), 13, 16, 18 and 20; the ARC-002 audit rows; idp's `tenants` read in `Create`; idp's own `client_uris` read for SAML (the `client_uris` decision of part 12 is settled by #113, so `MatchRedirectURI` can now serve it).

## Fix 2026-12-06

ADR-0005 unit C, part 18 (branch `arc-c-mfa-user-owner`): mfa stops mapping `users` and stops reading `user_identities` (rows 8 and 13, both partly). The user domain answers through the sign-in account service authn already uses.

- Port (`internal/mfa/deps.go`): `UserAccounts` lists the four calls mfa makes: `FindByID`, `FindByUUID`, `UpdateByID` and `FirstIdentityTenantID`. `mfa.User` and `mfa.UserRepository` are deleted; mfa reads `shared.UserAccount`. `MFAServiceDeps.UserRepo` becomes `Users`; `NewWebAuthnService` takes the same port in the same position.
- Owner (`internal/user/service_user_signin_account.go`): `SignInAccountService.FirstIdentityTenantID` returns the lowest `tenant_id` among the user's identities (0 when there are none), over the existing `UserIdentityRepository.FindByUserID`. `NewSignInAccountService` takes the identity repository too. No repository method is added, so the MTN-005 R3 allow-list does not grow.
- mfa:
  - `mfaUserTenantID`, `logMFAChange` and `notifyMFAChange` take the port instead of `*gorm.DB`; a failed tenant read still yields 0 (the policy defaults).
  - The nine `s.db.Model(&User{})` flag writes (TOTP finish/disable, WebAuthn registration and last-credential delete, admin reset all/one method, self reset) call `UpdateByID` with the same column maps.
  - `ensureMFAFlag` reads the account and writes `first_mfa_enrolled_at` only when it is still unset.
- `internal/app`: `adapters_mfa.go` (a `NewBaseRepository[mfa.User]`) is deleted. `services.go` builds the sign-in account service before the WebAuthn and MFA services and hands it to both; authn keeps the same instance.
- Behaviour: the same rows are read and written with the same values, and every error message and status is the same. Differences, all outside the result:
  - the tenant read selects the user's identity rows and takes the lowest `tenant_id` in Go, where it ran `ORDER BY tenant_id LIMIT 1`;
  - the flag writes go through the base `UpdateByID`: they carry the request ctx (they had none) and use `Conn(ctx)`, so they would join a transaction carried in ctx (no mfa caller opens one), and each re-reads the row after the UPDATE. For a soft-deleted user that re-read fails, so the write reports an error where it used to touch no row; every caller has already loaded the live user or acts for the signed-in user, so this cannot happen on a live path;
  - `ensureMFAFlag` is a read and a conditional write instead of one `UPDATE … WHERE first_mfa_enrolled_at IS NULL`. Two first enrolments racing can both stamp, each with its own time; the value stays a first-enrolment time and is never cleared. Errors are ignored, as before.
  No route changes (`route_authz.golden` is identical).
- Tests: `TestSignInAccountService_FirstIdentityTenantID` (user); `TestMFAService_EnsureMFAFlag`, `TestMFAUserTenantID`, `TestMFAService_AdminResetMFAMethod_FlagWriteFails` (mfa). The mfa tests that pinned the `users` UPDATEs and the `user_identities` read with sqlmock now use `mockUserAccounts`, which records each write; the admin/self reset, TOTP, WebAuthn, SMS enrolment and auth-event tests assert the recorded column maps and the tenant. `TestUserTableName` (mfa) and `mfa.User` in `projectionModels()` are removed.

Counts: adapter lines in `internal/app/adapters_*.go` 2,383 -> 2,368 (ratchet lowered); `TestOneStructPerTable` allow-list 1 entry shorter (`users in internal/mfa`); raw-table allow-list 1 entry shorter (`user_identities in internal/mfa`); MTN-005 R3 allow-list unchanged; `WithTx` 0 -> 0.

Left for the C tail: mfa's `user_trusted_devices` record and raw reads/writes (row 8, the table is the user domain's), mfa's step-up `UPDATE user_sessions` (row 13, waits for the R3 decision in part 16), mfa's `user_otps` deletes and platform email/SMS reads (rows 16, 18); invite's `email.SendEmail(ctx, s.db, …)` (row 18); the back-channel logout participants query (row 15); the other shadow projections (rows 1-6, 9) and repositories (row 10); rows 12 (rest), 20 and 21; the ARC-002 audit rows; idp's `tenants` read in `Create`; idp's own `client_uris` read for SAML.

## Fix 2026-12-06

ADR-0005 unit C, part 19 (branch `arc-c-app-raw-sql`): the composition root stops running SQL on `invites`, `registration_flow_roles`, `role_permissions` and `users`.

- idp's registration-flow delete guard: `idp.RegistrationFlowInviteCounter` is served by `invite.InviteRepository.CountPendingByRegistrationFlowID` (new, tenant scoped with `database.TenantScope`, soft delete through the model). The invite service is built on the registration-flow service (`invite.RegistrationFlowReader`), so the owner's repository serves the port instead of its service, which would be a construction cycle. The port now takes the flow's tenant; invites of a flow are created in the flow's tenant, so the count is unchanged.
- idp's attach-time grant cap: `idp.RolePermissionNameReader` (method renamed `PermissionNamesByRoleID`) is served by `iam.RoleService.PermissionNamesByRoleID` over the new `iam.RolePermissionRepository.FindPermissionNamesByRoleID` (the same `role_permissions` JOIN `permissions` query). The role service is now built before the registration-flow service in `internal/app/services.go`; nothing else in its wiring changed.
- authn's redeem-time grant cap: the rule moves from `authnRegistrationFlowRoleRepoAdapter.FindGrantableRoleIDsByRegistrationFlowID` into `authn.registerService.grantableRoleIDs`. `authn.RegistrationFlowRoleRepository` loses `FindGrantableRoleIDsByRegistrationFlowID` and gains `FlowRoleIDs` (`idp.RegistrationFlowService`), `ActiveNonSystemRoles` and `PermissionNamesByRoleID` (`iam.RoleService`, new `iam.RoleRepository.FindActiveNonSystemByIDs`, tenant scoped). The adapter embeds both services, so it forwards nothing. The skip log is now `slog.WarnContext` with the same fields.
- The account-link owner notice reads the account's email through `user.SignInAccountService.FindByID` instead of `Table("users")`, joining the ctx transaction. The old raw read also saw soft-deleted users; a soft-deleted account now gets no notice.
- Deleted: `idpRegistrationFlowInviteCounter`, `idpRolePermissionNameReader` (`internal/app/adapters_idp.go`) and `adapters_idp_invite_counter_test.go`; the SQL-pinned grant-cap test in `adapters_idp_tx_test.go`.
- Tests: `TestInviteRepository_CountPendingByRegistrationFlowID` (invite); `TestRoleRepository_FindActiveNonSystemByIDs`, `TestRolePermissionRepository_FindPermissionNamesByRoleID`, `TestRoleService_ActiveNonSystemRoles`, `TestRoleService_PermissionNamesByRoleID` (iam); `TestGrantableRoleIDs` (authn); the idp flow-delete test asserts the tenant; `TestAccountLinkIdentityLinker_LinkIdentityReadsTheOwnerThroughTheUserDomain` (app). No route changes (`route_authz.golden` is identical).

Counts: adapter lines in `internal/app/adapters_*.go` 2,368 -> 2,296 (ratchet lowered); raw-table allow-list 4 entries shorter (`invites`, `registration_flow_roles`, `role_permissions`, `users` in `internal/app`); `TestOneStructPerTable` and MTN-005 R3 allow-lists unchanged; `WithTx` 0 -> 0.

Not moved, and why: `adapters_oauth_dpop.go` (DPoP nonce gate) and `adapters_tenant_gate.go` (pre-auth tenant gates) look a client up by its public `client_id` with no tenant. The client domain's lean query for them would be a new unscoped method on a tenant-owned repository, which the MTN-005 R3 allow-list (shrink-only) refuses, and reusing the allow-listed `FindByIdentifier` adds three preload queries to every token request. They stay until the R3 list gets a by-public-id rule for one lean method. idp's `FindTokenExchangeGrant` stays with the rest of `idpClientRepo` (row 10).
