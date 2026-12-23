# UIX-279: The Export menu opens `/auth-events/export` on the console origin, so it shows the app's not-found page instead of downloading the file

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-MON-13) |
| Mode | Both |
| Component | `web/console/src/pages/log-monitoring/components/AuthEventListing.tsx` (`buildExportUrl` uses `API_ENDPOINTS.AUTH_EVENTS` without the API base) |
| Standard | An export control exports |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
`buildExportUrl` returns `/auth-events/export?…` (no `/api/v1`) and `window.open`s it, so the browser requests the console's own route. The SPA answers 200 with its HTML shell and its router shows a blank/not-found page. The API route works when called properly (`GET /api/v1/auth-events/export?format=csv` answers `text/csv`, C-MON-12), and it needs the session cookie and the CSRF/auth the console client adds, which a plain `window.open` would not carry either.

## Evidence
- Case C-MON-13: Export → CSV opens `https://console…/auth-events/export?tab=logs&severity=WARN&sortBy=…&format=csv`; fetching it from that page returns `text/html`.
- The URL also carries the console's own `tab`, `sortBy` and `sortOrder` params, which are not export filters.

## Impact / failure scenario
The one way to take the sign-in log out of the console does not work. Operators fall back to the API.

## Recommended fix
Download through the API client (a `GET` with the session, `Blob` + `a[download]`) with only the filters the endpoint accepts (`category`, `severity`, `result`, `event_type`, `ip_address`, `date_from`, `date_to`).

## Acceptance criteria
- [ ] Export → CSV and JSON downloads the filtered file.
- [ ] Case C-MON-13 passes without `knownBug`.

## Tests to add
- Console: a listing test that the click calls the API client with the filters.
- Remove the `knownBug('UIX-279', …)` line from C-MON-13.
