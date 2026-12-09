# DAT-024: Admin user search and paging scan the whole tenant: a six-column OR of LIKE '%…%' over a join, and an exact COUNT on every page

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
| 1 | Search plan uses the trigram indexes (EXPLAIN check) | integration | ⬜ Todo |
| 2 | Keyset paging returns every row exactly once across pages | integration | ⬜ Todo |
| 3 | Console pager handles an estimated total | e2e | ⬜ Todo |

## Related
DAT-011 items 5 and 6 (trigram indexes, optional totals), TST-030.

## Priority
Queued after the current wave (owner, 2026-12-09).
