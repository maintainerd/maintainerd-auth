# ARC-010: 133 direct cross-domain imports and a platform→domain import contradict the documented dependency rule; the de-facto "shared kernel" is undeclared

| Field | Value |
|---|---|
| Status | 🟨 Partial (shared kernel declared by ADR-0005 and started with `shared.UserAccount` / `shared.RoleRef`; `invite -> client` gone (ADR-0005 unit C, part 17); other sibling-domain edges and platform -> shared still open) |
| Type | Architecture · Consistency |
| Severity | Medium |
| Confidence | Confirmed (scratch depguard run, tests excluded) |
| Component | `internal/{oauth,setup,iam,authn,user,idp,tenant,client,mfa,invite,webhook,federation}`, `internal/platform/{runner,middleware,cache,cookie,email,sms}` |

## Summary
`architecture.md` says: "Cross-domain reads never `import` the other domain directly — the consumer declares a narrow interface in its `deps.go`, and `internal/app` supplies the adapter". It also says `platform/*` "never imports a domain" and calls this a "hard rule".

A depguard config encoding exactly those sentences reports 151 violations:
- 133 sibling-domain imports;
- 16 platform imports of `shared`/`authctx`;
- `platform/runner → setup/seeder`, which transitively pulls 7 domains into platform.

Most of the domain edges point at five packages that every domain needs: `authevent` (26 file-imports), `secpolicy` (25), `auditlog` (21), `event` (12), `branding` (11). These are a shared kernel in all but name. The rest are genuine shortcuts (`iam → tenant` service, `idp → authn` session service, `oauth → authn/user/mfa/invite/notifier` repositories, `setup →` five domains' repositories). Because the docs forbid what the code does, contributors cannot tell which imports are acceptable. That is the "every feature has its own way" feeling.

## Evidence
Platform importing a domain (`internal/platform/runner/seeder.go:3-11`):
```go
import (
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"gorm.io/gorm"
)
var RunSeeders = runSeeders
func runSeeders(db *gorm.DB, appVersion string) error {
	return seeder.RunAll(db, appVersion)
}
```
`deps.go` re-exporting another domain instead of declaring a port (`internal/setup/deps.go:59`):
```go
var NewProfileResponseDTO = user.NewProfileResponseDTO
```
A domain consuming a sibling service type directly: `internal/iam` uses `tenant.TenantService` / `tenant.TenantServiceDataResult` (9 sites in 4 files), while `internal/tenant` uses its own `AccessActor` port for the reverse direction.

## Target pattern
TARGET-ARCHITECTURE R1–R3.
- Declare the kernel explicitly. `auditlog`, `authevent`, `event` and `secpolicy` each export one narrow port interface plus their value types, and depguard allows only those packages.
- Every other cross-domain need is a consumer interface in `deps.go` bound in `internal/app`, as in `internal/tenant/deps.go`.
- Move `authctx` and the value-type parts of `shared` under `platform/`.
- `app` passes `seeder.RunAll` into `runner` as a function, so platform no longer imports setup.

## Checklist (importer → imported, file-level import count)
| # | Importer | Edges | Status |
|---|---|---|---|
| 1 | `internal/oauth` | authevent 10, secpolicy 8, client 4, branding 2, authn 1, invite 1, mfa 1, notifier 1, user 1 (29) | ⬜ Todo |
| 2 | `internal/setup` (+`seeder`) | iam 7, client 5, tenant 3, user 2, secpolicy 2, idp 2, branding 2, event 1, authn 1 (25) | ⬜ Todo |
| 3 | `internal/iam` | event 5, auditlog 5, tenant 4, authevent 4 (18) | ⬜ Todo |
| 4 | `internal/authn` | secpolicy 10, branding 3, authevent 2, notifier 1 (16) | ⬜ Todo |
| 5 | `internal/user` | auditlog 7, authevent 3, secpolicy 2, notifier 1, event 1 (14) | ⬜ Todo |
| 6 | `internal/idp` | auditlog 3, authevent 2, secpolicy 1, event 1, client 1, authn 1 (9) | ⬜ Todo |
| 7 | `internal/tenant` | event 2, branding 2, auditlog 2, secpolicy 1, authevent 1 (8) | ⬜ Todo |
| 8 | `internal/client` | authevent 2, event 1, branding 1, auditlog 1 (5) | ⬜ Todo |
| 9 | `internal/mfa` | authevent 2, secpolicy 1, notifier 1 (4) | ⬜ Todo |
| 10 | `internal/invite` | client 1, branding 1, auditlog 1 (3) | 🟨 Partial (`client` gone, unit C part 17; `branding` and `auditlog` are kernel candidates) |
| 11 | `internal/webhook` | event 1 (`event.EventTypeRepository`) | ⬜ Todo |
| 12 | `internal/federation` | auditlog 1 | ⬜ Todo |
| 13 | `internal/platform/runner/seeder.go:4` | `setup/seeder` | ⬜ Todo |
| 14 | `internal/platform/middleware/{grpc_actor,jwt_middleware,maintenance,multi_issuer_middleware,optional_auth_middleware,permission_middleware,rate_limit,request_tenant,tenant_status,user_middleware}.go`, `internal/platform/cache/cache.go:9`, `internal/platform/cookie/cookie.go:9`, `internal/platform/email/factory.go:8`, `internal/platform/sms/factory.go:9` | `authctx` / `shared` | ⬜ Todo |
| 15 | `internal/auditlog`, `internal/authevent`, `internal/branding`, `internal/notifier`, `internal/secpolicy`, `internal/event`, `internal/dashboard` | import no sibling domain | ✅ Done |

## How to enforce going forward
Add the depguard rules from TARGET-ARCHITECTURE R1–R3 to `.golangci.yml`, with `issues.new-from-rev` so existing edges are reported but new ones fail CI. Reduce the allow-list package by package. The scratch config used for this audit is a generated per-domain deny list and ran clean in seconds.

## Related
ARC-004 (the persistence-level version of the same coupling), ARC-011, ARC-015 (docs say the opposite), ARC-016

## Fix 2026-12-04
- Row 13 done: `platform/runner` no longer imports `setup/seeder` (see ARC-011 row 12).
- Row 14 partial: `internal/authctx` moved to `internal/platform/authctx` (76 importers, import path only), so `platform/cache` and `platform/middleware` no longer import a non-platform package for it. `platform/{cookie,email,sms,middleware,config,database/migration}` still import `shared` constants (statuses, IDP/client types, tenant-ref resolver); splitting `shared` is a separate change.
- Rows 1–12 (sibling imports) unchanged; the kernel is already declared in `tests/arch/arch_test.go`.

**Tests:** R2 allow-list loses `platform/runner -> setup/seeder`, `platform/cache -> authctx`, `platform/middleware -> authctx`; `authctx` leaves the R3 kernel map. Ran `go vet -p 1 ./...`, `./internal/platform/{cache,middleware}`, `./tests/arch`.

**DB:** none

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

ADR-0005 unit C, part 17 (branch `arc-c-invite-owners`, ARC-004): `internal/invite` no longer imports `internal/client`. The callback check it imported `client.MatchClientRedirectURI` for is now `client.ClientService.MatchRedirectURI`, reached through the `invite.ClientReader` port, and the sibling-import allow-list loses `internal/invite -> internal/client`. invite still imports `branding` (email templates) and `auditlog`, both kernel candidates (row 10).
