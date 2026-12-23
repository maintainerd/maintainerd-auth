# PLT-045: PUT /event-routes/{id} without `enabled` answers 200 and turns the route on

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-EVT-19) |
| Mode | Both |
| Component | `internal/event/handler_event_route.go` (`UpdateEventRoute`: `enabled := true` when `req.Enabled` is nil), `internal/event/validation_config.go` |
| Standard | An update states the new value; a missing value is a bad request |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
`eventRouteRequestDTO.Enabled` is a `*bool` and the handler defaults a nil to `true`. An empty body, a body with a misspelt key (`{"enable": false}`) or a client that omits the field re-enables a route someone disabled.

## Evidence
- Case C-EVT-19: a disabled route, `PUT /api/v1/event-routes/{id}` with `{}` answers 200 and the route is enabled afterwards (the audit row records `before.enabled:false, after.enabled:true`).

## Impact / failure scenario
Disabling a route is the way to stop events reaching the broker. A typo in an automation turns it back on without an error.

## Recommended fix
Make `enabled` required on update (the `Validate` of the update path), answer 400 "enabled is required", and keep the create path as it is.

## Acceptance criteria
- [x] An update without `enabled` answers 400 and changes nothing.
- [x] Case C-EVT-19 passes without `knownBug`.

## Tests to add
- Go: handler test for the missing and the null field.
- Remove the `knownBug('PLT-045', …)` line from C-EVT-19.
