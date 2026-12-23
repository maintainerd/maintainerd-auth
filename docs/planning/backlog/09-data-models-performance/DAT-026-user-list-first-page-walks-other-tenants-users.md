# DAT-026: The user list's first page is not kept inside the tenant: its count and its page walk the other tenants' users, about 1.1 s at 1.1M users

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Scalability |
| Severity | Medium |
| Confidence | Confirmed (EXPLAIN ANALYZE at 1.1M users; regression test fails on the old schema, and on the 2026-12-19 query before a vacuum) |
| Mode | Both |
| Component | `internal/user/repository_user.go` (`scopeUsers`, `pageUsers`, `cappedCountQuery`), `internal/platform/database/migration/029_create_users_table.go` (`idx_users_created_at`, `idx_users_live_id`) |
| Standard | Tenant-leading indexes for tenant-scoped lists |
| Found | TST-030 scale run (PR #160), 2026-12-19 |

## Summary
`GET /users` scopes a tenant's users with `users.user_id IN (SELECT user_id FROM user_identities WHERE tenant_id = ?)`. Nothing on `users` itself names the tenant, and the two indexes the list relies on start with a column shared by every tenant:
- `idx_users_live_id (user_id) WHERE deleted_at IS NULL`. The capped count is a Merge Semi Join over it, starting at the smallest `user_id` in the table. A tenant whose users have higher ids walks every other tenant's lower ids before its first match.
- `idx_users_created_at (created_at, user_id)`. The page is a Nested Loop over it, newest first. A tenant whose users are older than another tenant's walks every newer user of every tenant before its first row.

The deep keyset page in TST-030 was cheap because its cursor sits among the tenant's own rows.

## Evidence
- On `main`: `repository_user.go:401` (`query.Where("users.user_id IN (?)", ids)`, the only tenant predicate), `:438` (`CountCapped`), `:451` (`ORDER BY users.created_at DESC, users.user_id DESC`). Migration `029_create_users_table.go:87` and `:90` define the two indexes.
- TST-030 (PR #160, `docs/operations/load-testing.md` §8) reported: first page p95 20 ms at 100k users and 1,354 ms at 1M users, "0.6–1.2 s" per first page, while the deep keyset page took 12 ms.
- Reproduced on Postgres 17 with `tests/load/scale/seed.sql` (from #160): 1,000,000 users in tenant 1, then 100,000 in tenant 2 (higher ids), each with an identity and a default profile. For the page case, tenant 2's `created_at` was moved 400 days back, as for a tenant whose users signed up before the big tenant grew. `EXPLAIN (ANALYZE, BUFFERS)` of the exact SQL the repository sends, `limit=50`:

  | Statement, tenant 2 | Before (main) | After |
  |---|---|---|
  | Capped count | Merge Semi Join; `Index Only Scan using idx_users_live_id` read **1,010,002** rows to find 10,001 of tenant 2: **121–126 ms** | `Index Only Scan using idx_users_live_id`, `Index Cond: (tenant_id = 2)`, 10,001 rows: **4.2 ms** |
  | Page of 51 | Nested Loop Semi Join; `Index Scan Backward using idx_users_created_at` read **1,000,052** rows: **1,014 ms** | `Index Scan Backward using idx_users_created_at`, `Index Cond: (tenant_id = 2)`, 51 rows: **0.17 ms** |
  | Page, `created_at` interleaved with tenant 1 (as the seed lays it out) | 81 rows read: 0.18 ms | 51 rows: 0.18 ms |

  Tenant 1 (the big tenant, lowest ids, newest users) was already fast before: 4.1 ms count, 0.23 ms page. It is the same after: 4.7 ms, 0.17 ms.
- Bind values are not the cause. pgx caches prepared statements, so Postgres may switch to a generic plan. With `plan_cache_mode = force_generic_plan`, tenant 1's count kept its merge plan (3.9 ms) and its page kept the backward index walk under a parallel Gather Merge (7.5 ms).

**What TST-030 measured.** TST-030's first-page p95 of 1.35 s comes from two things:
- **Plan shape.** The plan above costs about 1.1 s for a tenant laid out behind another one, which matches the 0.6–1.2 s it reported. The exact tenant and id layout of that run was not available here, so how much of the 1.35 s is plan shape is not proven.
- **Contention.** In `auth_load.js` the user list runs in the same iteration as the auth-event list, while the deep page is probed later on its own. The auth-event list's exact count is DAT-025. With the old server at 10 iterations a second, the user list went from p95 10 ms to 41 ms (max 158 ms), and back to 10 ms with DAT-025 (DAT-025, "Before / after").

## Impact
Every admin opening a tenant's user list pays for the other tenants. The shared end-user tenant (owner decision 3) can hold 10M users, so any smaller tenant whose users are older, or whose ids are higher, waits seconds per page load and per return to page 1. That includes every tenant created after it, for the count. The cost grows with the whole table, not with the tenant.

## Root cause
Tenant membership is decided through identities (IDP-004), so the list scoped users only through the `user_identities` semi-join. The planner can only start `users` from a global index, and it cannot know that one tenant's ids or dates sort behind another's.

## Recommended fix
- Add `users.tenant_id = ?` beside the semi-join. It changes no result: `fk_user_identities_user` ties an identity's `(tenant_id, user_id)` to its user's (migration 030), so a user with an identity in tenant T has `users.tenant_id = T`.
- Lead both list indexes with `tenant_id`: `idx_users_created_at (tenant_id, created_at, user_id)` and `idx_users_live_id (tenant_id, user_id) WHERE deleted_at IS NULL`. The index count does not grow. While pre-release, edit migration 029 in place (`docs/contributing/database-migrations.md`).

## Acceptance criteria
- [x] The capped count, the first page and the keyset page after it read at most `CountCap + 1 + limit` rows, with no sequential scan, for a tenant whose users sort behind another tenant's in both id and date.
- [x] The result is unchanged: same users, same order, same totals.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | First page, count and keyset page stay inside the tenant (EXPLAIN ANALYZE, rows read incl. filtered) | integration | ✅ `TestUserList_FirstPageIsBounded` |
| 2 | The tenant predicate is in the list SQL | unit | ✅ `TestUserRepository_FindPaginated/with_tenant_filter` |
| 3 | Test 1 freshly loaded (autovacuum off, no visibility map) and after a VACUUM; the plan is logged on failure | integration | ✅ `TestUserList_FirstPageIsBounded/fresh`, `/vacuumed` |
| 4 | A text filter keeps the unordered capped count; the identity is probed per user | unit | ✅ `TestUserRepository_FindPaginated/with_tenant_filter_and_search` |

## Related
DAT-024 (its open "page 1 within 200 ms on the TST-030 dataset" is measured here at 1.1M users; 10M is still not run), DAT-025 (the contention half of the TST-030 number), DAT-011, IDP-004 (membership through identities), TST-030.

## Fix 2026-12-19

**Query.** `scopeUsers` (`internal/user/repository_user.go`) adds `users.tenant_id = ?` when the list is scoped by tenant. The semi-join on `user_identities` stays, so the membership rule is unchanged. The deleted listing already filtered on `users.tenant_id` and is unchanged. Both callers of `FindPaginated` (`userService.Get` and `userService.ListMembershipCandidates`) set `TenantID`.

**Indexes** (migration 029, edited in place):
- `idx_users_created_at` is `(tenant_id, created_at, user_id)`. It serves the default order and the keyset cursor: `Index Cond: ((tenant_id = 2) AND (ROW(created_at, user_id) < ROW(…)))`.
- `idx_users_live_id` is `(tenant_id, user_id) WHERE deleted_at IS NULL`, so the capped count stays index-only.
- The names are kept: `tests/load/explain_test.go` and the docs refer to them.
- Every key column is immutable, so DAT-023's HOT login updates are unaffected.

**Tests.** `TestUserList_FirstPageIsBounded` seeds 150,000 users in one tenant, then 100,000 in another with the older dates. It EXPLAIN ANALYZEs the capped count, the page and both again after the cursor. It fails on `main` (the count walked 160,002 rows, the page 86,485) and passes here (10,001 and 51). `rowsRead` counts rows a node's filter dropped, so a scan that filters away another tenant fails it.

**Not run here.**
- The load tier (`tests/load/explain_test.go`, 1M users over four tenants) was not run. Its index names are unchanged.
- The TST-030 job itself was not run (no k6 here). Its next run on `main` is the check for the 1.35 s.
- 10M users.

## Fix 2026-12-23: the bounded plan by construction

**What failed.** In CI (Postgres 17, fresh database, `-p 1`) `TestUserList_FirstPageIsBounded` failed on the capped count, before and after the cursor: `"160002" is not less than or equal to "10051"`. It passed locally. The 2026-12-19 fix added `users.tenant_id = ?` but kept the `IN (SELECT user_id FROM user_identities WHERE tenant_id = ?)` semi-join. That left both the join strategy and the users index to the planner. The bounded plan it picked locally was only one of two plans with close costs.

**Root cause.** The deciding input is the visibility map. Locally, autovacuum woke up during the 40 s seed and marked `user_identities` all-visible, so `ANALYZE` stored `relallvisible = relpages`. An index-only scan on the two-column `(tenant_id, user_id)` indexes was then costed cheap, and the planner picked them (Merge Semi Join, both sides `Index Cond: (tenant_id = 2)`, 10,001 rows each). In CI the test finished before autovacuum ran, so `relallvisible` was 0. An index-only scan then costs as much as a plain index scan, and the narrower single-column indexes that give the same `user_id` order won: `users_pkey` and `idx_user_identities_user_id`, with `tenant_id = 2` as a Filter. The planner costs a LIMIT over a filtered scan as if the tenant's rows were spread evenly over `user_id`. It has no cross-column statistics, so it cannot know that the tenant's ids all sit above the other tenant's. It therefore expected to stop after about 10,001 / 0.4 rows, and in fact read the other tenant's 150,001 rows on each side first. `ANALYZE` does not prevent this: it only records `relallvisible`, which only VACUUM raises. A production table loaded in bulk, or one autovacuum has not caught up with, is in the same state.

Reproduced with `TestUserList_FirstPageIsBounded/fresh` on the 2026-12-19 query (`ALTER TABLE users, user_identities SET (autovacuum_enabled = off)` before the seed), every run:

```
Aggregate  (actual rows=1)
  ->  Limit  (actual rows=10001)
        ->  Merge Semi Join  (cost=1.09..28545.25 rows=39451) (actual rows=10001)
              Merge Cond: (users.user_id = user_identities.user_id)
              ->  Index Scan using users_pkey on users  (cost=0.42..15721.70 rows=99759) (actual rows=10001)
                    Filter: ((deleted_at IS NULL) AND (tenant_id = 2))
                    Rows Removed by Filter: 150001
              ->  Index Scan using idx_user_identities_user_id on user_identities  (cost=0.42..11934.45 rows=98867) (actual rows=10001)
                    Filter: (tenant_id = 2)
                    Rows Removed by Filter: 150001
```

On the same data after a VACUUM it chose `Index Only Scan using idx_users_live_id` and `idx_user_identities_tenant_user`, both `Index Cond: (tenant_id = 2)` (10,001 rows, 11.9 ms). Without the visibility map (`relallvisible` zeroed in a rolled-back transaction), the IN form with the count ordered by `created_at` turned into a parallel Gather Merge over a Nested Loop Semi Join. Its leader and two workers overshot the cap to 10,752 rows. A hash semi-join, which reads the whole tenant's identities, also stays open to it.

**Fix** (`internal/user/repository_user.go`). Neither part is a planner setting. Each removes the plans that could walk outside the tenant:
- **Identity scope: `JOIN LATERAL (SELECT 1 FROM user_identities WHERE user_identities.tenant_id = users.tenant_id AND user_identities.user_id = users.user_id LIMIT 1) AS tenant_identity ON TRUE`** (`identityInTenant`) replaces the IN semi-join. `LIMIT 1` keeps one row per user however many identities it holds, so the rows and the plain `count(*)` are unchanged. A subquery with a LIMIT is never pulled up into a join, and a lateral reference can only be a parameterized nested loop. The identity side is therefore always a probe of one user's identities (`Index Cond: ((tenant_id = users.tenant_id) AND (user_id = users.user_id))`), one row per loop. A merge or hash over the identities of every tenant is no longer an available plan.
- **Users side: the capped count is ordered like the default page,** `ORDER BY users.created_at DESC, users.user_id DESC` (`cappedCountQuery`). The count of the first 10,001 rows does not depend on their order, but the plan does. Only `idx_users_created_at (tenant_id, created_at, user_id)` gives that order for one tenant, with `tenant_id` as an Index Cond. Every other path (`users_pkey`, `idx_users_live_id`, a sequential scan) must read and sort every row it reaches before the LIMIT can stop it. Its cost then grows with the table, while the index walk's grows with the cap, so the bounded plan is the cheapest plan by a margin, not by a near tie. Unordered, `users_pkey` and a sequential scan with `tenant_id` as a filter were both still chosen without the visibility map. The page already had this order, which is why it stayed bounded in CI.
- The order applies to a tenant-scoped live listing without a text filter. With search or a username, email, phone or name filter, the matches are reached through their trigram indexes (DAT-024), and that count stays unordered. The deleted listing and the client filter are unchanged: the client filter keeps its IN subquery, now beside the lateral identity.
- **Identity scope kept.** Dropping it would need proof that every live user holds an identity in its tenant. That was not proven: no constraint enforces it, and the integration seed itself inserts users without one. The list must keep leaving them out.

**After**, `TestUserList_FirstPageIsBounded`, tenant 2 (100,001 users) behind tenant 1 (150,001), `limit=50`:

| Statement | Fresh (no visibility map) | Vacuumed |
|---|---|---|
| Capped count | Nested Loop; `Index Scan Backward using idx_users_created_at`, `Index Cond: (tenant_id = 2)`, 10,001 rows; inner `Limit` > `Index Only Scan using idx_user_identities_tenant_user`, 1 row × 10,001 loops: **19.1 ms** | same plan, `Heap Fetches: 0`: **16.2 ms** |
| Page of 51 | same shape, 51 rows: **1.06 ms** | **0.16 ms** |
| Count after the cursor | as the capped count: **18.1 ms** | **16.1 ms** |
| Page after the cursor | `Index Cond: ((tenant_id = 2) AND (ROW(created_at, user_id) < ROW(…)))`, 51 rows: **0.19 ms** | **0.16 ms** |

The capped count costs about 16–19 ms here, against 11.9 ms for the lucky index-only merge. That is the price of reading the 10,001 heap rows behind `idx_users_created_at` (it is not partial on `deleted_at`) in exchange for a plan that cannot leave the tenant. The cost is bounded by the cap, not by the table.

**Tests.**
- `TestUserList_FirstPageIsBounded` turns autovacuum off for `users` and `user_identities` before seeding. It checks the four plans freshly loaded (`/fresh`, the CI state), then after `VACUUM (ANALYZE)` (`/vacuumed`).
- On an assertion failure it logs the statement's `EXPLAIN (ANALYZE, BUFFERS)`, so the next regression can be read from the CI log.
- `/fresh` fails on the 2026-12-19 query (160,002 rows) on every run and passes here.
- Verified on `postgres:17-alpine`: `go test -tags integration -p 1 -count=3 -race ./tests/integration/repository/...` passed, and `go test ./internal/user/` passed.
- `tests/load/explain_test.go`: the small tenant's "with total" case also accepts `idx_users_created_at`, which the count now walks. Not run here (1M-user load tier).

**Not done.**
- `idx_users_live_id` no longer serves the default capped count. It is kept, because other counts with a status or role filter can still use it. Its comment in migration 029 still describes the old merge.
