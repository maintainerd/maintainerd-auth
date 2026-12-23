# UIX-253: Creating a route for an event type that already has one shows a generic toast, not an error on the Event type field

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-EVT-09) |
| Mode | Both |
| Component | `web/console/src/pages/event-routes/form/EventRouteForm.tsx` (`onSubmit` catch: `showError`), `internal/event/service_event_route.go` (409 body "A record with these values already exists") |
| Standard | UIX-224 (a duplicate is shown on its field), WCAG 3.3.1 Error Identification |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The route form lists only types without a route, so a duplicate needs a second admin (or a second tab) to route the type first. The POST then answers 409 and the form shows a toast "A record with these values already exists" while the select looks valid: no inline error, no `aria-invalid`. UIX-224 fixed this for the named forms; this form was not part of it.

## Evidence
- Case C-EVT-09: open Create Event Route, pick a type, create a route for the same type through the API, press Create Route. One POST answers 409; the page stays on the form; the only message is the toast; the Event type group has no alert and the select is not `aria-invalid`.

## Impact / failure scenario
The person sees a message that names no field and disappears, and cannot tell that the select is what to change. The select still offers the now-routed type.

## Recommended fix
Map the 409 to the Event type field (`setError("eventTypeId", …)` with a "This event type already has a route" message), refetch the routes so the option disappears, and keep the toast out of the way.

## Acceptance criteria
- [ ] A 409 on create shows an inline error on Event type, with `aria-invalid`.
- [ ] Case C-EVT-09 passes without `knownBug`.

## Tests to add
- Console: a form test with a 409.
- Remove the `knownBug('UIX-253', …)` line from C-EVT-09.
