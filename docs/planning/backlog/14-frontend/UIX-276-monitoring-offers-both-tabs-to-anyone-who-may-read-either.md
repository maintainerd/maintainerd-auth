# UIX-276: Monitoring shows both tabs to anyone who may read either log, and opens Sign-in Logs by default for an admin who may only read the audit log

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-AUD-22 and C-AUD-23) |
| Mode | Both |
| Component | `web/console/src/pages/monitoring/MonitoringPage.tsx` (`TABS` is not filtered by permission), `web/console/src/lib/access.ts` (`/monitoring`: `auth_event:read` or `audit:read`) |
| Standard | UIX-009 / UIX-233; the Events page already filters its tabs by permission |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The route is open to `auth_event:read` or `audit:read`, but the page always renders both tabs and defaults to Sign-in Logs. An `auth_event:read` admin is offered an Audit Log tab that ends in a 403; an `audit:read` admin lands on a Sign-in Logs tab that ends in a 403, and must know to click the other tab.

## Evidence
- Case C-AUD-22: an `auth_event:read`-only admin sees the "Audit Log" tab.
- Case C-AUD-23: an `audit:read`-only admin opening `/monitoring` has "Sign-in Logs" selected and the audit tab not selected.

## Impact / failure scenario
A read-only operator lands on an error page on their first visit, and is offered a tab they cannot use.

## Recommended fix
Filter `TABS` with `useAccessContext`/`hasAnyPermission` as `EventsAndWebhooksPage` does, and default to the first permitted tab.

## Acceptance criteria
- [ ] Each tab is offered only to a role that can read it, and the default is a permitted tab.
- [ ] Cases C-AUD-22 and C-AUD-23 pass without `knownBug`.

## Tests to add
- Console: a page test as in `EventsAndWebhooksPage.test.tsx`.
- Remove the `knownBug('UIX-276', …)` lines from C-AUD-22 and C-AUD-23.
