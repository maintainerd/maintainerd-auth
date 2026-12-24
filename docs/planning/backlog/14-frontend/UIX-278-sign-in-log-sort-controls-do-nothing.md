# UIX-278: The sign-in log shows a sort arrow and sends sort parameters, but the server ignores them: "ascending" still lists newest first

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-MON-09) |
| Mode | Both |
| Component | `web/console/src/pages/log-monitoring/components/AuthEventListing.tsx` (`DEFAULT_SORT = created_at asc`, sortable column headers), `internal/authevent/repository_event.go` (no caller-chosen ORDER BY, DAT-011) |
| Standard | A control does what it says |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
DAT-011 removed the caller-chosen order on purpose (stable pages), but the console still declares `created_at asc` as the default sort, shows the arrow on Timestamp, and offers sorting on Event, Severity, Result and IP. The list is always newest first, so the arrow contradicts the order, and the headers do nothing.

## Evidence
- Case C-MON-09: the list is requested with `sort_by=created_at&sort_order=asc`; the rows come back newest first (descending).

## Impact / failure scenario
The Timestamp header claims ascending while the newest event is on top; clicking any header changes the arrow and nothing else.

## Recommended fix
Make the sign-in log columns unsortable and the default `created_at desc` (matching the server), or support the server-side order for the columns that can be indexed.

## Acceptance criteria
- [ ] The arrow matches the order shown, and headers that cannot sort are not buttons.
- [ ] Case C-MON-09 passes without `knownBug`.

## Tests to add
- Console: a listing test with `enableSorting: false`.
- Remove the `knownBug('UIX-278', …)` line from C-MON-09.
