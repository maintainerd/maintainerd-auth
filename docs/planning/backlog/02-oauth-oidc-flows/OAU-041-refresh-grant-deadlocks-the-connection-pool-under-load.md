# OAU-041: The refresh grant reads through a second pool connection inside its own transaction, so as many concurrent refreshes as the pool has connections wedge the server

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Availability |
| Severity | High |
| Confidence | Confirmed (reproduced on Postgres 17 with a pool of one connection; seen at 25 in the TST-030 scale run) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeRefreshToken`), `internal/platform/database/tx.go` (`RunInTx`, `Conn`), and 25 other `RunInTx` closures in `authn`, `iam`, `oauth`, `setup`, `user` |
| Standard | One request, one connection: a transaction must not wait on the pool it holds a connection from |
| Found | TST-030 scale run (PR #160), 2026-12-19 |

## Summary
`exchangeRefreshToken` opens `database.RunInTx` and, inside the closure, revokes the old token with `txCtx`, then reads the identity, the user, the API audience, the permissions, the session's auth facts and the security settings with the outer `ctx`. `ctx` carries no transaction, so each of those reads asks the pool for a second connection while the transaction still holds the first. With `DB_MAX_OPEN_CONNS` connections in the pool (25 by default), that many concurrent refreshes each hold one connection `idle in transaction` and wait for another that never comes free. Nothing times out until the request context does, and every other request queues behind them.

## Evidence
- Before the fix, `internal/oauth/service_token.go:524` opens the transaction. `:527` revokes with `txCtx`. Then `:533` `s.resolveUserSub(ctx, …)`, `:539` `s.userRepo.FindByID(ctx, …)`, `:575` `resolveRequestedAudience(ctx, …)`, `:580` `s.generateTokens(ctx, …)` (permissions, session auth context, settings) and `:593` `s.refreshTokenTTL(ctx, …)` all run with the outer `ctx`. The comment above the closure said so on purpose: "the reads and the token minting keep ctx and stay outside the transaction".
- `database.Conn` (`internal/platform/database/tx.go:57`) joins the transaction only when the ctx carries it, so a repository handed `ctx` takes a fresh pool connection.
- Pool size: `internal/platform/config/config.go:449` (`DB_MAX_OPEN_CONNS`, default 25), applied at `internal/platform/config/db.go:42`.
- TST-030 (PR #160, `docs/operations/load-testing.md` §8, "Findings" 1): 50 refresh chains wedged the server on an almost empty database. `pg_stat_activity` showed 25 connections `idle in transaction` after `UPDATE oauth_refresh_tokens SET is_revoked`, and requests answered only at the 30 s client timeout. The scale job runs 20 chains instead of 50 for this reason.
- Reproduced here (Postgres 17, real routers, `tests/integration`): with the pool set to one connection, one refresh blocked in the identity read (`adapters_oauth.go:189`, the first read after the revoke) for 29,995 ms, and the request answered `500` after 30,006 ms.
- The same shape, found with the new arch check, in 25 more `RunInTx` closures. Most outer-ctx uses only read context values (client IP, session id, public surface). These ones went to the database:
  - authn: `LoadRegistrationPolicy`, `LoadPasswordPolicy`, `ShouldRevokeSessionsOnPasswordChange`, `checkPasswordHistory`. In the password reset, also `RevokeByUserID` (refresh tokens) and `RevokeAllTrustedDevices`. These two are writes outside the reset's transaction.
  - iam: the actor-authority checks `assertAttachedPolicyWithinActorAuthority`, `assertNoPrivilegeEscalation` and `assertPolicyWithinActorAuthority`. Also the service counts in `serviceService.Create`/`Update`.
  - user: `LoadPasswordPolicy`, `LoadMFAPolicy`, and the back-channel logout lookup (`notifyLogout`).
- Two callees ignored the transaction in ctx even when handed it: `mfaService.RevokeAllTrustedDevices` (`internal/mfa/service_mfa_trusted_device.go:139`, `s.db.WithContext(ctx)`) and the back-channel participant lookup (`internal/oauth/service_backchannel_logout.go:107`, `n.db.Raw`).

## Impact
A burst of token refreshes takes the whole server down. SPAs refresh on a timer, often at the same moment after a deploy or when a tab wakes, so 25 concurrent refreshes are ordinary traffic for a few thousand active users. Every request needing the database, logins included, queues behind the wedged refreshes until their contexts expire. The other closures need the same coincidence on admin and account paths, which are less concurrent, but the failure is the same. A password reset that failed after revoking refresh tokens also left them revoked, because the revoke ran outside its transaction.

## Root cause
When ARC-004 moved the transactions to `database.RunInTx`, it passed `txCtx` only to the calls that had been bound to the transaction before. Every other call kept `ctx` "so what commits together is unchanged". Under a bounded pool, a read outside the transaction is not neutral: it needs a second connection while the first is held.

## Recommended fix
Every call inside a `RunInTx` closure takes `txCtx`. `txCtx` carries every value `ctx` does, so value reads are unaffected. Callees that take a `ctx` must reach the database through `database.Conn(ctx, db)`, so they join the transaction instead of opening their own. Add an arch check that fails on any use of the outer ctx inside a `RunInTx` closure.

## Acceptance criteria
- [x] A refresh completes on a pool of one connection.
- [x] No `RunInTx` closure in `internal/` uses the outer ctx (arch check, allow-list empty).
- [x] The password reset's refresh-token and trusted-device revocations commit or roll back with the reset.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Refresh grant completes on a one-connection pool | integration | ✅ `TestRefreshGrant_CompletesOnAOneConnectionPool` |
| 2 | No `RunInTx` closure uses the outer ctx | arch | ✅ `TestTxClosuresDoNotUseOuterContext` |

## Related
ARC-004 (introduced `RunInTx` with outer-ctx reads kept), DAT-012 (request context on repositories), OAU-016 (concurrent refresh, one winner), TST-030.

## Fix 2026-12-19

**Refresh grant.** Inside the closure of `exchangeRefreshToken`, the identity, user, audience, token minting and TTL reads take `txCtx`. The grant now runs on one connection.

**Every other closure.** The same rewrite (outer ctx → the closure's ctx) in the 25 other `RunInTx` closures listed in Evidence. `findResetAccount` loses its separate `ctx` parameter: both of its arguments were the transaction ctx after the change.

**Callees that ignored the transaction.** `RevokeAllTrustedDevices` and the back-channel participant lookup use `database.Conn(ctx, db)`. The back-channel deliveries run in a goroutine that outlives the request. They get `database.WithoutTx(context.WithoutCancel(ctx))`, so they never touch a committed transaction.

**Behaviour changes.** These reads now see the transaction's own snapshot and writes:
- The actor-authority checks run before the closure's writes, so they read what they read before.
- The service counts in `serviceService.Create`/`Update` now count inside the transaction. Their errors are still swallowed, but a failing count now aborts the transaction and the request fails. Before, it showed zero.
- A settings read that fails inside a transaction now fails the request instead of falling back to the defaults. A query error poisons the Postgres transaction, so the writes after it would fail anyway.

**Guard.** `tests/arch/tx_ctx_test.go` (`TestTxClosuresDoNotUseOuterContext`) parses `internal/` and fails on any identifier in a `database.RunInTx(ctx, db, func(txCtx …) …)` body that names the outer ctx. Its allow-list is empty. It does not see a callee that uses a raw handle instead of `database.Conn`; R8 (`TestRepositoryQueriesBindContext`) covers the repositories, not services that hold a `*gorm.DB`.

**Before / after** (Postgres 17, `tests/integration`, pool of one connection):

| | Refresh on a one-connection pool |
|---|---|
| Before | blocked in the identity read for 29,995 ms; `500` after 30,006 ms |
| After | `200`; the whole test (code flow, then refresh) takes 4.2 s |

The 25-connection, 50-chain scale scenario was not rerun here (no k6 in this environment). The scale job can go back to 50 refresh chains once this is merged.

**Left open.**
- `event.WriteGate.ShouldEmit` refreshes its cache with `database.WithoutTx` from inside emitting transactions. That still takes a second connection, but only on a cache refresh, not per request.
- Services that hold a `*gorm.DB` and query `s.db.WithContext(ctx)` (for example `internal/mfa`, `internal/user/service_account.go`) still ignore a transaction in ctx. They were not traced through every closure, so one called inside a `RunInTx` closure would still take a second connection. The arch check catches the outer ctx, not these callees.
