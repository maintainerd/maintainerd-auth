# DAT-028: A refresh grant costs 25 database round trips and two RSA signatures, about 8 ms of CPU: 50 back-to-back refresh chains saturate a 4 vCPU host

| Field | Value |
|---|---|
| Status | 🟨 Partial — 15 statements and signing outside the transaction done 2026-12-25; the paced refresh meets its target at 1M users (p95 41 ms); sustained throughput not measured |
| Type | Performance |
| Severity | Low |
| Confidence | Confirmed (pg_stat_statements over 2,000 refreshes, cgroup CPU per container, server CPU profile; local copy of the TST-030 stack at 1M users, 4 vCPU) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeRefreshToken`, `generateTokens`), `internal/oauth/authentication.go` (`authenticateOAuthClient`), `internal/app/adapters_oauth.go` (`oauthUserRepo.FindByID`), the token route's middleware (tenant gate, DPoP) |
| Standard | TST-030 scale targets (`docs/operations/load-testing.md` §8) |
| Found | TST-030 scale run, branch `perf-scale-thresholds`, 2026-12-24 |

## Summary
One refresh grant sends 25 statements to Postgres (30 before the settings read was memoized on the same branch) and signs two JWTs (access and ID token). It costs about 4.6 ms of server CPU and 2.8 ms of Postgres CPU. No single statement is wasted the way the five repeated settings reads were, so this is a cost to reduce, not a defect. It is the cost that sets how many refreshes a host serves: on the 4 vCPU CI runner, which also runs Postgres, nginx and k6, throughput saturates near 300 a second in bursts and 455 a second sustained. A refresh p95 over 50 back-to-back chains was therefore the queue: 886 ms, and 787 ms after the settings fix. The scale scenario now measures the refresh at a paced rate (`tests/load/oauth_load.js`, `name:refresh`). This ticket is the cost itself.

## Evidence
Per refresh, `pg_stat_statements` over 2,000 refreshes (50 chains x 40), after the settings memo:

| Statements | Per refresh |
|---|---|
| `begin` / `commit` | 2 / 2 |
| `tenants` by id | 2 |
| `user_sessions` by uuid (auth context, then session validate) | 2 |
| `clients`: by identifier (authenticate), `dpop_required` by identifier, joined to `tenants` (tenant gate), by id | 4 |
| user claims: `users`, `user_roles`, `roles`, `role_permissions`, `permissions`, `user_settings`, `profiles` | 7 |
| `user_identities` (sub) | 1 |
| `oauth_refresh_tokens`: by hash, revoke, insert | 3 |
| `auth_events` insert | 1 |
| `security_settings` | 1 (was 6) |

Server CPU profile (9 s, 469 refreshes a second): `crypto/rsa.SignPKCS1v15` 36 %, GORM `First`/`Find` 36 %, `NormalizeSecuritySettingConfig` 6 %. The transaction holds its connection while both tokens are signed.

## Impact
Refresh capacity per host: a fleet of SPAs refreshing every few minutes is mostly refresh traffic. Each round trip is CPU on both sides and in the kernel (about a third of the host's CPU was system and softirq time in the measurement).

## Recommended fix
- One read per request of the client and the tenant (four client reads and two tenant reads today), as for the security settings (`secpolicy.WithSettingsReadMemo`).
- One session read: the auth-context lookup and `ValidateAndTouch` read the same `user_sessions` row.
- User claims in one query (joins) instead of seven preloads.
- Sign outside the transaction: read and rotate in the transaction, sign after commit, so the connection and the revoked row's lock are held for the database work only.
- Optional, a product decision: ES256 signing keys (much cheaper to sign than RSA-2048).

## Acceptance criteria
- [x] At most 15 statements per refresh grant. Measured from the Postgres statement log of one real refresh: 13 statements, one `begin`, one `commit`.
- [ ] Sustained refresh throughput on the 4 vCPU stack at least 1.5x the 455 a second measured here.
- [ ] The 50-chain burst (`name:refresh_burst`) p95 in the scale run falls accordingly.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Statement count of one refresh grant (count the queries a real refresh sends) | integration | ✅ `TestRefreshGrant_StatementCount` |
| 2 | Refresh throughput, 50 chains back to back, recorded in the scale report | load | ⬜ |

## Fix 2026-12-25
A refresh of a browser session sends 15 statements, `begin` and `commit` included; the same test counted 26 before.

- **Client and tenant.** The refresh-token lookup no longer preloads the client and its tenant, which no caller read. The DPoP gate answers from the client row the tenant gates in front of the endpoint have read (`middleware.GateClientFromContext`), and looks it up only when no gate read that client. Two client reads and two tenant reads remain: the gates run before authentication and select only their own columns.
- **Session.** `SessionService.ValidateForToken` validates, touches and returns what the login established, so the row is read once. The code grant gets this too.
- **User claims.** The user, default profile and settings are one joined query and the roles a second. The role permissions are no longer loaded: the `permissions` claim is resolved per audience (IAM-012).
- **Audit row.** The one-row `auth_events` insert skips the transaction GORM adds to every write (`database.NewBareCreateRepository`).
- **Signing.** Everything is read and signed first; the transaction then holds its connection and the row lock only to revoke the old token and insert the new one. This is before the transaction rather than after commit, as recommended above, so a refresh that fails to sign, or is refused, leaves the presented token usable. A concurrent refresh that loses the race has signed for nothing and gets the same `invalid_grant` as before.

**Measured 2026-12-25** (scale run 51760736866, 1M users, 4 vCPU hosted runner): the paced refresh has a p95 of 41 ms, the burst of 50 chains 763 ms against its limit of 2,000; a second run (51772758060) has 10.2 ms and 574 ms. The scenario has no earlier burst figure on that dataset and no closed loop, so neither says whether the sustained throughput rose by the 1.5x of the second criterion. Both criteria stay open. ES256 keys stay a product decision.

## Related
TST-030, OAU-041 (reads on the transaction's connection), DAT-022 (refresh-token table size).
