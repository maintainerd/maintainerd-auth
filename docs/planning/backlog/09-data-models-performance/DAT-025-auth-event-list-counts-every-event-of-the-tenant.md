# DAT-025: The admin auth-event list counts every event of the tenant on each call: seconds at 5M events

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Scalability |
| Severity | High |
| Confidence | Confirmed (measured at 1.1M users and 5M events) |
| Mode | Both |
| Component | `internal/authevent/repository_event.go` (`FindPaginated`), `internal/platform/database/base_repository.go` (`PaginateQuery`, `CountTotal`) |
| Standard | Capped or estimated totals on unbounded tables (the DAT-024 pattern) |
| Found | TST-030 scale run (PR #160), 2026-12-19 |

## Summary
`GET /api/v1/auth-events` returns `total` and `total_pages` by default. Both list modes count them with an exact `SELECT count(*) FROM auth_events WHERE tenant_id = ?`: page mode through `PaginateQuery`, cursor mode through `CountTotal`. `auth_events` is append-only and kept for the tenant's retention period. Every list call therefore reads every event of the tenant across all monthly partitions, and the cost grows with retention × traffic. DAT-024 capped the users count at `database.CountCap` (10,000). The auth-event list kept the exact count.

## Evidence
- Page mode: `internal/authevent/repository_event.go:142` (on `main`) calls `database.PaginateQuery`, which counts through `countPages` → `CountTotal` → `query.Count(&total)` (`internal/platform/database/base_repository.go:336-341`, `:371`).
- Cursor mode: `repository_event.go:150` calls `database.CountTotal` directly.
- TST-030 (PR #160, `docs/operations/load-testing.md` §8): the auth-events list first page had p95 48 ms at 100k users and 4,076 ms at 1M users (5M events). There were hundreds of slow-query log lines for `SELECT count(*) FROM auth_events WHERE tenant_id = ?`. The list runs beside the login in `auth_load.js`, so it also inflated the login p95 at 1M (4.3 s).
- Reproduced here on Postgres 17 with `tests/load/scale/seed.sql` (from #160): 1,000,000 users and 5,000,000 events over 7 monthly partitions, plus 100,000 users in a second tenant. `shared_buffers` was 128 MB on a 4 vCPU / 15 GB VM:

  | | Plan | Execution |
  |---|---|---|
  | Exact count (before) | `Finalize Aggregate` ← `Gather` (2 workers) ← `Parallel Append` of a `Parallel Seq Scan` on each of the 7 partitions; 5,000,004 rows read | 340.6 ms |
  | Capped count (after) | `Aggregate` ← `Limit` (10,001) ← `Append` ← `Seq Scan` on the first partition only; the other 8 partitions never executed | 2.5 ms |
  | Page of 50 (unchanged) | `Limit` ← `Incremental Sort` ← `Append` of `Index Scan` on each partition's `(tenant_id, created_at)` index | 0.17 ms |

## Impact
Every open of the console's log page, and every page turn in it, does a full scan of the tenant's audit history. Each scan uses three cores (a parallel plan). At ten list calls a second the database saturates. Every other query then waits, including the user list and login: see the load numbers in the fix. Retention makes this worse over time with no change in traffic.

## Recommended fix
Count with `database.CountCapped`, as the user list does since DAT-024. Up to 10,000 events the total is exact. Past that, `total` is 10,000 and `total_is_estimate` is `true`. `include_total=false` still skips the count. The response shape stays the same: `total_is_estimate` appears only when set, as on `/users`. The console's shared `ResourceListing` and `DataTablePagination` already show "10,000+" for that flag.

## Acceptance criteria
- [x] The count reads at most `CountCap + 1` events, in page and cursor mode.
- [x] Totals up to the cap are exact. `include_total=false` still omits `total` and `total_pages`.
- [x] `total_is_estimate` reaches the JSON only when set. `docs/openapi.yaml` documents it, and the console type carries it.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Count is capped and reads at most the cap on Postgres (EXPLAIN ANALYZE) | integration | ✅ `TestAuthEventList_CountStopsAtTheCap` |
| 2 | Capped total and estimate in page and cursor mode; `include_total=false`; count error | unit | ✅ `TestAuthEventRepository_FindPaginated_CapsTheTotal` |
| 3 | Service and handler pass the estimate through; the JSON omits it when false | unit | ✅ `TestAuthEventService_FindPaginated`, `TestAuthEventHandler_GetAll_TotalIsEstimate` |

## Related
DAT-011 item 8 (exact count per page on auth events: closed by making the total optional with `include_total=false`, while the default kept counting exactly). DAT-024 (the same cap for users). DAT-026, TST-030.

## Fix 2026-12-19

**Repository.** `FindPaginated` counts with `database.CountCapped` before it adds the ORDER BY, so the capped subquery does not sort. Both modes share the count. Page mode cuts its OFFSET page in `pageAuthEvents`: the same `created_at DESC, auth_event_id DESC` order, `total_pages` from the capped total, and `TotalIsEstimate` set. Cursor mode sets `TotalIsEstimate` too. The keyset SQL now lists `tenant_id` after the cursor predicate, because the tenant scope is applied at execution. That does not change the result.

**Service, handler, docs, console.** `authEventService.FindPaginated` and `AuthEventHandler.GetAll` pass `TotalIsEstimate` on. `PaginatedResponseDTO` writes it as `total_is_estimate` only when set. `docs/openapi.yaml`: the list operation says the total stops at 10,000, and `PaginatedResponse` gains the optional `total_is_estimate`. `web/console/src/services/api/auth-events/types.ts`: `AuthEventListResponse.total_is_estimate?`. `useServerDataTable` already reads that field from any list response, so the log page shows "10,000+" with no component change.

**Before / after** at 1.1M users and 5M events (setup as in Evidence). The server was built from `main` (before) and from this branch (after), on the same database:

| `GET /auth-events?limit=50` | Before | After |
|---|---|---|
| Single call, warm | 132–166 ms, `total` 5,000,005 | 7–13 ms, `total` 10,000, `total_is_estimate: true` |
| Load, 6 iterations/s × 60 s (each a user list, then this list) | p50 139, p95 150 ms | p50 7, p95 8 ms |
| Load, 10 iterations/s × 60 s | p50 547, p95 1,376, max 1,665 ms | p50 7, p95 8, max 11 ms |

The load driver was a small constant-arrival script: the admin half of `auth_load.js`, without k6 and without the bcrypt logins. The TST-030 number (p95 4.1 s) was measured with the logins on a VM whose database (16 GiB) exceeded its RAM. The job's next run is the check at that size.

**Left open.**
- `GET /auth-events/count?event_type=` (`CountByEventType`) still counts one event type exactly over the tenant's whole history. The dashboard's `CountByEventTypeSince` counts exactly too, but only over the last 24 hours. Neither is on the list path.
- The CSV/JSON export (`Export`) goes through the same `FindPaginated`, so it also counts capped. It never used the total.
- No Playwright test of the log page footer. The "10,000+" rendering is the shared component that DAT-024 tested with Vitest.
