# DAT-023: Every login rewrites the users row through all of its indexes, because last_login_at is indexed

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Scalability |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/database/migration/029_create_users_table.go`, `internal/authn/service_login.go` (`updateLoginTimestamps`) |
| Standard | Postgres HOT updates (keep frequently updated columns out of indexes); hot/cold column split |
| Found | 10M-user scale review 2026-12-09 |

## Summary
`generateTokenResponseForSession` calls `updateLoginTimestamps` on every login (`service_login.go:679`), which sets `last_login_at` and increments `login_count` on `users`. `last_login_at` is indexed (`idx_users_last_login_at`, `029_…:92`). Postgres can do a cheap in-place (HOT) update only when no indexed column changes. So every login is a full update that writes a new entry into every index on `users`. That is about 17 indexes, including 3 trigram GIN indexes (`029_…:81-83`).

## Impact / failure scenario
With 10M users and a morning login peak, each login costs about 17 index writes instead of a single heap write. The `users` table and its GIN indexes bloat, autovacuum falls behind, and the reads every request makes on `users` slow down. This matters most for the shared end-user tenant (owner decision 3), where one tenant holds most users.

## Root cause
Hot, frequently written login counters live on the same row, and in the same indexes, as the cold identity data.

## Recommended fix
Smallest first:
1. Drop `idx_users_last_login_at` if no query needs it. Check the console's "last login" sort. If it is needed, serve it from option 2 instead.
2. Move `last_login_at` and `login_count` to a narrow `user_login_stats (tenant_id, user_id, last_login_at, login_count)` table, keyed like `users`. Index it only if a query needs it.
3. Set `fillfactor = 90` on `users` so HOT updates have room on the page.

## Acceptance criteria
- A login updates no column that any index on `users` covers. A test asserts the HOT ratio (`pg_stat_user_tables.n_tup_hot_upd`) on real Postgres.
- The console's last-login display and sort still work.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | 100 logins produce HOT updates only on `users` | integration | ✅ `TestLogin_UpdatesAreHOT` |
| 2 | Last-login value and sort unchanged in the users list | integration | ✅ value checked in `TestLogin_UpdatesAreHOT`; there is no last-login sort to keep |

## Related
DAT-011 (hot-path writes), DAT-014 (index hygiene), TST-030.

## Priority
Queued after the current wave (owner, 2026-12-09).

## Fix 2026-12-19

**Option taken: 1 plus 3.** Nothing reads `last_login_at` in a `WHERE` or `ORDER BY`. It is not in the sort allow-list (`allowedSortColumns`), and the console only types the field (`web/console/src/services/api/users/types.ts`); it neither shows nor sorts by it. So the narrow `user_login_stats` table (option 2) was not needed.

**What changed**
- `029_create_users_table.go` edited in place (migrations are create-only until v0.2.0): dropped `idx_users_last_login_at`; `CREATE TABLE users ... WITH (fillfactor = 90)` so a HOT update finds room on the page.
- `idx_users_created_at` is now `(created_at, user_id)` (DAT-024's keyset order). Neither column is touched by a login.

**Tests.** Integration `TestLogin_UpdatesAreHOT` (`tests/integration/repository/user_list_scale_test.go`): 100 `UpdateByID` calls with the exact login update (`last_login_at`, `login_count + 1`) give 100 `n_tup_upd` and 100 `n_tup_hot_upd` in `pg_stat_user_tables`, and the users list returns the new values. Run on Postgres 16 locally. With the old index added back, the same test saw 0 HOT updates of 100, so it does catch a regression. `TestIndexHygiene` passes.

**Left open.** The test was not run on Postgres 17 or in CI (no Docker here). The HOT ratio at 10M rows (page fill, autovacuum) is not measured; TST-030 owns that.

