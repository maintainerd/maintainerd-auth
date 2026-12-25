# DAT-022: The refresh-token table keeps every rotated token for 7 days, so at 10M users it holds hundreds of millions of rows

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Scalability |
| Severity | High |
| Confidence | Confirmed (traced in code; row counts are an estimate) |
| Mode | Both |
| Component | `internal/platform/database/migration/062_create_oauth_refresh_tokens_table.go`, `internal/oauth/repository_refresh_token.go` (`RevokeByID`, `DeleteExpired`), `internal/oauth/cleanup_runner.go` |
| Standard | Bounded growth of hot tables; RFC 9700 §4.14.2 (refresh token rotation) |
| Found | 10M-user scale review 2026-12-09 |

## Summary
Every refresh inserts a new row and marks the old one revoked (`RevokeByID`). The cleanup runner deletes rows only once `expires_at` has passed, and `RefreshTokenTTL` is 7 days (`internal/platform/jwt/jwt.go:30`). So every rotated-out token stays in the table for up to 7 days. With 15-minute access tokens, an active user rotates about 4 times an hour.

## Evidence
- `repository_refresh_token.go:73-84`: rotation is an UPDATE to `is_revoked = true, revoked_at = now`, not a delete.
- `repository_refresh_token.go:158-163`: `DeleteExpired` deletes on `expires_at < before` only.
- `062_…:83-91`: 8 secondary indexes on the table, two of them redundant:
  - `idx_oauth_refresh_revoked` indexes a boolean (`is_revoked`), which no query can use selectively;
  - `idx_oauth_refresh_user_client` and `idx_oauth_refresh_tokens_active` cover the same columns `(user_id, client_id)`, one of them partial.

## Impact / failure scenario
Estimate for 10M registered users with 1M active for 8 hours a day:
- about 32M rotations a day, each one an INSERT plus an UPDATE;
- about 220M rows held at steady state, each row written into 8 indexes;
- roughly 100 GB or more of table and index, plus the vacuum and WAL load of 32M dead rows a day.

Nothing fails at first. Refresh latency, backup size, restore time and replica lag grow until a refresh storm (for example, every client reconnecting after a deploy) saturates the database.

## Root cause
Rotated tokens are kept for the whole refresh lifetime so a replayed token can still be recognised. But row retention is tied to the token's lifetime, not to how long that recognition is actually needed.

## Recommended fix
Pick one, by measurement:
1. **Prune rotated rows early.** Delete revoked rows once `revoked_at` is older than a reuse-detection window (for example 24 h, configurable), in the existing batched purge. Keep only the newest row of each live family. Before shortening it, confirm how the refresh grant treats a rotated-out token: today only the auth-code replay path calls `RevokeByFamily` (`service_token_code_index.go:110`).
2. **One row per family.** Store the current token hash and the previous hash on one row per family. Rotation then updates that row in place, and a replay of the previous hash revokes the family.
3. **Partition by day** on `created_at` and drop old partitions, as `auth_events` does.

In every case, drop `idx_oauth_refresh_revoked` and the duplicate of `(user_id, client_id)`.

## Acceptance criteria
- At steady state, rows held stay proportional to live sessions, not to rotations in the last 7 days.
- Replaying a rotated-out token still fails, and inside the detection window it still revokes the family.
- `TestIndexHygiene` passes with the two redundant indexes gone.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Purge removes revoked rows past the window and keeps the live row of each family | integration | ✅ `TestRefreshPurge_RevokedRowsPastTheReuseWindow` |
| 2 | Replay of a rotated token inside the window revokes the family; outside it is `invalid_grant` | integration | ✅ `TestRefreshRetention_ReplayWindowAndPurge` |
| 3 | Row count after N rotations of one session stays bounded (TST-030 measures it at scale) | integration | ✅ `TestRefreshRetention_RowsStayBoundedOverRotations` |

## Related
DAT-008 (batched purge), DAT-014 (index hygiene), OAU-016 (rotation race), TST-030 (10M-user scale test).

## Priority
Queued after the current wave (owner, 2026-12-09).

## Fix 2026-12-17

Option 1, the smallest: prune revoked rows after a reuse-detection window.

**Replay finding (traced before the change).** The refresh grant (`service_token.go`, refresh path) treats a presented revoked token as reuse: it logs a critical `token_reuse` event and calls `RevokeByFamily`, then returns `invalid_grant`. The one exception is the per-client grace interval (`refresh_token_reuse_interval_seconds`, default 10s), where it returns `invalid_grant` without revoking the family. Replay detection therefore needs the old row. Once the row is deleted, `FindByTokenHash` returns nil and the grant answers `invalid_grant` ("the refresh token is invalid") **without** revoking the family. The live token of that family keeps working.

**What changed**
- `OAuthRefreshTokenRepository.DeleteRevokedBefore` deletes `is_revoked = true AND revoked_at < cutoff` through `database.DeleteInBatches`. An unrevoked row never matches, and rotation leaves the newest row of a live family unrevoked, so it stays.
- The existing `oauth_refresh_tokens` purge in `oauth/cleanup_runner.go` runs it after `DeleteExpired`, at `now - REFRESH_TOKEN_REUSE_WINDOW`. `ExpiredRowPurges` takes the window; zero falls back to the default, never "delete at once".
- `REFRESH_TOKEN_REUSE_WINDOW` (`config.RefreshTokenReuseWindow`, default 24h, minimum 1h so it stays above any grace interval); documented in `docs/contributing/environment-variables.md`.
- Migration `062_*` edited in place: dropped `idx_oauth_refresh_revoked` and the partial `idx_oauth_refresh_tokens_active`, and kept the plain `idx_oauth_refresh_user_client (user_id, client_id)`. Every query does filter `is_revoked = false`, but `TestIndexHygiene` (DAT-015) needs a non-partial index leading `user_id` for the `(tenant_id, user_id)` foreign key's cascade check, which the partial index cannot serve. `tests/load/explain_test.go` now expects `idx_oauth_refresh_user_client`.

**Documented limit.** A replay outside the window gets `invalid_grant` and does not revoke the family.

**Tests.** `TestParseRefreshTokenReuseWindow` (config); `TestRefreshTokenRepo_DeleteRevokedBefore_Predicate`, `TestExpiredRowPurges_RefreshPurgeUsesReuseWindow`, `TestExpiredRowPurges_RefreshPurgeStopsOnExpiredDeleteError` (oauth); integration `TestRefreshPurge_RevokedRowsPastTheReuseWindow` and `TestRefreshRetention_ReplayWindowAndPurge` (written, not run: no Docker in the authoring environment).

**Left open.** Test 3 (row count bounded after N rotations at scale) belongs to TST-030. The integration tests need a CI run.

## Fix 2026-12-25
The two integration tests that were written without a database now run and pass on Postgres 16. Test 3 is added: over four days of three rotations each, a family holds one day of rotated tokens and the live one, never more. The size of the table at 10M users stays with TST-030.
