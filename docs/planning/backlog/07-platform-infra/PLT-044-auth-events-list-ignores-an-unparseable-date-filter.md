# PLT-044: GET /auth-events answers 200 with the unfiltered list when `date_from` or `date_to` cannot be parsed

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-MON-05) |
| Mode | Both |
| Component | `internal/authevent/handler_event.go` (`repositoryFilterFromRequest`, the two `time.Parse(time.RFC3339, …)` blocks) |
| Standard | A filter the caller sends is applied or refused, never dropped silently |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The handler parses `date_from` and `date_to` with `time.Parse` and, on an error, simply does not set the bound. `?date_from=yesterday` therefore returns every event, and so does the export (`/auth-events/export`), which reuses the same parser.

## Evidence
- Case C-MON-05: `GET /auth-events?ip_address=<ip>&date_from=yesterday` and `…&date_to=yesterday` answer 200 with the whole list.
- The other filters of the same handler (`category`, `severity`, `result`, `event_type` length) answer 400 with a message; the dates do not, because `AuthEventFilterDTO.Validate` does not check them.

## Impact / failure scenario
A script that builds a date range with the wrong format gets the full log and may export it, believing it holds one day. For an audit export that is more data than asked for, and nothing says so.

## Recommended fix
Validate `date_from` and `date_to` as RFC 3339 in `AuthEventFilterDTO.Validate` (and refuse `date_from` after `date_to`), so the handler answers 400 `Validation failed` with the field name.

## Acceptance criteria
- [ ] An unparseable date answers 400 on the list, the export and the count.
- [ ] Case C-MON-05 passes without `knownBug`.

## Tests to add
- Go: validation tests for both fields and the inverted range.
- Remove the `knownBug('PLT-044', …)` line from C-MON-05.
