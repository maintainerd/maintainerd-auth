# DAT-027: The auth-event and audit-log lists run an exact COUNT on every page request: no cap and no `total_is_estimate`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-MON-06 and C-AUD-07 (the shape below the cap); the over-cap behaviour was not run, see Evidence) |
| Mode | Both |
| Component | `internal/authevent/repository_event.go` (`FindPaginated` page mode: `database.PaginateQuery` → `countPages` → `CountTotal`), `internal/auditlog/repository_management_audit_log.go` (`FindPaginated`: `database.CountTotal`), `internal/platform/database/base_repository.go` (`CountCapped` is used by the users list only) |
| Standard | DAT-024 (totals stop at `database.CountCap`, 10,000, and report `total_is_estimate`), DAT-011 (the auth-event list is the table that grows fastest) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
DAT-025 (PR #162) caps the auth-event list; what is left here is the management audit log, and the auth-event part is verified by C-MON-06 once DAT-025 lands.

DAT-024 capped the users list: `CountCapped` counts at most 10,001 rows and the response carries `total_is_estimate`. The console's pager already renders "10,000+" from that flag. The two log lists were left on the exact count: every page request of `GET /auth-events` and `GET /management-audit-log` runs `SELECT count(*)` over the tenant's whole log (filters included), and `total_is_estimate` is never sent. These are the tables that grow without bound (every sign-in, every admin write), so the page that opens Monitoring is the one whose cost grows with age.

## Evidence
- Code: `AuthEventRepository.FindPaginated` page mode uses `PaginateQuery` (exact count); `ManagementAuditLogRepository.FindPaginated` uses `CountTotal`. Only `user.repository_user.go:438` calls `CountCapped`.
- Cases C-MON-06 and C-AUD-07 pin the response below the cap: an exact `total`, no `total_is_estimate`, `include_total=false` drops the count.
- Not run: a list over 10,000 rows. The management API answers 429 after about 600 requests a minute, so a run cannot seed 10,001 events (C-MON-15 stays ⬜ until a seeding path exists, for example a Go integration test like `user_list_scale_test.go`).

## Impact / failure scenario
At millions of events a tenant's first page of Monitoring takes as long as a full index scan; the Monitoring page is opened by the people who are already investigating an incident.

## Recommended fix
Use `CountCapped` in both repositories, return `total_is_estimate` through the handlers' DTOs (the shared `PaginatedResponse` already carries it), and add the two lists to the scale test.

## Acceptance criteria
- [x] Past 10,000 matching rows the management audit log answers `total: 10000` with `total_is_estimate: true`, and the pager shows "10,000+" (the auth-event list is DAT-025).
- [x] Case C-MON-15 exists and passes.

## Tests to add
- Go integration: `TestAuthEventList_TotalIsExactWhenSmallAndCappedWhenLarge` and the audit equivalent, as for users.
- Playwright: C-MON-15 once a seeding path exists.

## Resolution 2026-12-23

The management audit log list counts through `database.CountCapped` and returns `total_is_estimate` past 10,000 (`TestManagementAuditLogList_TotalIsExactWhenSmallAndCappedWhenLarge`, handler and repository unit tests). Still open: the auth-event list (DAT-025) and case C-MON-15, which needs a seeding path for 10,001 events.

## Fix 2026-12-26

The auth-event list has been capped since DAT-025. Case C-MON-15 now runs as `TestAuthEvents_TotalStopsAtTheCap` (integration): 9,999 events answer the exact total, 10,001 answer 10,000 with `total_is_estimate`. The events are inserted into the table, as the API cannot make that many within its rate limit. The pager's "10,000+" is covered by `DataTablePagination.test.tsx`.
