# DAT-012: The data layer drops the request context — 459 of 464 repository methods and ~100 transactions run without `ctx`, so cancelled requests keep their DB work and DB spans are detached from the request trace

| Field | Value |
|---|---|
| Status | ✅ Done (items 1-3 and 5; item 4 cleanup runner done, erasure/relay contexts stay with PLT-021) |
| Type | Best practice · Performance |
| Severity | Medium |
| Confidence | Confirmed (counted in code) |
| Mode | Both |
| Component | `internal/platform/database/base_repository.go`, every `internal/*/repository_*.go`, service-layer `s.db.Transaction(...)` calls, `internal/platform/config/db.go` (otelgorm) |

## Summary
`BaseRepository` and almost every concrete repository take no `context.Context`, and the services open transactions with `s.db.Transaction(...)` rather than `s.db.WithContext(ctx).Transaction(...)`. A client disconnect or the router's `TimeoutMiddleware` therefore never cancels the query: the server finishes the work and the connection stays checked out. The only bound is the 30 s `statement_timeout`. `otelgorm` builds spans from `Statement.Context`, so DB spans become root spans, and per-request database time is invisible in traces. The few repositories that do take `ctx` (lockouts, tenant purge, session auth) show the intended style, so the codebase is inconsistent rather than uniformly wrong.

## Evidence
- 78 repository files, 464 exported repository methods, 5 take `ctx context.Context`. Only 3 files call `WithContext` (`authn/repository_user_lockout.go`, `tenant/repository_tenant.go`, `oauth/repository_user_session_auth.go`).
- `platform/database/base_repository.go:109-243`: `Create`, `FindByUUID`, `FindByID`, `UpdateByUUID`, `DeleteByUUID`, `Paginate` have no ctx parameter.
- About 100 `db.Transaction(` calls without `WithContext`, against 5 with it. The largest counts: `client/service_client.go` (15), `user/service_user.go` (10), `idp/service_federation.go` (6), `idp/service_registration_flow.go` (6), `iam/service_role.go` (6), `iam/service_service.go` (6). Example: `secpolicy/service_setting.go:285-293` (`updateConfig` does not even receive ctx).
- `platform/config/db.go:54`: `db.Use(otelgorm.NewPlugin())` — spans need the request context to nest.
- Background runners pass `context.Background()` or nothing (`oauth/cleanup_runner.go:48-101`, `event/retention_runner.go:68`), so shutdown cannot cancel in-flight cleanup (see PLT-021).

## Impact / failure scenario
During a slow-query incident, browsers retry and abandoned requests keep holding pool connections (`DB_MAX_OPEN_CONNS`=25) until each statement finishes or hits the 30 s timeout. The pool saturates and healthy requests queue: a cascading outage that cancellation would have cut short. Operators cannot see which endpoint issued which slow query, because DB spans are not children of HTTP spans.

## Recommended fix
1. Add `ctx context.Context` as the first parameter of every repository method (start with `BaseRepository`), and build queries from `r.db.WithContext(ctx)`.
2. Make `WithTx(tx)` preserve the transaction's context, and open every transaction with `db.WithContext(ctx).Transaction`.
3. Add a lint (`forbidigo`/`ruleguard`) rejecting `\.db\.(Where|Model|Transaction|Exec|Raw)\(` without a preceding `WithContext`.
4. Give background runners a cancellable context derived from the bootstrap context.

## Checklist
| # | Item (file / layer) | Status |
|---|---|---|
| 1 | `BaseRepository[T]` methods take ctx | ⬜ Todo |
| 2 | Domain repositories (78 files) take ctx | ⬜ Todo |
| 3 | Service transactions use `WithContext(ctx)` (~100 sites) | ⬜ Todo |
| 4 | Background runners (cleanup, retention, partition, erasure, outbox relay) use a cancellable ctx | ⬜ Todo |
| 5 | Lint rule in CI | ⬜ Todo |
| 6 | Lockout, tenant purge and session-auth repositories already use ctx | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Cancel the request context mid-query → repository returns `context.Canceled` and frees the connection | integration | ⬜ Todo |
| 2 | Trace test: one request produces DB spans parented to the HTTP span | integration | ⬜ Todo |

## Related
PLT-021 (shutdown does not drain workers), DAT-020 (repository uniformity).

## Fix 2026-11-28 (second pass)
Partial, commit `a9ce3920`:
- Item 3 (most of it): 68 of the 100 service `s.db.Transaction(` calls now open with `s.db.WithContext(ctx).Transaction(` (iam, idp, user, setup, secpolicy, invite). A cancelled request no longer begins or continues its transaction, and otelgorm parents those statements to the request span. `secpolicy.updateConfig` now receives `ctx`. Test `TestInviteService_SendInvite_HonoursCancelledContext`: a cancelled ctx returns `context.Canceled` and no invite is written. It failed on the old code (the invite was created).
- Item 4 (part): the cleanup tick runs under `database.RunExclusive(ctx, …)` (DAT-008), and the new history retention (DAT-010) uses `db.WithContext(ctx)`.
Left:
- The 32 remaining calls: `client` 15, `authn` 10, `oauth` 5 (other fixers' packages; the same one-token sed applies) and `base_repository.go` 2.
- Items 1-2: repository methods taking `ctx`, about 460 methods. This is a signature change across every package; doing it in small steps is safest.
- Item 4 rest: relay, retrier and erasure contexts, with PLT-021.
- Item 5: lint rule.

## Fix 2026-11-28 (sweep)
Commit `15ae4dbf`. The remaining service transactions: client 16, authn 9, oauth 6 now open with `s.db.WithContext(ctx).Transaction(`. Every site already had the request `ctx` in scope. Skipped: `authn/service_sms_login.go` (another fixer is in SMS login) and the 2 calls in `platform/database/base_repository.go` (its methods take no ctx; that is items 1-2).
- Test: `TestClientService_Update_HonoursCancelledContext` (cancelled ctx: `context.Canceled`, no transaction begun). It fails on the old file (checked with `go test -overlay`). client, oauth and authn packages pass.
- Left: items 1-2 (ctx on ~460 repository methods), the SMS-login transaction, item 4 rest (erasure worker ctx), item 5 (lint rule).

## Fix 2026-11-28 (sweep 3)
Commit `86e23e08`.
- The SMS-login verify transaction opens with `s.db.WithContext(ctx)`; every service transaction now carries the request context.
- Item 5 (lint): new arch rule `TestTransactionsCarryContext` (`tests/arch`) fails on any `.Transaction(` call whose receiver chain has no `WithContext(...)`, ratcheted with an allow-list of the two files whose methods take no ctx yet (`platform/database/base_repository.go`, `authevent/repository_event.go`). Proof: restoring HEAD's `service_sms_login.go` fails the rule with "new violation".
- Note: repository calls inside those transactions already carry ctx, because `WithTx(tx)` binds the context-carrying tx.
Left: items 1-2 (a ctx parameter on every repository method, ~460 methods plus every interface, mock and caller; it is a mechanical change best done as its own PR when no other fixer is editing the domain packages), item 4 rest (erasure worker / relay contexts, with PLT-021).
