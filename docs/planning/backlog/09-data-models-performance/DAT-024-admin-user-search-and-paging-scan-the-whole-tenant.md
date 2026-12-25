# DAT-024: Admin user search and paging scan the whole tenant: a six-column OR of LIKE '%…%' over a join, and an exact COUNT on every page

| Field | Value |
|---|---|
| Status | 🟨 Partial (search, totals and keyset done; the 200 ms target at the 10M TST-030 scale and a browser e2e of the pager are not run) |
| Type | Performance · Scalability |
| Severity | Medium |
| Confidence | Confirmed (traced in code; timings not measured at scale) |
| Mode | Both |
| Component | `internal/user/repository_user.go` (`FindPaginated`), `internal/platform/database` (`PaginateQuery`) |
| Standard | Keyset pagination; index-backed search; estimated totals for large sets |
| Found | 10M-user scale review 2026-12-09 |

## Summary
The console's user search (`repository_user.go:384-391`) left-joins `profiles` and matches `LOWER(username) LIKE ? OR LOWER(email) LIKE ? OR phone LIKE ? OR LOWER(first_name) LIKE ? OR LOWER(last_name) LIKE ? OR LOWER(display_name) LIKE ?`, each with a `%term%` pattern. The `users` columns have trigram indexes, but the OR across a joined table usually stops the planner from using them, and `profiles` has none. Each page is offset-paged with an exact total (`PaginateQuery`).

## Impact / failure scenario
The shared end-user tenant (owner decision 3) can hold 10M users. When an admin types into the users search, or pages deep, the tenant's whole `users` and `profiles` sets are scanned and counted. That takes seconds per keystroke and competes with login traffic for I/O. End-user sign-in is not affected.

## Root cause
The list was built for small tenants: one generic OR search and offset paging with exact totals.

## Recommended fix
- **Search:** run the users match and the profiles match as two index-backed queries joined by `UNION`, or use a single search column with one trigram index. Add trigram indexes on the profile name columns, or drop name search from the OR.
- **Totals:** past a threshold (for example 10,000 rows), return an estimate (`reltuples` or a capped `COUNT … LIMIT`). Report `total_is_estimate` so the console can show "10,000+".
- **Paging:** keyset pagination on `(created_at, user_id)` for deep pages. The auth-event list already does this (DAT-011 item 7).

## Acceptance criteria
- `EXPLAIN` of a search on a 10M-user tenant uses index scans, with no sequential scan on `users` or `profiles`.
- Page 1 and a deep page each return within 200 ms on the TST-030 dataset.
- The console shows an estimated total without breaking its pager.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Search plan uses the trigram indexes (EXPLAIN check) | integration | ✅ `TestUserList_SearchPlansUseNoSeqScan` |
| 2 | Keyset paging returns every row exactly once across pages | integration | ✅ `TestUserList_PagingReturnsEveryRowOnce` |
| 3 | Console pager handles an estimated total | e2e | 🟨 Vitest only (`DataTablePagination.test.tsx`, `ResourceListing.test.tsx`, `useServerDataTable.test.tsx`); no Playwright test |

## Related
DAT-011 items 5 and 6 (trigram indexes, optional totals), TST-030.

## Priority
Queued after the current wave (owner, 2026-12-09).

## Fix 2026-12-19

**Search.** `FindPaginated` no longer LEFT JOINs `profiles` under a six-column OR. The match is `users.user_id = ANY (ARRAY(<one single-column SELECT per column>, UNIONed))` (`matchedUserIDs`): username, email and phone on `users`; first, last and display name on the default profile. Each branch uses its own partial trigram index. Findings from the plans:
- An OR of the three `users` columns could not use the partial trigram indexes (it fell back to `idx_users_tenant_status`); only separate branches can.
- Phone is now matched as `lower(phone)`, which is what `idx_users_phone_trgm` indexes. The old `users.phone LIKE` could not use it.
- `IN (<union>)` left the outer `users` as a hash join over a sequential scan: the planner's estimate for a trigram `LIKE` is about 0.16% of the table per branch, which is too high to pick key lookups. `= ANY (ARRAY(...))` makes the outer an index scan on `users`.
- The `profiles` trigram indexes already existed (`idx_profiles_*_trgm`); no new index was needed.
- The `fullname` filter uses the same shape over the three profile columns.

**Totals.** `database.CountCapped` counts `SELECT count(*) FROM (SELECT 1 ... LIMIT 10001)`. Up to `database.CountCap` (10,000) the total is exact. Past it, `total` is 10,000, `total_is_estimate` is `true`, and `total_pages` follows. `include_total=false` still omits both. The response gains `total_is_estimate` and `next_cursor`, each only when set, so existing clients see the same JSON. The cap is a constant, marked `shortcut:` in the code.

**Keyset paging.** `GET /users?cursor=<next_cursor>` continues after the last row in the default order (newest first), ignoring `page`. The order gains a `user_id DESC` tie-break, so every order is total and no row repeats or is skipped. `next_cursor` appears only in the default order (no `sort_by`, or `created_at` desc). A cursor with another sort order, or one that does not decode, is a 400. `idx_users_created_at` is now `(created_at, user_id)` so the keyset walk is index-ordered. `page` and `limit` work as before.

**Console.** `DataTablePagination` shows "1-10 of 10,000+ results" when `total_is_estimate` is set. `useServerDataTable` returns `rowCount` and `totalIsEstimate`, and `ResourceListing` passes them on (it passed neither before, so the footer counted only the rows on the page). The pager stays page-numbered; it does not use `next_cursor`.

**Plans** on a seeded 150,000-user tenant, search for a rare term, page of 10 (Postgres 16):

| | Plan | Time |
|---|---|---|
| Before | `Index Scan Backward` over `idx_users_created_at`, 60,883 rows read and each probed against `profiles` | 110.8 ms |
| After | six Bitmap Index Scans on the trigram indexes, then `Index Scan` on `users`; no sequential scan | 0.8 ms |

**Tests.** Integration (`tests/integration/repository/user_list_scale_test.go`): `TestUserList_SearchPlansUseNoSeqScan` (EXPLAIN of the count, page and profile preload for username, email, name and phone searches and the `fullname` filter: no `Seq Scan` on `users` or `profiles`), `TestUserList_TotalIsExactWhenSmallAndCappedWhenLarge`, `TestUserList_PagingReturnsEveryRowOnce` (offset and keyset, with ties on `created_at`). Unit: `TestMatchedUserIDs`, `TestUserCursor_RoundTrip`, `TestUserRepository_FindPaginated_Keyset`, `TestCountCapped`, the handler and service pass-through tests, and the JSON shape test. Vitest: `DataTablePagination.test.tsx`, plus cases in `ResourceListing.test.tsx` and `useServerDataTable.test.tsx`. Changed-line coverage: Go 96.7% (119 of 123), console 100% (8 of 8).

**Left open.**
- The 200 ms goal on the 10M-user TST-030 dataset is not measured; the plans above are at 150,000 rows. Test 3 is Vitest, not Playwright.
- A very broad term (for example "a") builds an id array as large as its matches. The old query scanned the whole tenant, so this is no worse; the code carries a `shortcut:` note.
- The gRPC list (`handler_user_grpc.go`) shares the service, so its total is also capped at 10,000, but `PageMetadata` has no estimate flag yet.
- The integration tests were run on Postgres 16 locally, not on 17 or in CI.

## Measured 2026-12-25
At 1M users on a hosted runner (scale run 51760736866) the first page has a p95 of 38 ms and a deep page 41 ms, inside the 200 ms target. The target names the 10M dataset, which was not run.
