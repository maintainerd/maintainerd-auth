# DAT-004: Soft-deleted rows leak back into live flows — 33 projection structs omit `DeletedAt`, so a redirect URI an admin deleted is still accepted at `/oauth/authorize`, PAR and logout

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Data integrity |
| Severity | High |
| Confidence | Confirmed (traced in code; GORM DryRun shows no `deleted_at` predicate for a struct without `DeletedAt`) |
| Mode | Both |
| Component | `internal/*/deps.go` projections, `internal/oauth/service_authorize.go`, `service_par.go`, `service_session.go`, `repository_par_request.go`, `internal/app/adapters_idp.go`, `internal/user/service_user.go` |

## Summary
GORM adds `deleted_at IS NULL` only when the struct being scanned declares a `gorm.DeletedAt` field. Domain packages read other domains' tables through local projection structs, and 33 of them map soft-deleted tables without that field. The team already fixed this for `Role` and `Permission` projections (see the "DeletedAt is REQUIRED on this projection" comments), but the rest were missed. The sharpest case: `client_uris` rows are soft-deleted by `DeleteURI`, and the OAuth package preloads them through `oauth.ClientURI`, which has no `DeletedAt`. A removed redirect URI therefore stays valid.

## Evidence
`internal/oauth/deps.go:146-157` (no `DeletedAt`):
```go
type ClientURI struct {
    ClientURIID   int64     `gorm:"column:client_uri_id;primaryKey"`
    ...
    CreatedAt     time.Time
    UpdatedAt     time.Time
}
func (ClientURI) TableName() string { return "client_uris" }
```
Delete is a soft delete: `internal/client/model_client_uri.go:21` (`DeletedAt gorm.DeletedAt`) and `repository_client_uri.go:75` `.Delete(&ClientURI{})`, called by `service_client.go:1730`.
Readers: `oauth/service_authorize.go:772-776` `Preload("ClientURIs")` → `validateRedirectURI` `:801-806`; `oauth/service_par.go:232-235, 254-262`; `oauth/service_session.go:296-310` (post-logout redirect); `oauth/repository_par_request.go:45` `Preload("Client.ClientURIs")`.
DryRun: `SELECT * FROM "client_uris" WHERE client_id = 7` — no soft-delete scope.
Contrast, already fixed: `internal/idp/deps.go:110-114`: "DeletedAt is REQUIRED on this projection … revoking a role or permission granted it forever."

Raw `Table(...)` queries that also drop the scope:
- `internal/app/adapters_idp.go:268-272`: `Table("invites").Where("registration_flow_id = ? AND status = ?", …)` counts soft-deleted invites.
- `internal/user/service_user.go:1430-1432`: `Table("tenant_members").Where("tenant_id = ? AND user_id = ? AND role = ?", …)` counts a soft-deleted owner membership.

## Impact / failure scenario
An admin removes `https://old-partner.example/cb` after the partner's domain lapses. An attacker who registers the domain sends victims an authorize link with that `redirect_uri`, and authorization codes are delivered to the attacker. The same applies to removed `logout_uri` values (open redirect after logout). Other projections cause stale or misleading data (a deleted branding still shown on a client, a deleted client's identifier used in an invite link), and the count queries block legitimate operations.

## Recommended fix
1. Add `DeletedAt gorm.DeletedAt \`gorm:"column:deleted_at"\`` to every projection of a table that has `deleted_at`, or delete the projection if it is unused (several are).
2. Add a unit test that walks all structs with a `TableName()` and fails when the mapped table has `deleted_at` (a list derived from the migrations) but the struct does not.
3. Add `deleted_at IS NULL` to the two raw queries.
4. Longer term, stop re-declaring other domains' tables: expose read ports from the owning package and map there (see DAT-019).

## Checklist
| # | Item (struct / query → table) | Status |
|---|---|---|
| 1 | `oauth.ClientURI` (`oauth/deps.go:146`) → `client_uris` — **security: removed redirect/logout URIs still valid** | ⬜ Todo |
| 2 | `oauth.IdentityProvider` (`oauth/deps.go:49`) → `identity_providers` (preloaded at `service_connections.go:78`, `service_broker.go:169`) | ⬜ Todo |
| 3 | `oauth.Tenant`, `oauth.Service` (`oauth/deps.go:24,138`) | ⬜ Todo |
| 4 | `authn` `Tenant`, `IdentityProvider`, `Client`, `ClientIdentityProvider`, `User`, `Invite` (`authn/deps.go:18,43,62,96,109,203`) | ⬜ Todo |
| 5 | `client` `API`, `Tenant`, `IdentityProvider`, `User` (`client/deps.go`); `client.Branding` (`client/model_client.go:22`, preloaded at `repository_client.go:87,308`) | ⬜ Todo |
| 6 | `iam` `Tenant`, `User`, `Client` (`iam/deps.go`; `iamUserRepo` is a `BaseRepository[iam.User]`, `app/adapters_iam.go:34-40`) | ⬜ Todo |
| 7 | `idp` `Tenant`, `User`, `Client`, `ClientURI`, `Branding` (`idp/deps.go:12,58,79,120,…`; `service_registration_flow.go:177`) | ⬜ Todo |
| 8 | `invite` `TenantRecord`, `IdentityProvider`, `Client`, `RegistrationFlow` (`invite/deps.go`; `service_invite.go:316`) | ⬜ Todo |
| 9 | `user` `Tenant`, `Client`, `IdentityProvider` (`user/deps.go`) | ⬜ Todo |
| 10 | `mfa.User` (`mfa/deps.go`, update-only), `client.boundService` (`client/service_binding.go`), `setup/seeder` `Branding` (`015_branding.go`) | ⬜ Todo |
| 11 | Raw `invites` count without `deleted_at` (`app/adapters_idp.go:270`) | ⬜ Todo |
| 12 | Raw `tenant_members` owner count without `deleted_at` (`user/service_user.go:1430`) | ⬜ Todo |
| 13 | Raw `Table()` reads that already filter correctly (`platform/email/*`, `platform/sms/*`, `branding/client_branding_resolver.go`, `app/adapters_oauth_dpop.go`, `app/issuer_allowlist.go`) | ✅ Done |
| 14 | Reflection test: every `TableName()` struct on a soft-delete table declares `DeletedAt` | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Delete a redirect URI, then `/oauth/authorize` and PAR with it → `invalid_request` | integration | ⬜ Todo |
| 2 | Delete a `logout_uri`, then end-session with it → no redirect | integration | ⬜ Todo |
| 3 | Reflection guard described in checklist item 14 | unit | ⬜ Todo |

## Related
TEN-006 (system client redirect URIs editable), DAT-019 (duplicated projection structs), TST-011.

## Fix 2026-11-28
Done:
- Item 1: `oauth.ClientURI` (`internal/oauth/deps.go`) declares `DeletedAt`, so a URI removed in the console no longer passes `/authorize`, PAR or end-session. Test `TestClientURIProjection_ExcludesSoftDeletedRows` (DryRun SQL must carry the scope) failed before.
- Item 11: invite counter (`app/adapters_idp.go`) adds `deleted_at IS NULL`. Test `TestIdpRegistrationFlowInviteCounter_IgnoresSoftDeletedInvites` failed before.
- Item 12: tenant-owner count in `RemoveUserRole` (`user/service_user.go`) adds `deleted_at IS NULL`. `TestUserService_RemoveUserRole/cannot_revoke_super-admin_from_the_tenant_owner` now asserts it and failed before.
- Item 14: `TestProjectionsMatchSchema` (runner, real DB) parses every one of the 131 exported `TableName()` structs and fails when a struct on a soft-delete table lacks `DeletedAt`. The remaining offenders are listed in its `projectionDebt` map as "DAT-004 open". It reproduces the `oauth.ClientURI` miss on the old code.

Left open: the projections in that list (items 2-10). Most are in packages other fixers own (authn, idp, mfa, oauth beyond `ClientURI`); the rest (client, iam, invite, user) need their readers checked, because adding the scope changes what those joins return. Remove each map entry as it is fixed.

## Fix 2026-11-28 (second pass)
Commit `83608cfc`. `DeletedAt gorm.DeletedAt` added to 17 projections: idp `Tenant`, `User`, `Client`, `ClientURI`, `Branding`; iam `Tenant`, `User`, `Client`; invite `TenantRecord`, `IdentityProvider`, `Client`, `RegistrationFlow`; user `Tenant`, `Client`, `IdentityProvider`; `mfa.User`; `seeder.Branding`. No code hard-deletes through these structs, so the only change is that deleted rows stop being read or preloaded. Their entries are removed from `projectionDebt`.
Test: `TestProjectionsMatchSchema` (runner, real Postgres) passes. It fails for each of the 17 if its field is removed. The idp, iam, invite, user, mfa and seeder package tests pass unchanged.
Left (other fixers' packages): `authn` Tenant, IdentityProvider, Client/ClientIdentityProvider, User, Invite; `client` API, Branding, IdentityProvider, Tenant, User; `oauth` Tenant, Service, IdentityProvider. They are still listed in `projectionDebt`.

## Fix 2026-11-28 (sweep)
Commit `56ec714e`. `DeletedAt gorm.DeletedAt` added to the last projections on soft-delete tables: authn `Tenant`, `IdentityProvider`, `User`, `Invite`, `Client`, `ClientIdentityProvider`; client `API`, `Tenant`, `IdentityProvider`, `User`, `Branding`; oauth `Tenant`, `IdentityProvider`, `Service`. Readers checked: the authn structs are filled by app adapters from client/user models and are almost never queried by GORM; in client and oauth the only effect is that soft-deleted rows stop being found or preloaded (a deleted API can no longer be attached to a client, a deleted IdP drops out of `ConnectedProviders`, and `DefaultConnectedIdentityProvider` already skips nil providers). Nothing hard-deletes through these structs. `projectionDebt` in `TestProjectionsMatchSchema` is now empty.
- Test: `TestProjectionsMatchSchema` (runner, real Postgres 17) passes with no debt entries; without the fields it reports each struct ("maps soft-delete table … without DeletedAt"). client, oauth, authn and app packages pass.

## Re-audit 2026-12-06
Missed site: `internal/invite/service_invite.go` validated an invite's `callback_url` by reading `client_uris` into the local struct `clientURI`, which had no `DeletedAt` and no `TableName()`. GORM therefore applied no soft-delete scope, so a redirect URI an admin had deleted still validated an invite callback URL. `TestProjectionsMatchSchema` did not catch it because it only walks exported `TableName()` structs.
Fix: `clientURI` declares `DeletedAt gorm.DeletedAt`. Its table stays `client_uris` through GORM's naming strategy (the sqlmock test pins it); an explicit `TableName()` would break arch rule R4 (one struct per table). On the same path, the registration-flow client lookup (`Table("clients")… Select("tenant_id")`) now adds `deleted_at IS NULL`, so a flow whose client was soft-deleted is refused ("registration flow client" not found) instead of lending that client's redirect URIs and identifier to the invite.
Tests: `TestInviteService_SendInvite_CallbackIgnoresDeletedRedirectURIs` (sqlmock: the query must carry `"client_uris"."deleted_at" IS NULL`; a deleted URI is a validation error, a live one is stored) and `TestInviteService_SendInvite_RefusesDeletedFlowClient`. Both fail on the old code. There is no `SendInvite` integration test in `tests/integration` to extend.
Other sites checked, no change: `client.boundService` (`services`; its only read filters `deleted_at IS NULL` explicitly and it is never preloaded); `mfa.trustedDeviceRecord` (has `DeletedAt`); raw reads in `app/adapters_authn_account_link.go` (user email by id), `setup/seeder` 004/006/016 (seed-time lookups by id or name), `iam/repository_service_policy.go` (scans into `iam.Policy`, which has `DeletedAt`), `client/repository_client_api.go` joins (by client UUID resolved through the scoped client service); every other `Table()`/raw query on a soft-delete table already filters `deleted_at`.
