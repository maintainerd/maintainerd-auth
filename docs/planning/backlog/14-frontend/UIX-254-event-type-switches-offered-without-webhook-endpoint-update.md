# UIX-254: The Event Types tab offers every on/off switch to an admin who cannot change them, and shows state they cannot read

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-EVT-21 and C-EVT-34) |
| Mode | Both |
| Component | `web/console/src/pages/event-types/index.tsx` (`Switch`, `useTenantEventTypes`), `web/console/src/pages/events/EventsAndWebhooksPage.tsx` (the tab is shown for `event-route:read`) |
| Standard | UIX-009 / UIX-233 (the console hides what the server would refuse); the tab's own gate |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The tab is open to `webhook-endpoint:read` or `event-route:read`. The switch writes `PUT /tenant-event-types`, which needs `webhook-endpoint:update` plus step-up, and the on/off state comes from `GET /tenant-event-types`, which needs `webhook-endpoint:read`. The page checks neither, so an `event-route:read` admin sees 45 enabled switches; each ends in a 403 toast, and the switches show every type as on (the overrides could not be read) even where the tenant has switched one off.

## Evidence
- Case C-EVT-21: an `event-route:read` admin: 45 enabled switches on the tab; the browser's `PUT /tenant-event-types` answers 403 (C-EVT-22).
- Case C-EVT-34: the tenant has switched `tenant_member.removed` off; that admin's tab still shows "Disable tenant_member.removed" (on).

## Impact / failure scenario
A read-only operator is invited to flip a tenant-wide switch and fails; worse, they read "enabled" for an event that is off and may conclude it is being delivered.

## Recommended fix
Disable (or omit) the switches without `webhook-endpoint:update` and show the state as unknown (or the row as read-only) when `GET /tenant-event-types` is not permitted.

## Acceptance criteria
- [ ] An admin without `webhook-endpoint:update` sees no enabled switch.
- [ ] An admin who cannot read the overrides sees no state claim.
- [ ] Cases C-EVT-21 and C-EVT-34 pass without `knownBug`.

## Tests to add
- Console: a page test with each permission set.
- Remove the `knownBug('UIX-254', …)` lines from C-EVT-21 and C-EVT-34.
